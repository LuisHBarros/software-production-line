package main_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// terminal makes a terminal of 80 columns and 24 rows: what is written to person is typed, and what a
// program draws on its side can be read there.
func terminal(t *testing.T) (person, program *os.File) {
	t.Helper()
	person, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { person.Close() })
	number, err := unix.IoctlGetInt(int(person.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(int(person.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	program, err = os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { program.Close() })
	if err := unix.IoctlSetWinsize(int(program.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: 80}); err != nil {
		t.Fatal(err)
	}
	return person, program
}

// Everything else about the app has its test in internal/tui. This one starts spl as a person does.
func TestOpensTheAppInATerminal(t *testing.T) {
	path := build(t)
	project := testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "-c", "feature/tips")
	person, program := terminal(t)
	cmd := exec.Command(path)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = program, program, program
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() { cmd.Process.Kill() })

	drawn := make(chan string)
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := person.Read(buffer)
			if err != nil {
				return
			}
			drawn <- string(buffer[:n])
		}
	}()
	out, late := "", time.After(20*time.Second)
	for typed := false; ; {
		select {
		case text := <-drawn:
			out += text
			if !typed && strings.Contains(out, "Blockers") {
				typed = true
				if _, err := person.WriteString("q"); err != nil {
					t.Fatal(err)
				}
			}
		case err := <-ended:
			if err != nil || !typed {
				t.Errorf("spl ended with %v before it was asked to, or badly. It drew %q", err, out)
			}
			return
		case <-late:
			t.Fatalf("spl does not show its status, or does not quit. It drew %q", out)
		}
	}
}
