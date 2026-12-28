package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const statusField = "Status"

// asksNothing expects that nobody can decide about a file, on the screen and with spl decide.
func (a alone) asksNothing(file string) {
	a.Helper()
	if _, err := app.ReadQuestion(a.Context(), a.root, file, statusField); err == nil || !strings.Contains(err.Error(), seen) {
		a.Errorf("the question about %s: the error is %v, want one with %q", file, err, seen)
	}
	if err := app.CanDecide(a.Context(), a.root, file, statusField, app.Approved); err == nil || !strings.Contains(err.Error(), seen) {
		a.Errorf("spl decide %s: the error is %v, want one with %q", file, err, seen)
	}
}

// loops starts the loop with an agent that waits, and stops it.
func (a alone) loops(feature string) error {
	a.Helper()
	one, err := app.StartLoop(a.root, []string{"--agent", "first", feature, "1"}, "", nil, nil, nil)
	if err != nil {
		return err
	}
	return one.Stop()
}

// A decision would be a commit on top, so nobody would look at what the agent has committed beside the file on the screen.
func TestNoDecisionOverACommitOfTheAgent(t *testing.T) {
	asked := strings.Replace(approvedRequirements, "APPROVED", "PROPOSED", 1)
	k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: asked}},
		testagent.Step{Commits: true, Writes: map[string]string{goAsked: asked, "new.go": "package bill\n"}})
	k.says(request)
	before := k.asks(goAsked, statusField)
	k.says("Go on.")
	left := k.alone.says("rev-parse", "HEAD")

	if _, err := before.Decide(t.Context(), app.Approved, ""); err == nil || !strings.Contains(err.Error(), seen) {
		t.Errorf("the key: the error is %v, want one with %q", err, seen)
	}
	k.asksNothing(goAsked)
	k.asksNothing(projectFile)
	same(t, k.alone.says("rev-parse", "HEAD"), left)
	same(t, k.changes(), "")
	k.blocked(true)

	k.git("commit", "-q", "--allow-empty", "-m", "seen")
	k.alone.decides(goAsked, statusField, app.Approved, "")
}

// Only an approved plan runs, and the agent cannot approve one, also not of another feature.
func TestNoLoopAfterACommitOfTheAgent(t *testing.T) {
	k := newTalk(t, testagent.Step{}, approving(t), testagent.Step{Hangs: true})
	k.says(request)
	k.decides(app.Approved, "")
	k.says("")
	k.write("docs/other/TASKS.md", "")
	for _, feature := range []string{goTips, "docs/other"} {
		if err := k.loops(feature); err == nil || !strings.Contains(err.Error(), seen) {
			t.Errorf("the loop of %s: the error is %v, want one with %q", feature, err, seen)
		}
	}
	if code, _, err := app.RunLoop(k.root, []string{goTips}, "", nil, nil, nil); err == nil || !strings.Contains(err.Error(), seen) {
		t.Errorf("spl loop: %d, %v, want an error with %q", code, err, seen)
	}
	same(t, len(k.turns()), 2)
	if err := os.RemoveAll(filepath.Join(k.root, "docs")); err != nil {
		t.Fatal(err)
	}
	k.git("commit", "-q", "--allow-empty", "-m", "seen")
	if err := k.loops(goTips); err != nil {
		t.Error(err)
	}
}

// A stage without a conversation may not commit either, and nothing goes on from what it says there.
func TestACommitOfAStageThatMayNotMakeOne(t *testing.T) {
	for _, stage := range []string{workflow.Review, workflow.Learn} {
		t.Run(stage, func(t *testing.T) {
			a := newAlone(t, testagent.Step{Commits: true, Writes: map[string]string{"new.go": "package bill\n"}})
			atTerminal(t)
			start := a.says("rev-parse", "HEAD")
			if end := a.runs(stage); end.Failed == nil || a.says("rev-parse", "HEAD") == start {
				t.Fatalf("the end is %+v", end)
			}
			a.blocked(true)
			a.asksNothing(goPlan)
			if _, err := a.starts(stage); err == nil || !strings.Contains(err.Error(), seen) {
				t.Errorf("the stage again: the error is %v, want one with %q", err, seen)
			}
			if err := a.loops(goTips); err == nil || !strings.Contains(err.Error(), seen) {
				t.Errorf("the loop: the error is %v, want one with %q", err, seen)
			}
			a.git("reset", "-q", "--hard", start)
			a.blocked(false)
		})
	}
}

// Stage 9 commits what it does, so that is not left over.
func TestACommitThatAStageMayMake(t *testing.T) {
	a := newAlone(t)
	atTerminal(t)
	a.write(goLearnings, text(t, "../testagent/testdata/go/8-learn/LEARNINGS.md"))
	a.decide(goLearnings, "- Status: PROPOSED", "- Status: APPROVED")
	before := a.says("rev-parse", "HEAD")
	if end := a.runs(workflow.ApplyLearning); end.Failed != nil || a.says("rev-parse", "HEAD") == before {
		t.Fatalf("stage 9 made no commit: %+v", end)
	}
	a.blocked(false)
	a.asks(goPlan, statusField)
	if err := a.loops(goTips); err != nil {
		t.Error(err)
	}
}

// The person can still decide, and knows what spl does not know.
func TestADecisionWithoutTheDatabase(t *testing.T) {
	k := newTalk(t)
	k.says(request)
	same(t, k.asks(goAsked, statusField).Note, "")
	if err := os.WriteFile(filepath.Join(k.root, ".git", "spl", "spl.db"), []byte("no database at all, only a text"), 0o600); err != nil {
		t.Fatal(err)
	}
	question := k.asks(goAsked, statusField)
	has(t, "the note", question.Note, "spl cannot say if an earlier session made a commit: ")
	question.InConversation()
	if strings.Contains(question.Note, "APPROVED") {
		t.Errorf("there is no plan, and the note is %q", question.Note)
	}
	k.alone.decides(goAsked, statusField, app.Approved, "")
}

// afterItsCommit lets the agent go on with Git after its commit. The hook is there before the session, and gone after goes.
func (r repo) afterItsCommit(script string) (goes func()) {
	r.Helper()
	hook := filepath.Join(r.root, ".git", "hooks", "post-commit")
	text := "#!/bin/sh\n[ \"$(git log -1 --format=%s)\" != 'a commit of the agent' ] || { " + script + "; }\n"
	if err := errors.Join(os.MkdirAll(filepath.Dir(hook), 0o755), os.WriteFile(hook, []byte(text), 0o755)); err != nil {
		r.Fatal(err)
	}
	return func() {
		if err := os.Remove(hook); err != nil {
			r.Fatal(err)
		}
	}
}

// committed is a conversation whose agent has approved its own plan in a commit, and did this with Git after that.
func committed(t *testing.T, script string) (k *talk, start, said string) {
	t.Helper()
	k = newTalk(t, testagent.Step{}, approving(t))
	k.git("branch", "elsewhere")
	goes := k.afterItsCommit(script)
	k.says(request)
	k.decides(app.Approved, "")
	start = k.alone.says("rev-parse", "HEAD")
	said = k.says("")
	goes()
	return k, start, said
}

// hasFeature makes the directory of the feature on a branch that does not have it.
func (k *talk) hasFeature() {
	k.Helper()
	if err := os.MkdirAll(filepath.Join(k.root, goTips), 0o755); err != nil {
		k.Fatal(err)
	}
}

// isUnseen checks everything that goes on from the last commit.
func (k *talk) isUnseen(want bool) {
	k.Helper()
	k.hasFeature()
	k.blocked(want)
	now, err := k.Look(k.Context())
	if err != nil {
		k.Fatal(err)
	}
	if strings.Contains(now.Missing, seen) != want {
		k.Errorf("the conversation stands at %+v, want an unseen commit: %t", now, want)
	}
	if !want {
		return
	}
	k.asksNothing(goAsked)
	if err := k.loops(goTips); err == nil || !strings.Contains(err.Error(), seen) {
		k.Errorf("the loop: the error is %v, want one with %q", err, seen)
	}
}

// Wherever a person goes after two commits of the agent, none of them is the last one without a word about it.
func TestTheWaysFromACommitOfTheAgent(t *testing.T) {
	const second = "echo x > second.txt; git add second.txt; git commit -qm 'a second commit'"
	k, start, _ := committed(t, second)
	branch, end := k.alone.says("symbolic-ref", "--short", "HEAD"), k.alone.says("rev-parse", "HEAD")
	same(t, k.alone.says("rev-parse", "HEAD~2"), start)
	k.git("switch", "-q", "elsewhere")
	k.git("commit", "-q", "--allow-empty", "-m", "somebody else")
	const commit, onTop = "commit -q --allow-empty -m mine", "switch -q --detach elsewhere"
	for name, test := range map[string]struct {
		does   string // the commands of Git, on the branch
		unseen bool
	}{
		"nothing":                      {"", true},
		"one taken back":               {"reset -q --hard HEAD~", true},
		"both taken back":              {"reset -q --hard HEAD~2", false},
		"the first checked out":        {"switch -q --detach HEAD~", true},
		"an earlier one checked out":   {"switch -q --detach HEAD~2", false},
		"another branch at the first":  {"switch -q -C new HEAD~", true},
		"another branch":               {"switch -q elsewhere", false},
		"another branch and back":      {"switch -q elsewhere;switch -q " + branch, true},
		"moved on another branch":      {"rebase -q elsewhere", true},
		"moved, and one taken back":    {"rebase -q elsewhere;reset -q --hard HEAD~", true},
		"moved, and both taken back":   {"rebase -q elsewhere;reset -q --hard HEAD~2", false},
		"the first copied":             {onTop + ";cherry-pick " + end + "~", true},
		"the first copied back":        {"reset -q --hard HEAD~2;cherry-pick " + end + "~", true},
		"both in another branch":       {"switch -q --detach " + start + ";merge -q --ff-only " + end, true},
		"both merged with a commit":    {onTop + ";merge -q --no-ff -m merge " + end, false},
		"another text for the last":    {"commit -q --amend -m mine", false},
		"the last undone":              {"revert --no-edit HEAD", false},
		"a commit on top":              {commit, false},
		"a commit on top, taken back":  {commit + ";reset -q --hard HEAD~", true},
		"a commit in place of the two": {"reset -q --soft HEAD~2;" + commit, false},
	} {
		t.Run(name, func(t *testing.T) {
			inside := &talk{alone{repo{t, k.root}, k.agent}, k.Conversation}
			inside.git("switch", "-q", branch)
			inside.git("reset", "-q", "--hard", end)
			for command := range strings.SplitSeq(test.does, ";") {
				if command != "" {
					inside.git(strings.Fields(command)...)
				}
			}
			inside.isUnseen(test.unseen)
		})
	}
}

// The message says how far to go back, and that is enough.
func TestTheWayBackFromACommitOfTheAgent(t *testing.T) {
	k, start, _ := committed(t, "git commit -q --allow-empty -m again")
	last := k.alone.says("rev-parse", "HEAD")
	k.stands(workflow.Plan, "", "the last commit ("+last[:7]+") ")
	k.stands(workflow.Plan, "", "git diff "+start[:7]+" HEAD")
	k.stands(workflow.Plan, "", "git reset "+start[:7])
	k.git("reset", "-q", start[:7])
	k.isUnseen(false)
	k.stands(workflow.Plan, "", uncommitted)
}

// What the agent leaves on a branch is still there when somebody goes back to it.
func TestAnAgentThatCommitsAndGoesAway(t *testing.T) {
	k, start, said := committed(t, "git switch -q elsewhere")
	left := k.alone.says("rev-parse", "@{-1}")
	has(t, "the turn", said, "the branch changed")
	has(t, "the turn", said, "1-plan may not commit, but it made "+left[:7])
	k.hasFeature()
	k.isUnseen(true) // somebody has to look why it is there
	k.git("switch", "-q", "-")
	k.isUnseen(true)
	k.refusesToOpen(seen)
	k.git("reset", "-q", start)
	k.isUnseen(false)
}

// A turn may not go back to what a person decided before either, and after a new start spl still knows it.
func TestAnAgentThatGoesBack(t *testing.T) {
	k := newTalk(t, testagent.Step{}, testagent.Step{Commits: true})
	goes := k.afterItsCommit("git reset -q --hard HEAD~2")
	k.says(request)
	k.decides(app.Approved, "")
	start := k.alone.says("rev-parse", "HEAD")
	k.says("")
	goes()
	k.hasFeature()
	k = k.alone.opens()
	k.isUnseen(true)
	k.stands(workflow.Requirements, "", "It was at "+start[:7]+" before.")
	k.git("reset", "-q", "--hard", start)
	k.isUnseen(false)
}

// If the agent takes its commit back itself, the last one is that of the person again.
func TestAnAgentThatTakesItsCommitBack(t *testing.T) {
	k, start, said := committed(t, "git reset -q HEAD~")
	same(t, k.alone.says("rev-parse", "HEAD"), start)
	has(t, "the turn", said, "1-plan may not commit, but it made ")
	k.isUnseen(false)
}
