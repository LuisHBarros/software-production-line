package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// built is a project whose tasks are done and that has a review.
func built(t *testing.T) string {
	t.Helper()
	project := proposed(t) // for the person at the terminal
	replace(t, project, planFile, "- Status: PROPOSED", "- Status: APPROVED")
	tasks, _, _ := strings.Cut(text(t, project, tasksFile), "\n## Review fixes")
	write(t, project, tasksFile, strings.Replace(tasks, "- [ ] T01", "- [x] T01", 1))
	commit(t, project, "docs: T01 is done")
	return project
}

// afterStage5 is a project whose fix tasks a simulated session has just written. Nobody has committed them.
func afterStage5(t *testing.T) string {
	t.Helper()
	project := built(t)
	p := use(t, project, sizes[0])
	contains(t, p.screen(), "5-fix-planning")
	planFixes(t, project)
	return project
}

// planFixes is the simulated session of stage 5.
func planFixes(t *testing.T, project string) {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	prompt, err := os.ReadFile("../../../prompts/5-fix-planning.md")
	if err != nil {
		t.Fatal(err)
	}
	agent := testagent.Install(t, program, testagent.Script{Fixture: "go"})
	session := exec.Command(agent.Adapter(t, "first"))
	session.Dir = project
	session.Env = append(os.Environ(), "PL_STAGE=5-fix-planning", "PL_ALLOWED_COMMANDS=")
	session.Stdin = strings.NewReader(strings.ReplaceAll(string(prompt), "[FEATURE_DIR]", filepath.Dir(tasksFile)))
	if out, err := session.CombinedOutput(); err != nil {
		t.Fatalf("the session: %v\n%s", err, out)
	}
}

func TestFixTasksAreShownAsADiff(t *testing.T) {
	project := afterStage5(t)
	for _, size := range sizes {
		t.Run(size.String(), func(t *testing.T) {
			p := use(t, project, size)
			contains(t, p.screen(), toDecide+"FIX-001", "enter opens the decision")
			p.press(enter)
			golden.RequireEqual(t, withoutSHAs(p.screen()))
			p.press(end)
			contains(t, p.screen(), "│ +   `Split(1000, 3)` is 334, 333, 333.")
		})
	}
}

func TestOneKeyCommitsTheFixTasks(t *testing.T) {
	project := afterStage5(t)
	before, planned := message(t, project), text(t, project, tasksFile)
	p := use(t, project, sizes[0])
	p.press(enter, letter('c'), letter('r'), letter('d')) // nothing of this is a choice here
	contains(t, p.screen(), "FIX-001 of tips · now not committed", "+ - [ ] FIX-001 — Split the remainder too")
	if got := message(t, project); got != before {
		t.Fatalf("it commits %q", got)
	}
	p.press(letter('a'))
	if got := message(t, project); got != "docs: approve FIX-001 of tips\n\nFixes-Approved: "+tasksFile {
		t.Errorf("the last commit is %q", got)
	}
	if got := text(t, project, tasksFile); got != planned {
		t.Errorf("the tasks are now\n%s", got)
	}
	contains(t, p.screen(), "6-fix-execution FIX-001", "docs: approve FIX-001 of tips")
}

// The same file can be another change, because somebody committed a part of it.
func TestAnotherCommitShowsTheFixTasksAgain(t *testing.T) {
	project := afterStage5(t)
	p := use(t, project, sizes[1])
	p.press(enter)
	planned := text(t, project, tasksFile)
	git(t, project, "checkout", "-q", "HEAD", "--", tasksFile)
	write(t, project, tasksFile, text(t, project, tasksFile)+"\nTheirs.\n")
	commit(t, project, "theirs")
	write(t, project, tasksFile, planned)
	p.press(letter('a'), letter('a'))
	contains(t, p.screen(), "changed since it was shown", "- Theirs.", "enter decide on the new version")
	if got := message(t, project); got != "theirs" {
		t.Fatalf("it commits %q", got)
	}
	p.press(enter, letter('a'))
	contains(t, message(t, project), "docs: approve FIX-001 of tips")
}

// The title names only the new tasks, so the person sees first that the commit would change more.
func TestEverythingThatChangesIsOnTheScreen(t *testing.T) {
	project := afterStage5(t)
	replace(t, project, tasksFile, "# Tasks — tips", "# Tasks")
	p := use(t, project, sizes[1])
	p.press(enter)
	contains(t, p.screen(), "Before you approve", "TASKS.md:1 is no part of these tasks and changes too.",
		"- # Tasks — tips", "+ # Tasks ", "+ - [ ] FIX-001 — Split the remainder too")
}

// What goes on in the next line has no sign, so it does not look like another line.
func TestALongLineOfAFixTask(t *testing.T) {
	project := afterStage5(t)
	replace(t, project, tasksFile, "Split the remainder too", "Split the remainder too, so that nobody pays more")
	p := use(t, project, sizes[0])
	p.press(enter)
	contains(t, p.screen(), "│ + - [ ] FIX-001 — Split the remainder too, so that       │\n│   nobody pays more ")
}

func TestDecideOpensTheFixTasks(t *testing.T) {
	project := afterStage5(t)
	p := &person{t, tui.Decide(project, tasksFile, "FIX-001", "APPROVED"), sizes[0]}
	p.resize(sizes[0])
	p.run(p.app.Init())
	contains(t, p.screen(), "FIX-001 of tips", "a approve")
}

// Each decision has only its own file in its commit, also while the other file waits, and the screens do not mix them up.
func TestAFindingBesideItsDiffAndThenItsFixTask(t *testing.T) {
	project := built(t)
	replace(t, project, reviewFile, "- Decision: APPROVED", "- Decision: PENDING")
	replace(t, project, "bill.go", "package bill\n", "package bill\n\n// A line above.\n")
	commit(t, project, "docs: review, and a comment")

	p := use(t, project, sizes[1])
	p.press(letter('f'), enter, letter('a'))
	contains(t, p.screen(), "── ✓ docs: approve R-001 of tips", "- Decision: APPROVED")
	contains(t, message(t, project), "docs: approve R-001 of tips")
	p.press(escape, escape)
	contains(t, p.screen(), "5-fix-planning")
	planFixes(t, project)
	p.press(letter('r'), enter)
	contains(t, p.screen(), "FIX-001 of tips · now not committed", "+ - [ ] FIX-001 — Split the remainder too")
	lacks(t, p.screen(), "Also commits", "R-001 of tips")

	p.press(escape, letter('f'), enter, letter('d')) // the fix task still waits
	contains(t, message(t, project), "docs: defer R-001 of tips")
	if got := files(t, project); got != reviewFile {
		t.Errorf("the decision commits %q", got)
	}
	p.press(letter('a'), escape, escape)
	contains(t, p.screen(), toDecide+"FIX-001")
	p.press(enter, letter('a'))
	contains(t, message(t, project), "docs: approve FIX-001 of tips")
	if got := files(t, project); got != tasksFile {
		t.Errorf("the decision commits %q", got)
	}
	contains(t, p.screen(), "6-fix-execution FIX-001")
}
