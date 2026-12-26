package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// inTerminal runs spl as a person does. It does something once the output has a text, and returns all
// output and the exit code.
func inTerminal(t *testing.T, project, program string, when string, do func(person *os.File, spl *os.Process), args ...string) (string, int) {
	t.Helper()
	person, terminal := terminal(t)
	cmd := exec.CommandContext(t.Context(), program, args...)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	terminal.Close()
	timer := time.AfterFunc(time.Minute, func() { cmd.Process.Kill() })
	defer timer.Stop()
	var out bytes.Buffer
	buffer := make([]byte, 4096)
	for {
		n, err := person.Read(buffer)
		out.Write(buffer[:n])
		if when != "" && strings.Contains(out.String(), when) {
			when = ""
			do(person, cmd.Process)
		}
		if err != nil { // every program has closed the terminal
			break
		}
	}
	cmd.Wait()
	// The terminal shows Ctrl+C as ^C.
	return strings.NewReplacer("\r\n", "\n", "^C", "").Replace(out.String()), cmd.ProcessState.ExitCode()
}

const (
	hangs        = `echo ready; sleep 30 & wait`
	interrupted  = "ralph: FAILED T01 2-test: interrupted"
	cancelled    = "CANCELLED 1 " + interrupted
	cancelledRow = "T01 2-test 1 cancelled: interrupted"
)

func TestInterruptingTheLoop(t *testing.T) {
	program := build(t)
	for name, do := range map[string]func(person *os.File, spl *os.Process){
		"Ctrl+C":          func(person *os.File, _ *os.Process) { person.WriteString("\x03") },
		"Ctrl+C twice":    func(person *os.File, _ *os.Process) { person.WriteString("\x03\x03") },
		"spl gets a TERM": func(_ *os.File, spl *os.Process) { spl.Signal(syscall.SIGTERM) },
		"spl gets a HUP":  func(_ *os.File, spl *os.Process) { spl.Signal(syscall.SIGHUP) },
	} {
		project := quick(t)
		agent := player(t, hangs)
		t.Run(name, func(t *testing.T) {
			out, code := inTerminal(t, project, program, "ready", do, "loop", "--agent", agent, tips)
			if code != 1 || lastLine(out) != interrupted {
				t.Errorf("exit code %d, it prints\n%s", code, out)
			}
			run := onlyRecord(t, project)
			expect(t, "the end", run.ending(), cancelled)
			expect(t, "the attempts", run.summary(), cancelledRow)
		})
	}
}

// Programs look if they print to a terminal: for colors, and to print a line as soon as it is there.
func TestTheLoopPrintsToATerminalIfSplDoes(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ -t 1 && -t 2 ]] && echo "a terminal of $(stty size <&2)"; printf 'no \x1b[1mchange\x1b[0m\n'; work`)
	out, code := inTerminal(t, project, program, "", nil, "loop", "--agent", agent, tips, "1")
	if code != 0 || !strings.Contains(out, "== T01 2-test\na terminal of 24 80\nno \x1b[1mchange\x1b[0m\n== ") &&
		!strings.Contains(out, "== T01 2-test\na terminal of 24 80\nno \x1b[1mchange\x1b[0m\nralph: ") {
		t.Errorf("exit code %d, it prints\n%q", code, out)
	}
	expect(t, "the attempts", onlyRecord(t, project).summary(), built)

	// A new size of the window reaches the loop.
	project = quick(t)
	agent = player(t, `echo ready; for i in {1..50}; do [[ $(stty size <&2) != "30 100" ]] || { echo "the new size"; break; }; sleep 0.1; done; exit 1`)
	out, _ = inTerminal(t, project, program, "ready", func(person *os.File, _ *os.Process) {
		if err := unix.IoctlSetWinsize(int(person.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 100}); err != nil {
			t.Error(err)
		}
	}, "loop", "--agent", agent, tips)
	if !strings.Contains(out, "the new size\n") {
		t.Errorf("it prints\n%s", out)
	}
}

// With nohup the loop goes on after the terminal is gone, because it does not get the signal either.
func TestTheLoopIgnoresWhatSplWasToldToIgnore(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ $PL_STAGE != 2-test ]] || kill -HUP "$(ps -o ppid= -p $PPID | tr -d ' ')" "$(<.git/pid)"; work`)
	got := starts(t, project, "/bin/sh", "-c", `trap "" HUP; echo $$ >.git/pid; exec "$@"`, "sh", program, "loop", "--agent", agent, tips, "1")
	if got.code != 0 || !strings.HasPrefix(lastLine(got.stdout), "ralph: LIMIT") {
		t.Errorf("exit code %d, it prints\n%s%s", got.code, got.stdout, got.stderr)
	}
	expect(t, "the attempts", onlyRecord(t, project).summary(), built)
	if _, err := os.Stat(filepath.Join(project, "src", "T01")); err != nil {
		t.Error(err)
	}
}
