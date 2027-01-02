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
		more.WriteString("### " + id + " — More\n\n- Decision: PENDING\n\n")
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

// twoFindings is the review of the project with a second finding.
func (r repo) twoFindings(first, second string) {
	r.Helper()
	r.replace(reviewFile, "- Decision: PENDING", "- Decision: "+first)
	r.replace(reviewFile, "## Risks", "### R-002 — More\n\n- Decision: "+second+"\n\n## Risks")
}

// One key is one decision. The commit has the whole file, so it must not bring another decision that no key gave.
func TestNoDecisionBesideOneThatNoKeyGave(t *testing.T) {
	const noCommitHasIt = "the last commit does not have that"
	another := strings.Replace(learned, "# Engineering Learnings\n\n## L-001", "## L-002", 1)
	for name, test := range map[string]struct {
		file, of string
		prepare  func(r repo)
		want     []string
	}{
		"a finding": {reviewFile, "R-002", func(r repo) { r.twoFindings("APPROVED", "PENDING") },
			[]string{reviewFile + ": R-001 is APPROVED", noCommitHasIt, "PENDING"}},
		"a finding in a new file": {reviewFile, "R-001", func(r repo) {
			r.git("rm", "-q", "--cached", reviewFile)
			r.git("commit", "-qm", "docs: no review")
			r.twoFindings("PENDING", "DEFERRED")
		}, []string{"R-002 is DEFERRED", noCommitHasIt}},
		"two findings": {reviewFile, "R-003", func(r repo) {
			r.twoFindings("REJECTED", "APPROVED")
			r.replace(reviewFile, "## Risks", "### R-003 — Most\n\n- Decision: PENDING\n\n## Risks")
		}, []string{"R-001 is REJECTED, R-002 is APPROVED", noCommitHasIt}},
		"a decision that is gone": {reviewFile, "R-002", func(r repo) {
			r.twoFindings("REJECTED", "PENDING")
			r.git("commit", "-qm", "docs: reject R-001", reviewFile)
			r.replace(reviewFile, "- Decision: REJECTED", "- Decision: PENDING")
		}, []string{"R-001 is not REJECTED any more"}},
		"another decision than the one in Git": {reviewFile, "R-002", func(r repo) {
			r.twoFindings("REJECTED", "PENDING")
			r.git("commit", "-qm", "docs: reject R-001", reviewFile)
			r.replace(reviewFile, "- Decision: REJECTED", "- Decision: APPROVED")
		}, []string{"R-001 is APPROVED", noCommitHasIt}},
		"a learning": {learningFile, "L-001", func(r repo) {
			r.write(learningFile, learned+"\n"+strings.Replace(another, "PROPOSED", "APPROVED", 1))
		}, []string{learningFile + ": L-002 is APPROVED", noCommitHasIt, "PROPOSED"}},
		"a learning that nobody enforced": {learningFile, "L-001", func(r repo) {
			r.write(learningFile, learned+"\n"+strings.Replace(another, "PROPOSED", "ENFORCED", 1))
		}, []string{"L-002 is ENFORCED", noCommitHasIt}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newProposal(t)
			test.prepare(r)
			_, err := app.ReadQuestion(t.Context(), r.root, test.file, test.of)
			if err == nil {
				t.Fatal("there is a question")
			}
			has(t, "the error", err.Error(), test.want...)
			if err := app.CanDecide(t.Context(), r.root, test.file, test.of, app.Approved); err == nil {
				t.Error("spl decide goes on")
			}
		})
	}
}

// What the decision is about is on the screen, so the person decides about that also if it has a value already.
func TestADecisionThatNoCommitHas(t *testing.T) {
	r := newProposal(t)
	r.twoFindings("APPROVED", "PENDING")
	if got := r.asks(reviewFile, "R-001").Value; got != "APPROVED" {
		t.Errorf("the value is %s", got)
	}
	r.decides(reviewFile, "R-001", app.Approved, "")
	r.decides(reviewFile, "R-002", app.Rejected, "")
}
