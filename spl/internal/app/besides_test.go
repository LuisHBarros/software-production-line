package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

func (r repo) besides(file, of, want string) {
	r.Helper()
	if got := r.asks(file, of).Besides; got != want {
		r.Errorf("besides %s it has %q, want %q", of, got, want)
	}
}

// The commit has all of the file, so the person has to know what else is in it.
func TestWhatElseADecisionCommits(t *testing.T) {
	r := newProposal(t)
	r.besides(reviewFile, "R-001", "")
	r.besides(planFile, "Status", "") // all of it is what they decide
	r.besides(learningFile, "L-001", "all of LEARNINGS.md, which is not in Git yet")

	r.replace(reviewFile, "- Severity: P1", "- Severity: P2")
	r.besides(reviewFile, "R-001", "the text of R-001")
	var more strings.Builder
	for _, id := range []string{"R-002", "R-003", "R-004"} {
		more.WriteString("### " + id + " — More\n\n- Decision: APPROVED\n\n")
	}
	r.replace(reviewFile, "## Risks", more.String()+"## Risks")
	r.besides(reviewFile, "R-001", "the text of R-001, R-002, R-003 and 1 more")
	r.replace(reviewFile, "None.", "Some.")
	r.besides(reviewFile, "R-003", "R-001, R-002, the text of R-003 and 2 more")
	r.decides(reviewFile, "R-001", app.Approved, "")
	r.besides(reviewFile, "R-001", "")
	r.replace(reviewFile, "Some.", "None.")
	r.besides(reviewFile, "R-001", "other lines")
}

// What the person saw is what changes since the last commit. With another one, the decision can take that back.
func TestADecisionAfterAnotherCommitOfTheReview(t *testing.T) {
	r := newProposal(t)
	question := r.asks(reviewFile, "R-001")
	ours := r.read(reviewFile)
	r.replace(reviewFile, "None.", "Some.")
	r.git("commit", "-qam", "docs: theirs")
	r.write(reviewFile, ours)
	head := r.says("rev-parse", "HEAD")

	_, err := question.Decide(context.Background(), app.Approved, "")
	if !errors.Is(err, app.ErrChanged) || !strings.Contains(err.Error(), "another commit") {
		t.Errorf("the error is %v", err)
	}
	if got := r.says("rev-parse", "HEAD"); got != head || r.read(reviewFile) != ours {
		t.Error("it decides")
	}
	again := r.asks(reviewFile, "R-001")
	if question.SameAs(again) {
		t.Error("a person sees the same in both")
	}
	if !again.SameAs(r.asks(reviewFile, "R-001")) {
		t.Error("a person sees something else, and nothing changed")
	}
	r.besides(reviewFile, "R-001", "other lines")
}
