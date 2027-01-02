package tui_test

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

const (
	planFile  = ".production-line/features/tips/PLAN.md"
	tasksFile = ".production-line/features/tips/TASKS.md"
)

var (
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	ctrlS = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
)

// atTerminal gives the test a terminal as its input, as a person has it.
func atTerminal(t *testing.T) {
	t.Helper()
	terminal, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	before := os.Stdin
	os.Stdin = terminal
	t.Cleanup(func() {
		os.Stdin = before
		terminal.Close()
	})
}

// proposed is the Go fixture with a plan that waits for a person, who sits at a terminal.
func proposed(t *testing.T) string {
	t.Helper()
	project := ready(t)
	atTerminal(t)
	replace(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED")
	commit(t, project, "docs: propose")
	replace(t, project, planFile, "## Problem\n", "## Problem\n\nMore than before.\n")
	return project
}

func text(t *testing.T, project, name string) string {
	t.Helper()
	found, err := os.ReadFile(filepath.Join(project, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(found)
}

func replace(t *testing.T, project, name, old, changed string) {
	t.Helper()
	before := text(t, project, name)
	if !strings.Contains(before, old) {
		t.Fatalf("%s has no %q", name, old)
	}
	write(t, project, name, strings.Replace(before, old, changed, 1))
}

// message is the one of the last commit.
func message(t *testing.T, project string) string {
	t.Helper()
	cmd, err := gitx.Command(project, "log", "-1", "--format=%B")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// question opens the decision that comes next.
func question(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	contains(t, p.screen(), toDecide, "enter opens the decision")
	p.press(enter)
	if !strings.Contains(p.screen(), "the plan of tips") {
		t.Fatalf("enter does not open the decision:\n%s", p.screen())
	}
	return p
}

func TestDecisionViews(t *testing.T) {
	project := proposed(t)
	question(t, project, sizes[0]) // fails at once if there is no such screen
	for name, keys := range map[string][]tea.KeyPressMsg{
		"plan":    nil,
		"end":     {end},
		"request": {letter('c'), letter('N'), letter('o'), enter, letter('?')},
		"help":    {help},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				p := question(t, project, size)
				p.press(keys...)
				golden.RequireEqual(t, withoutSHAs(p.screen()))
			})
		}
	}
}

// The agent of a killed loop has changed the plan in a commit, and the plan looks as if the person had written all of it.
func TestAPlanThatAKilledSessionChanged(t *testing.T) {
	project := proposed(t)
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", project}, args...)...).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	state := []string{"feature=" + path.Dir(planFile), "branch=" + git("branch", "--show-current"), "task=T01", "stage=3-build", "before=" + git("rev-parse", "HEAD"), ""}
	replace(t, project, planFile, "Half a cent or more is rounded up", "Every cent is dropped")
	commit(t, project, "build: T01")
	if err := os.WriteFile(filepath.Join(project, ".git", "production-line.0"), []byte(strings.Join(state, "\x00")), 0o600); err != nil {
		t.Fatal(err)
	}
	p := question(t, project, size{width: 100, height: 60})
	contains(t, p.screen(), "T01 3-build was interrupted", "Commits since it began changed "+planFile, planFile+" since T01 3-build began",
		"- - AC-01", "+ - AC-01", "Every cent is dropped", "a approve")
}

func TestApproveWithOneKey(t *testing.T) {
	project := proposed(t)
	p := question(t, project, sizes[0])
	p.press(down, pageDown, end, start, letter('a'))
	contains(t, message(t, project), "docs: approve the plan of tips")
	contains(t, text(t, project, planFile), "- Status: APPROVED\n")
	contains(t, p.screen(), "2-test T01", "docs: approve the plan of tips")

	// It is about the last decision only until the person goes on.
	p.press(letter('r'))
	lacks(t, p.screen(), "docs: approve")
}

func TestARequestNeedsItsText(t *testing.T) {
	for char, subject := range map[rune]string{'c': "request changes to", 'r': "reject"} {
		t.Run(subject, func(t *testing.T) {
			project := proposed(t)
			before := message(t, project)
			p := question(t, project, sizes[0])
			p.press(letter(char), ctrlS)
			contains(t, p.screen(), "needs a reason")
			p.press(letter('x'), escape)
			contains(t, p.screen(), "a approve")
			if got := message(t, project); got != before {
				t.Fatalf("without a text it commits %q", got)
			}
			// The text is still there after esc, for whoever presses it by mistake.
			p.press(letter(char))
			contains(t, p.screen(), "┃ x")
			p.press(tea.KeyPressMsg{Code: tea.KeyBackspace})
			p.write("No quiet a, r or q?")
			p.press(enter)
			p.send(tea.PasteMsg{Content: "Two lines"})
			contains(t, p.screen(), "No quiet a, r or q?", "Two lines", "ctrl+s")
			p.press(ctrlS)
			contains(t, message(t, project), "docs: "+subject+" the plan of tips\n\n> No quiet a, r or q?\n> Two lines")
			lacks(t, text(t, project, planFile), "APPROVED\n")
		})
	}
}

// Nobody has seen the new version yet, so the same key again, or one that is held down, does not approve it.
func TestAChangedFileIsShownAgain(t *testing.T) {
	project := proposed(t)
	before := message(t, project)
	p := question(t, project, sizes[1])
	replace(t, project, planFile, "More than before.", "Something else.")
	p.press(letter('a'), letter('a'), letter('a'))
	contains(t, p.screen(), "changed since it was shown", "Something else.", "enter")
	if got := message(t, project); got != before {
		t.Fatalf("it commits %q", got)
	}
	p.press(enter)
	contains(t, p.screen(), "a approve")
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve the plan of tips")
}

func TestARefusedDecisionStaysOnTheScreen(t *testing.T) {
	project := proposed(t)
	p := question(t, project, sizes[0])
	t.Setenv("PL_STAGE", "4-review")
	p.press(letter('a'))
	contains(t, p.screen(), "PL_STAGE is set", "a approve", "- Status: PROPOSED")
	contains(t, text(t, project, planFile), "- Status: PROPOSED\n")
	p.press(escape)
	contains(t, p.screen(), "Next action")
}

// The decision is in Git, whatever comes after that.
func TestADecisionWithAProblem(t *testing.T) {
	project := proposed(t)
	p := question(t, project, sizes[0])
	write(t, project, ".git/hooks/reference-transaction", "#!/bin/sh\n[ \"$1\" != committed ] || touch .git/index.lock\n")
	if err := os.Chmod(filepath.Join(project, ".git/hooks/reference-transaction"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve the plan of tips")
	contains(t, p.screen(), "Decided", "docs: approve the plan of tips (", "✗ the index still has the old text")
	lacks(t, p.screen(), "Nothing was decided", "hook")
}

// Only a key decides. What the terminal pastes, or a key of another screen, does not.
func TestOnlyItsKeysDecide(t *testing.T) {
	project := proposed(t)
	before := message(t, project)
	p := use(t, project, sizes[0])
	p.press(letter('a'), letter('c'), letter('x'))
	p.press(enter)
	p.send(tea.PasteMsg{Content: "a"})
	p.press(enter, letter('d'), letter('y'), letter('A'), tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}, help, letter('a'), help)
	contains(t, p.screen(), "the plan of tips", "a approve")
	if got := message(t, project); got != before {
		t.Errorf("it commits %q", got)
	}
}

// While spl writes, q waits. Ctrl+C takes the decision back and then quits.
func TestQuittingDuringADecision(t *testing.T) {
	project := proposed(t)
	before := text(t, project, planFile)
	p := question(t, project, sizes[0])
	write(t, project, ".git/hooks/pre-commit", "#!/bin/sh\nsleep 60\n")
	if err := os.Chmod(filepath.Join(project, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	writing := p.start(letter('a'))
	for _, key := range []tea.KeyPressMsg{letter('q'), letter('a'), escape, enter} {
		if _, cmd := p.app.Update(key); cmd != nil {
			t.Errorf("%s does something while spl writes", key)
		}
	}
	contains(t, p.screen(), "Writing the decision", "ctrl+c")
	p.press(ctrlC)
	answer := writing()
	app, cmd := p.app.Update(answer)
	if p.app = app; cmd == nil {
		t.Fatal("it does not quit")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("it does not quit")
	}
	if got := text(t, project, planFile); got != before {
		t.Errorf("the plan is\n%s", got)
	}
}

func TestDecideOpensOnlyOneDecision(t *testing.T) {
	project := proposed(t)
	p := &person{t, tui.Decide(project, planFile, "Status", "PROPOSED"), sizes[0]}
	p.resize(sizes[0])
	p.run(p.app.Init())
	contains(t, p.screen(), "the plan of tips", "c revise")
	lacks(t, p.screen(), "a approve", "r reject")
	p.press(letter('a'), letter('r'))
	if got := tui.Decided(p.app); got != "" {
		t.Errorf("another key decides %q", got)
	}
	if _, cmd := p.app.Update(escape); cmd == nil {
		t.Error("esc does not end it")
	}
	p.press(letter('c'))
	p.write("More.")
	writing := p.start(ctrlS)
	app, cmd := p.app.Update(writing())
	if p.app = app; cmd == nil {
		t.Error("it does not end after the decision")
	}
	contains(t, tui.Decided(p.app), "docs: request changes to the plan of tips")
}

func TestDecideAFindingAndALearning(t *testing.T) {
	project := proposed(t)
	replace(t, project, planFile, "- Status: PROPOSED", "- Status: APPROVED")
	write(t, project, tasksFile, strings.ReplaceAll(text(t, project, tasksFile), "- [ ]", "- [x]"))
	replace(t, project, reviewFile, "- Decision: APPROVED", "- Decision: PENDING")
	write(t, project, ".production-line/LEARNINGS.md", "# Learnings\n\n## L-001 — Count\n\n- Status: PROPOSED\n- Occurrences: 1\n\n### Evidence\n\n- tips/R-001\n")
	p := use(t, project, sizes[0])
	p.press(enter)
	// It opens at the finding, and the title stays above it.
	contains(t, p.screen(), "R-001 of tips", "### R-001", "- Decision: PENDING", "a approve • r reject • d defer • esc back • ? help • q quit")
	p.press(letter('d'))
	contains(t, message(t, project), "docs: defer R-001 of tips")
	p.press(enter)
	contains(t, p.screen(), "L-001", "- Status: PROPOSED")
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve L-001")
}

func TestADecisionThatCannotBeRead(t *testing.T) {
	project := proposed(t)
	p := use(t, project, sizes[0])
	if err := os.Remove(filepath.Join(project, tasksFile)); err != nil {
		t.Fatal(err)
	}
	p.press(enter)
	contains(t, p.screen(), "Error", "TASKS.md", "esc back")
	p.press(letter('a'), escape)
	contains(t, p.screen(), "Next action", "1-plan")
}
