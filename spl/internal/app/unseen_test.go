package app_test

import (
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
