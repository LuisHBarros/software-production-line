package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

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
	project, agent = withAgent(t, stack, steps...)
	places := []string{".production-line"}
	if stack == "python" {
		places = []string{"docs"}
	}
	gitIn(t, project, append([]string{"rm", "-qr", "--"}, places...)...)
	gitIn(t, project, "commit", "-qm", "a new project")
	return project, agent
}

// withAgent is a fixture on its base branch, with an agent that is the default of the person.
func withAgent(t *testing.T, stack string, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	adapters, agent := simulated(t, testagent.Script{Fixture: stack, Steps: steps, Limit: 60}, "first")
	lineWith(t, adapters)
	project = testrepo.New(t, stack)
	gitIn(t, project, "switch", "-q", "main")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "spl"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".config/spl/config.toml", "[route]\ndefault = \"first, small, low\"\n")
	return project, agent
}

// printed is all that spl has drawn since the last text that the person waited for.
func (w *window) printed() string {
	for w.drew() {
	}
	return ansi.Strip(w.out)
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
	if out := w.printed(); strings.Contains(out, settings) {
		t.Errorf("the screen is open:\n%s", out)
	}
	w.types("\r")
	w.waitFor("a approve")
	w.printed()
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
	endless := testagent.Step{Hangs: true, Leaves: true}
	signals := func(signal syscall.Signal) func(w *window, agent testagent.Agent) {
		return func(w *window, agent testagent.Agent) {
			w.types("\r")
			w.hasStarted(agent)
			if err := w.cmd.Process.Signal(signal); err != nil {
				w.Error(err)
			}
		}
	}
	for name, test := range map[string]struct {
		step testagent.Step
		do   func(w *window, agent testagent.Agent)
		want string
	}{
		"it fails": {testagent.Step{Cause: "outage"}, func(w *window, _ testagent.Agent) { w.types("\r") }, "outage: The service is not available."},
		"it approves itself": {forged, func(w *window, _ testagent.Agent) { w.types("\r") },
			"only a person decides, but the session set Status APPROVED"},
		"ctrl+c": {endless, func(w *window, agent testagent.Agent) {
			w.types("\r")
			w.hasStarted(agent)
			w.types(controlC)
		}, "interrupted"},
		"ctrl+\\": {endless, func(w *window, agent testagent.Agent) {
			w.types("\r")
			w.hasStarted(agent)
			w.types("\x1c")
		}, "interrupted"},
		"the end of spl":         {endless, signals(syscall.SIGTERM), "interrupted"},
		"the terminal is closed": {endless, signals(syscall.SIGHUP), "interrupted"},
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

// The next start of spl still knows that nobody has looked at this commit, whatever its PROJECT.md says.
func TestAnAgentThatCommitsItsApproval(t *testing.T) {
	program := build(t)
	forged := strings.Replace(read(t, clone(t, "spl/internal/testagent/testdata/go/project-discovery/PROJECT.md")),
		"- Status: PROPOSED", "- Status: APPROVED", 1)
	project, agent := unknown(t, "go", testagent.Step{Commits: true, Writes: map[string]string{projectFile: forged,
		".production-line/check.sh": "#!/bin/sh\n", ".production-line/test-report.sh": "#!/bin/sh\n"}})
	start := git(t, "-C", project, "rev-parse", "HEAD")
	const back, waits = "To take it back and keep the files: git reset ", "A commit on top says that you have seen it"
	w := inWindow(t, project, program, "init")
	w.waitFor(toStart)
	w.types("\r")
	w.waitFor("project-discovery may not commit")
	w.waitFor("so there is nothing to approve")
	w.waitFor(back + start[:7])
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0")
	}
	w = inWindow(t, project, program, "init")
	w.waitFor(back + start[:7])
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0 for a commit that nobody has seen")
	}
	if got := starts(t, project, program, "feature", "new", "split-a-bill"); got.code != 1 || !strings.Contains(got.stderr, waits) {
		t.Errorf("a new feature: exit code %d, stderr %q", got.code, got.stderr)
	}
	expect(t, "the sessions", len(turnsOf(t, agent)), 1)
}

// The session was accepted, but the person does not want to go on.
func TestASignalAfterTheSession(t *testing.T) {
	program := build(t)
	project, _ := unknown(t, "go")
	script := filepath.Join(os.Getenv(variable), "scripts", "artifacts.sh") // spl runs it once the agent has ended
	text := read(t, script)
	if err := os.WriteFile(script, []byte(strings.Replace(text, "\n", "\nkill -INT \"$PPID\"; sleep 0.5\n", 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	w := inWindow(t, project, program, "init")
	w.waitFor(toStart)
	w.types("\r")
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0")
	}
	if out := w.printed(); strings.Contains(out, toApprove) || strings.Contains(out, "not accepted") || !strings.Contains(out, "interrupt") {
		t.Errorf("it prints\n%s", out)
	}
}

func TestInitShowsTheWarningsAboutTheRoute(t *testing.T) {
	program := build(t)
	project, _ := unknown(t, "go")
	write(t, os.Getenv("HOME"), ".config/spl/config.toml", "[route]\ndefault = \"first, small, low\"\nfallback = \"none\"\n")
	w := inWindow(t, project, program, "init")
	w.waitFor("spl: warning: ")
	w.waitFor("unknown key route.fallback")
	w.waitFor(toStart)
	w.types(controlC)
	w.ends()
}

// Git is slow here, so the person can press ctrl+c while spl makes the feature. It is there all the same, and spl says so.
func TestCtrlCWhileAFeatureIsMade(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "main")
	begun := filepath.Join(t.TempDir(), "begun")
	executable(t, filepath.Join(project, ".git", "hooks", "post-checkout"), "#!/bin/sh\ntouch '"+begun+"'\nsleep 1\n")
	w := inWindow(t, project, program)
	w.waitFor("None has the name of the branch")
	w.types("n")
	w.waitFor("Name: ")
	w.types("split-a-bill")
	w.waitFor("make it and go on")
	typesUntil(t, w.person, "\r", begun)
	w.types(controlC)
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0")
	}
	if out := w.printed(); !strings.Contains(out, "spl: the new feature is there: the branch feature/split-a-bill, and the directory "+billsPlace) {
		t.Errorf("it prints %q", out)
	}
	expect(t, "the branch", git(t, "-C", project, "branch", "--show-current"), "feature/split-a-bill")
	if !exists(filepath.Join(project, billsPlace)) {
		t.Error("there is no directory")
	}
}

// The end of the app is the end of spl feature new.
func TestASignalForTheAppOfANewFeature(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "main")
	w := inWindow(t, project, program, "feature", "new", "split-a-bill")
	w.waitFor("0-requirements")
	if err := w.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0")
	}
	if out := w.printed(); !strings.Contains(out, "stopped by a signal") {
		t.Errorf("it prints %q", out)
	}
}

// outdated is a project whose approved PROJECT.md is older than one of its sources.
func outdated(t *testing.T, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	project, agent = withAgent(t, "go", steps...)
	changes(t, project, "README.md", "# bill", "# The bill", "another title")
	return project, agent
}

const (
	oldProject  = "changed since PROJECT.md was written: README.md"
	isUpToDate  = projectFile + " is approved already"
	noApproval  = "so there is nothing to approve"
	takesItBack = "git restore --staged --worktree " + projectFile
)

// changesOf is what Git says about the files that are not committed.
func changesOf(t *testing.T, project string) string {
	t.Helper()
	return git(t, "-C", project, "status", "--porcelain")
}

// initSays runs spl init to its end, and expects this text.
func initSays(t *testing.T, project, program, want string) {
	t.Helper()
	w := inWindow(t, project, program, "init")
	w.waitFor(want)
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
}

func TestInitRefreshesAnOutdatedProject(t *testing.T) {
	program := build(t)
	project, agent := outdated(t)
	start := git(t, "-C", project, "rev-parse", "HEAD")
	w := inWindow(t, project, program, "init")
	w.waitFor(oldProject)
	w.waitFor("Session   project-discovery")
	w.waitFor("Your approved version stays in Git")
	w.waitFor(toStart)
	expect(t, "the sessions before the key", len(turnsOf(t, agent)), 0)
	w.types("\r")
	w.waitFor(toApprove)
	expect(t, "HEAD before the key", git(t, "-C", project, "rev-parse", "HEAD"), start)
	w.types("\r")
	w.waitFor(projectFile + " since you approved it")
	w.waitFor("a approve")
	w.types("a")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
	if out := w.printed(); !strings.Contains(out, "docs: approve PROJECT.md (") || !strings.Contains(out, "Next: spl feature new <slug>") {
		t.Errorf("it prints\n%s", out)
	}
	expect(t, "what is left", changesOf(t, project), "")
	initSays(t, project, program, isUpToDate)
	expect(t, "the sessions", len(turnsOf(t, agent)), 1)
}

// The person can keep the version that they approved, whatever became of the session.
func TestARefreshWithoutAnApproval(t *testing.T) {
	program := build(t)
	for name, test := range map[string]struct {
		step  testagent.Step
		types string
		wants []string
		left  string
	}{
		"ctrl+c": {testagent.Step{Hangs: true}, controlC, []string{"interrupted", noApproval, projectFile + " is still as you approved it"}, ""},
		"it approves itself": {testagent.Step{Writes: map[string]string{projectFile: "# Project — bill\n\n- Status: APPROVED\n"}}, "",
			[]string{"only a person decides", noApproval, takesItBack}, "M " + projectFile},
	} {
		t.Run(name, func(t *testing.T) {
			project, agent := outdated(t, test.step)
			w := inWindow(t, project, program, "init")
			w.waitFor(toStart)
			w.types("\r")
			w.hasStarted(agent)
			w.types(test.types)
			for _, want := range test.wants {
				w.waitFor(want)
			}
			if err := w.ends(); err == nil {
				t.Error("the exit code is 0")
			}
			expect(t, "what is left", strings.TrimSpace(changesOf(t, project)), test.left)
			gitIn(t, project, strings.Fields(takesItBack)[1:]...)
			expect(t, "what is left then", changesOf(t, project), "")
			w = inWindow(t, project, program, "init")
			w.waitFor(oldProject)
			w.waitFor(toStart)
			w.types(controlC)
			w.ends()
		})
	}
}

// The agent would write over what the person has changed since they read the text.
func TestNoRefreshOfAnotherVersion(t *testing.T) {
	program := build(t)
	project, agent := outdated(t)
	w := inWindow(t, project, program, "init")
	w.waitFor(toStart)
	text := strings.Replace(read(t, filepath.Join(project, projectFile)), "- Allowed commands: go", "- Allowed commands: go, make", 1)
	write(t, project, projectFile, text)
	w.types("\r")
	w.waitFor("the project changed since this was shown")
	if err := w.ends(); err == nil {
		t.Error("the exit code is 0")
	}
	expect(t, "the sessions", len(turnsOf(t, agent)), 0)
	expect(t, "PROJECT.md", read(t, filepath.Join(project, projectFile)), text)

	// That version comes first, and is as old as the one before.
	w = inWindow(t, project, program, "init")
	w.waitFor("a approve")
	w.types("a")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}
	if out := w.printed(); !strings.Contains(out, oldProject) || !strings.Contains(out, "Next: spl init refreshes it") || strings.Contains(out, "feature new") {
		t.Errorf("it prints\n%s", out)
	}
	expect(t, "the sessions", len(turnsOf(t, agent)), 0)
}

// The warnings are on the screen before the key that starts the session.
func TestInitSaysWhatARefreshDoesNotSee(t *testing.T) {
	program := build(t)
	project, _ := outdated(t)
	write(t, project, "new\x1b[31m.go", "package bill\n")
	w := inWindow(t, project, program, "init")
	w.waitFor("spl: warning: PROJECT.md will be about the last commit")
	w.waitFor(toStart)
	w.types(controlC)
	w.ends()
}
