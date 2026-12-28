package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	toStart   = "enter starts it, and ctrl+c ends spl: "
	toApprove = "enter opens PROJECT.md for your approval: "
	settings  = "What the sessions may run, and may not change"
)

// unknown is a project of a fixture that the production line does not know yet, with an agent.
func unknown(t *testing.T, stack string, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	adapters, agent := simulated(t, testagent.Script{Fixture: stack, Steps: steps, Limit: 60}, "first")
	lineWith(t, adapters)
	project = testrepo.New(t, stack)
	gitIn(t, project, "switch", "-q", "main")
	places := []string{".production-line"}
	if stack == "python" {
		places = []string{"docs"}
	}
	gitIn(t, project, append([]string{"rm", "-qr", "--"}, places...)...)
	gitIn(t, project, "commit", "-qm", "a new project")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "spl"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".config/spl/config.toml", "[route]\ndefault = \"first, small, low\"\n")
	return project, agent
}

// printed is all that spl has drawn and nobody has read yet.
func (w *window) printed() string {
	for {
		select {
		case more := <-w.drawn:
			w.out += more
		default:
			return ansi.Strip(w.out)
		}
	}
}

// newProject is what project-discovery finds in a fixture.
type newProject struct {
	place   string
	scripts []string // that the project does not have yet, and that its commands run
}

// step writes these scripts too.
func (n newProject) step() testagent.Step {
	step := testagent.Step{Writes: map[string]string{}}
	for _, name := range n.scripts {
		step.Writes[name] = "#!/bin/sh\n"
	}
	return step
}

// AC-01 and AC-02 as a person does them: from a project without a PROJECT.md to the request for its first feature.
func TestOnboardAProjectAndStartAFeature(t *testing.T) {
	program := build(t)
	for stack, about := range map[string]newProject{
		"go":         {".production-line/", []string{".production-line/check.sh", ".production-line/test-report.sh"}},
		"python":     {"docs/", nil},
		"typescript": {".production-line/", []string{".production-line/check.sh"}},
	} {
		t.Run(stack, func(t *testing.T) {
			project, agent := unknown(t, stack, about.step())
			about.onboards(t, project, program, agent)
			about.commitsItsScripts(t, project, program)

			w := inWindow(t, project, program, "feature", "new", "split-a-bill")
			w.waitFor("made the branch feature/split-a-bill from main, and the directory " + about.place)
			w.waitFor("What should be built?")
			w.types("Split a bill." + controlS)
			w.waitFor("Read it and decide")
			w.types("q")
			if err := w.ends(); err != nil {
				t.Errorf(endedWith, err)
			}
			expect(t, "the sessions", sessionsOf(t, agent), []string{"project-discovery first small low", "0-requirements first small low"})
		})
	}
}

func (n newProject) onboards(t *testing.T, project, program string, agent testagent.Agent) {
	t.Helper()
	start := git(t, "-C", project, "rev-parse", "HEAD")
	w := inWindow(t, project, program, "init")
	w.waitFor("Session   project-discovery")
	w.waitFor("Model     small (user default)")
	w.waitFor(toStart)
	expect(t, "the sessions before the key", len(turnsOf(t, agent)), 0)
	w.types("\r")
	w.waitFor(toApprove)
	expect(t, "HEAD before the key", git(t, "-C", project, "rev-parse", "HEAD"), start)
	w.types("\r")
	for _, text := range []string{settings, "Check ", "Test report ", "Allowed commands ", "Test paths ", "Gate paths ", "a approve"} {
		w.waitFor(text)
	}
	w.types("a")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
	out := strings.ReplaceAll(w.printed(), "\r\n", "\n")
	if !strings.Contains(out, "docs: approve PROJECT.md (") || !strings.Contains(out, "\nNext: spl feature new <slug>\n") {
		t.Errorf("it prints\n%s", out)
	}
	warning := "spl: warning: the loop also runs " + strings.Join(n.scripts, " and ") + ". "
	expect(t, "a warning about the scripts", strings.Contains(out, warning), len(n.scripts) > 0)
	expect(t, "the commit", git(t, "-C", project, "show", "--format=%s", "--name-only", "HEAD"), "docs: approve PROJECT.md\n\n"+n.place+"PROJECT.md")
}

// commitsItsScripts does what spl leaves to the person, who cannot start a feature before that.
func (n newProject) commitsItsScripts(t *testing.T, project, program string) {
	t.Helper()
	left := strings.Fields(strings.ReplaceAll(git(t, "-C", project, "status", "--porcelain", "-uall"), "?? ", ""))
	expect(t, "what is left", strings.Join(left, " "), strings.Join(n.scripts, " "))
	if len(n.scripts) == 0 {
		return
	}
	got := starts(t, project, program, "feature", "new", "split-a-bill")
	if got.code != 1 || !strings.Contains(got.stderr, n.scripts[0]+": not as in the last commit. Commit it first") {
		t.Errorf("exit code %d, stderr %q", got.code, got.stderr)
	}
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "chore: the scripts")
}

// Keys that a person types while the agent works are for nothing, and above all no approval.
func TestKeysBeforeTheApprovalDecideNothing(t *testing.T) {
	program := build(t)
	project, agent := unknown(t, "go")
	start := git(t, "-C", project, "rev-parse", "HEAD")
	w := inWindow(t, project, program, "init")
	w.waitFor(toStart)
	w.types("\r\r\ra\ra")
	w.waitFor(toApprove)
	time.Sleep(300 * time.Millisecond)
	if out := w.printed(); strings.Contains(out, settings) {
		t.Errorf("the screen is open:\n%s", out)
	}
	w.types("\r")
	w.waitFor("a approve")
	time.Sleep(300 * time.Millisecond)
	expect(t, "HEAD", git(t, "-C", project, "rev-parse", "HEAD"), start)
	w.types("\x1b")
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0 without a decision")
	}
	if out := w.printed(); !strings.Contains(out, projectFile+" waits for your approval. spl init shows it again") {
		t.Errorf("it prints %q", out)
	}

	// The second time there is no session.
	w = inWindow(t, project, program, "init")
	w.waitFor(settings)
	w.waitFor("a approve")
	w.types("a")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
	expect(t, "the sessions", len(turnsOf(t, agent)), 1)
	w = inWindow(t, project, program, "init")
	w.waitFor(projectFile + " is approved already")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
}

func TestNoApprovalWithoutADiscovery(t *testing.T) {
	program := build(t)
	forged := testagent.Step{Writes: map[string]string{projectFile: "# Project — bill\n\n- Status: APPROVED\n"}}
	for name, test := range map[string]struct {
		step testagent.Step
		do   func(w *window, agent testagent.Agent)
		want string
	}{
		"it fails": {testagent.Step{Cause: "outage"}, func(w *window, _ testagent.Agent) { w.types("\r") }, "outage: The service is not available."},
		"it approves itself": {forged, func(w *window, _ testagent.Agent) { w.types("\r") },
			"only a person decides, but the session set Status APPROVED"},
		"ctrl+c": {testagent.Step{Hangs: true, Leaves: true}, func(w *window, agent testagent.Agent) {
			w.types("\r")
			w.hasStarted(agent)
			w.types(controlC)
		}, "interrupted"},
	} {
		t.Run(name, func(t *testing.T) {
			project, agent := unknown(t, "go", test.step)
			start := git(t, "-C", project, "rev-parse", "HEAD")
			w := inWindow(t, project, program, "init")
			w.waitFor(toStart)
			test.do(w, agent)
			w.waitFor(test.want)
			w.waitFor("so there is nothing to approve")
			if err := w.ends(); err == nil {
				t.Error("the exit code is 0")
			}
			if left := turnsOf(t, agent)[0].Left; test.step.Leaves && (left == 0 || isRunning(left)) {
				t.Errorf("the process %d of the agent goes on", left)
			}
			expect(t, "HEAD", git(t, "-C", project, "rev-parse", "HEAD"), start)
		})
	}
}

func TestNoSessionWithoutEnter(t *testing.T) {
	program := build(t)
	project, agent := unknown(t, "go")
	for name, keys := range map[string]string{"ctrl+c": controlC, "ctrl+d": "\x04"} {
		w := inWindow(t, project, program, "init")
		w.waitFor(toStart)
		w.types(keys)
		if err := w.ends(); err == nil {
			t.Errorf("%s: the exit code is 0", name)
		}
	}
	expect(t, "the sessions", len(turnsOf(t, agent)), 0)
	if _, err := os.Stat(filepath.Join(project, projectFile)); err == nil {
		t.Error("there is a PROJECT.md")
	}
}
