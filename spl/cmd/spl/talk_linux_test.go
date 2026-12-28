package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	controlC = "\x03"
	controlS = "\x13"
	controlZ = "\x1a"

	patience = 15 * time.Second

	endedWith = "spl ended with %v"

	question = "Whole percent only?"
	afterIt  = "once you leave it" // what the screen of spl says, and the agent does not
)

// window is a terminal in which a person has started spl.
type window struct {
	*testing.T
	person, program *os.File
	cmd             *exec.Cmd
	before          *term.State
	drawn           chan string
	out             string // since the last text that the person waited for
	ended           chan error
}

// starting opens the conversation about a new feature, with an agent that can only use the whole terminal.
func starting(t *testing.T, steps ...testagent.Step) (window *window, project string, agent testagent.Agent) {
	t.Helper()
	window, project, agent = opened(t, map[string]string{"interactive": "screen", "resume": "no"}, steps...)
	window.waitFor(afterIt)
	window.waitFor("ctrl+s send")
	window.types("Split a tip.")
	return window, project, agent
}

// opened is the conversation about a new feature. The agent uses the terminal roughly, as real ones do.
func opened(t *testing.T, supports map[string]string, steps ...testagent.Step) (window *window, project string, agent testagent.Agent) {
	t.Helper()
	path := build(t)
	adapters, agent := simulated(t, testagent.Script{Fixture: "go", Steps: steps, Limit: 60,
		Tools: map[string]map[string]string{"first": supports}}, "first")
	adapters["first"] = strings.Replace(adapters["first"], "\nexec ",
		"\n[ \"$PL_INTERACTIVE$PL_DRY_RUN$PL_CAPABILITIES\" != screen ] || stty -echo -opost </dev/tty\nexec ", 1)
	lineWith(t, adapters)
	project = testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "-c", "feature/tips")
	gitIn(t, project, "rm", "-qr", tips)
	commitRoutes(t, project, "- Planning: first, large, high\n")
	if err := os.MkdirAll(filepath.Join(project, tips), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	window = inWindow(t, project, path)
	window.waitFor("enter opens the conversation")
	window.types("\r")
	return window, project, agent
}

func inWindow(t *testing.T, project, path string, args ...string) *window {
	t.Helper()
	w := &window{T: t, drawn: make(chan string, 1024), ended: make(chan error, 1)}
	w.person, w.program = terminal(t)
	var err error
	if w.before, err = term.GetState(int(w.program.Fd())); err != nil {
		t.Fatal(err)
	}
	w.cmd = exec.Command(path, args...)
	w.cmd.Dir = project
	w.cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	w.cmd.Stdin, w.cmd.Stdout, w.cmd.Stderr = w.program, w.program, w.program
	w.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := w.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { w.ended <- w.cmd.Wait() }()
	t.Cleanup(func() { w.cmd.Process.Kill() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := w.person.Read(buffer)
			if err != nil {
				return
			}
			w.drawn <- string(buffer[:n])
		}
	}()
	return w
}

func (w *window) types(text string) {
	w.Helper()
	if _, err := w.person.WriteString(text); err != nil {
		w.Fatal(err)
	}
}

func (w *window) waitFor(text string) {
	w.Helper()
	late := time.After(patience)
	for {
		if _, rest, ok := strings.Cut(ansi.Strip(w.out), text); ok {
			w.out = rest
			return
		}
		select {
		case more := <-w.drawn:
			w.out += more
		case err := <-w.ended:
			w.ended <- err // what it drew last can still be on its way
			if !w.drew() {
				w.Fatalf("spl ended with %v before %q. It drew %q", err, text, w.out)
			}
		case <-late:
			w.Fatalf("there is no %q in %q", text, w.out)
		}
	}
}

// drew takes what spl draws next, and is false if there is nothing for a moment.
func (w *window) drew() bool {
	select {
	case more := <-w.drawn:
		w.out += more
		return true
	case <-time.After(300 * time.Millisecond):
		return false
	}
}

// ends waits for the end of spl, which leaves the terminal as it was.
func (w *window) ends() error {
	w.Helper()
	select {
	case err := <-w.ended:
		after, wrong := term.GetState(int(w.program.Fd()))
		if wrong != nil || *after != *w.before {
			w.Errorf("the terminal is %+v, %v and was %+v", after, wrong, w.before)
		}
		return err
	case <-time.After(patience):
		w.Fatal("spl does not end")
		return nil
	}
}

func turnsOf(t *testing.T, agent testagent.Agent) []testagent.Turn {
	t.Helper()
	found, err := agent.Turns()
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The agent has the terminal until its end, also after Ctrl+Z. Then the person decides in spl, as after a turn.
func TestAnAgentWithTheWholeTerminal(t *testing.T) {
	w, project, agent := starting(t, testagent.Step{Asks: question})
	changes(t, project, ".production-line/PROJECT.md", "- Check: ", "- Stage timeout: 1s\n- Check: ", "a short limit")
	w.types(controlS)
	w.waitFor(question)
	time.Sleep(1500 * time.Millisecond) // the person thinks for longer than a turn may take
	w.types(controlZ)
	w.types("Yes.\r")
	w.waitFor(afterIt)
	w.waitFor("Read it and decide. You can also ask")
	w.types("\r")
	w.waitFor("approve • ")
	w.types("a")
	w.waitFor(" go on • ") // it takes the terminal again only if the person wants that
	w.types("\r")
	w.waitFor("Read it and decide")
	w.types("q")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
	had := turnsOf(t, agent)
	if len(had) != 3 {
		t.Fatalf("there are %d turns", len(had))
	}
	for i, stage := range []string{"0-requirements", "0-requirements", "1-plan"} {
		expect(t, "a turn", had[i].Stage+" "+had[i].Interactive+" "+had[i].Model, stage+" screen large")
	}
	expect(t, "the answer", had[1].Message, "Yes.")
	expect(t, "the request", strings.Contains(read(t, filepath.Join(project, tips, "REQUIREMENTS.md")), "> Split a tip.\n"), true)
	expect(t, "the commit", git(t, "-C", project, "log", "-1", "--format=%s"), "docs: approve the requirements of tips")
	expect(t, "the runs", len(records(t, project)), 2)
}

// Ctrl+C ends the agent and not spl.
func TestStopAnAgentWithTheWholeTerminal(t *testing.T) {
	w, _, agent := starting(t, testagent.Step{Hangs: true})
	w.types(controlS)
	w.hasStarted(agent)
	w.types(controlC)
	w.waitFor(afterIt)
	w.waitFor("the Status is PROPOSED")
	w.types("q")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
}

// cancels answers the question of a key, and quits once the agent has ended.
func (w *window) cancels(key string) {
	w.Helper()
	w.types(key)
	w.waitFor("Cancel the agent?")
	w.types("y")
	w.waitFor("You cancelled the agent")
	w.types(key)
}

// Nobody would hear the agent after the end of spl, so it ends too, however spl ends and whatever is on the screen. A key
// only ends spl after a question.
func TestTheEndStopsTheAgent(t *testing.T) {
	for name, ends := range map[string]func(w *window){
		"q":           func(w *window) { w.cancels("q") },
		"ctrl+c":      func(w *window) { w.cancels(controlC) },
		"q from home": func(w *window) { w.types("\x1b"); w.waitFor("The agent works on "); w.cancels("q") },
		"a signal": func(w *window) {
			if err := w.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				w.Error(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, project, agent := opened(t, nil, testagent.Step{Hangs: true, Leaves: true})
			w.waitFor("ctrl+s send")
			w.types("Split a tip." + controlS)
			w.waitFor("The agent works")
			w.hasStarted(agent)
			ends(w)
			if err := w.ends(); (err != nil) != (name == "a signal") {
				t.Errorf(endedWith, err)
			}
			if left := turnsOf(t, agent)[0].Left; left == 0 || isRunning(left) {
				t.Errorf("the process %d of the agent goes on", left)
			}
			found := onlyRecord(t, project)
			expect(t, "the attempt", known(found.attempts[0].Outcome), "cancelled")
		})
	}
}

// isRunning is false for a process that has ended and that nobody has asked about yet.
func isRunning(id int) bool {
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(id), "stat"))
	return err == nil && !strings.HasPrefix(string(stat[bytes.LastIndexByte(stat, ')')+1:]), " Z")
}

// hasStarted waits until the agent has the text of its session.
func (w *window) hasStarted(agent testagent.Agent) {
	w.Helper()
	for range 200 {
		if len(turnsOf(w.T, agent)) > 0 {
			time.Sleep(200 * time.Millisecond) // it waits for its signals now
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	w.Fatal("the agent does not start")
}

// An agent that is killed cannot give the terminal back itself, and a signal for spl ends the agent too.
func TestTheTerminalComesBack(t *testing.T) {
	for name, signal := range map[string]syscall.Signal{"spl ends": syscall.SIGTERM, "the terminal is closed": syscall.SIGHUP} {
		t.Run(name, func(t *testing.T) {
			w, _, agent := starting(t, testagent.Step{Hangs: true, Leaves: true})
			w.types(controlS)
			w.hasStarted(agent)
			if err := w.cmd.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			if err := w.ends(); err == nil {
				t.Error("spl does not say that a signal ended it")
			}
			if left := turnsOf(t, agent)[0].Left; left == 0 || isRunning(left) {
				t.Errorf("the process %d of the agent goes on", left)
			}
		})
	}
	t.Run("the agent is killed", func(t *testing.T) {
		w, _, _ := starting(t, testagent.Step{Halfway: true})
		w.types(controlS)
		w.waitFor(afterIt)
		w.waitFor("Status")
		w.types("q")
		if err := w.ends(); err != nil {
			t.Errorf(endedWith, err)
		}
	})
}
