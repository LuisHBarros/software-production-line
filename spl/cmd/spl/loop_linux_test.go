package main_test

import (
	"bytes"
	"fmt"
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
func inTerminal(t *testing.T, project, program, when string, do func(person *os.File, spl *os.Process), args ...string) (string, int) {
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

// A terminal sends Ctrl+C to spl and to the loop. If the loop gets the one of spl right after its own, Bash
// can skip the next wait, in which the session cleans up. So this loop counts what comes at that time.
func TestTheLoopGetsCtrlCOnlyOnceAtATime(t *testing.T) {
	program := build(t)
	const presses = 8
	framework := t.TempDir()
	if err := os.Mkdir(filepath.Join(framework, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	// kill sends the signal to the same processes as a terminal does.
	script := fmt.Sprintf(`#!/usr/bin/env bash
for press in {1..%d}; do
  times=0
  trap 'times=$((times + 1))' INT
  (sleep 0.02; kill -INT 0; sleep 0.02) & session=$!
  until wait "$session"; do :; done
  trap '' INT
  echo "interrupted $times"
  sleep 0.5
done
`, presses)
	if err := os.WriteFile(filepath.Join(framework, "scripts", "ralph.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(variable, framework)
	out, _ := inTerminal(t, quick(t), program, "", nil, "loop", tips)
	if got := strings.Count(out, "interrupted 1\n"); got != presses {
		t.Errorf("%d of %d times it gets the signal once. It prints\n%s", got, presses, out)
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

// Ctrl+S stops the terminal, but not what the loop does. The record has the times and commits of the loop,
// and nothing that it printed is lost.
func TestTheRecordDoesNotWaitForAPausedTerminal(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `echo "$PL_STAGE of $PL_TASK"; work`)
	out, code := inTerminal(t, project, program, "== T01 2-test", func(person *os.File, _ *os.Process) {
		person.WriteString("\x13")
		waitFor(t, filepath.Join(project, "src", "FIX-001"))
		time.Sleep(time.Second)
		person.WriteString("\x11")
	}, "loop", "--agent", agent, tips)
	if code != 0 || lastLine(out) != doneLine {
		t.Errorf("exit code %d, it prints\n%s", code, out)
	}
	for _, line := range []string{"2-test of T01\n", "\n== T01 3-build\n3-build of T01\n", "\n6-fix-execution of FIX-001\n"} {
		if strings.Count(out, line) != 1 {
			t.Errorf("the output does not have %q once:\n%s", line, out)
		}
	}
	run := onlyRecord(t, project)
	expect(t, "the attempts", run.summary(), allDone)
	for i := range len(run.attempts) - 1 {
		expect(t, "the commit after an attempt", known(run.attempts[i].AfterSHA), run.attempts[i+1].BeforeSHA)
	}
}

// waitFor waits until something else has made a file.
func waitFor(t *testing.T, file string) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(file); err == nil {
			return
		}
		if time.Now().After(end) {
			t.Errorf("there is no %s", file)
			return
		}
	}
}

// The loop ends as after Ctrl+C, and says so where nobody can read it any more.
func TestClosingTheTerminalInterruptsTheLoop(t *testing.T) {
	program := build(t)
	project := quick(t)
	// It does not end at once, and so prints to a terminal that is gone.
	agent := player(t, `trap "" TERM HUP; for i in {1..600}; do echo "still $i" || true; sleep 0.05; done`)
	_, code := inTerminal(t, project, program, "still 3", func(person *os.File, _ *os.Process) { person.Close() },
		"loop", "--agent", agent, tips)
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), cancelled)
	expect(t, "the attempts", run.summary(), cancelledRow)
}
