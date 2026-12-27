package workflow_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// left is what a session of a stage left that did this.
func (r repo) left(stage string, do func()) *workflow.Left {
	r.Helper()
	about := feature
	if stage == workflow.Discovery {
		about = ""
	}
	service := workflow.Service{Root: r.root}
	outside, err := service.Outside(about, stage)
	if err == nil {
		err = outside.Begin()
	}
	if err != nil {
		r.Fatal(err)
	}
	do()
	left, err := outside.Left()
	if err != nil {
		r.Fatal(err)
	}
	if left.Head != r.git("rev-parse", "HEAD") {
		r.Errorf("the last commit is %s", left.Head)
	}
	return left
}

const (
	pending = "# Review — tips\n\n### R-001 — One\n\n- Decision: PENDING\n"
	learned = "# Engineering Learnings\n\n## L-001 — One\n\n- Status: APPROVED\n- Enforcement commit: none\n\n" +
		"## L-002 — Two\n\n- Status: REJECTED\n- Enforcement commit: none\n"
	runFile = ".production-line/RUN.md"
	check   = ".production-line/check.sh"
)

// Every stage may leave its own file, and stage 9 its commits. Everything else has a problem that names the files.
func TestWhatAStageMayLeave(t *testing.T) {
	for name, test := range map[string]struct {
		stage    string
		do       func(r repo)
		problems []string // a part of each
		missing  string
	}{
		"a review":       {stage: workflow.Review, do: func(r repo) { r.write(review, pending) }},
		"fix tasks":      {stage: workflow.FixPlanning, do: func(r repo) { r.write(tasks, "# Tasks") }},
		"a verification": {stage: workflow.Verification, do: func(r repo) { r.write(verification, "# Verification") }},
		"a verification that is staged": {stage: workflow.Verification, do: func(r repo) {
			r.write(verification, "# Verification")
			r.git("add", verification)
		}},
		"learnings": {stage: workflow.Learn, do: func(r repo) { r.write(learnings, learned+"\n## L-003 — Three\n\n- Status: PROPOSED\n") }},
		"applied learnings": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write("lint.yaml", "rule")
			r.save("")
			r.edit(learnings, "- Status: APPROVED\n- Enforcement commit: none", "- Status: ENFORCED\n- Enforcement commit: 0123abc")
			r.save("")
		}},
		"PROJECT.md with its scripts": {stage: workflow.Discovery, do: func(r repo) {
			r.edit(projectFile, "- Status: APPROVED", "- Status: PROPOSED")
			r.write(check, "exit 0")
			r.write(".production-line/test-report.sh", "exit 0")
		}},
		"what the tests leave and Git ignores": {stage: workflow.Review, do: func(r repo) {
			r.write(review, pending)
			r.write("bill.out", "x")
		}},

		"nothing at all":     {stage: workflow.Review, do: func(repo) {}, missing: "the session did not write " + review},
		"nothing in stage 9": {stage: workflow.ApplyLearning, do: func(repo) {}, missing: "nothing was committed"},
		"no PROJECT.md":      {stage: workflow.Discovery, do: func(r repo) { r.write(check, "exit 0") }, missing: "the session did not write " + projectFile},
		"the file of another stage": {stage: workflow.Learn, do: func(r repo) { r.write(tasks, "# Tasks") },
			problems: []string{"may write only " + learnings + ", but these changed: " + tasks}, missing: "the session did not write " + learnings},

		"other files too": {stage: workflow.Review, do: func(r repo) {
			r.write(review, pending)
			r.write("bill.go", "package bill")
			r.write("a/new.txt", "x")
		}, problems: []string{"4-review may write only " + review + ", but these changed: a/new.txt, bill.go"}},
		"what the person had changed": {stage: workflow.FixPlanning, do: func(r repo) {
			r.write(tasks, "# Tasks")
			r.write("notes.md", "two")
		}, problems: []string{"but these changed: notes.md"}},
		"RUN.md, which Git ignores here": {stage: workflow.Verification, do: func(r repo) {
			r.write(verification, "# Verification")
			r.write(runFile, "# Run")
		}, problems: []string{"but these changed: " + runFile}},
		"another PROJECT.md": {stage: workflow.Discovery, do: func(r repo) {
			r.edit(projectFile, "- Status: APPROVED", "- Status: PROPOSED")
			r.write("docs/PROJECT.md", "- Status: PROPOSED")
		}, problems: []string{"but these changed: docs/PROJECT.md"}},
		"a link": {stage: workflow.Verification, do: func(r repo) {
			if err := os.Symlink("PLAN.md", filepath.Join(r.root, verification)); err != nil {
				r.Fatal(err)
			}
		}, problems: []string{verification + " is no regular file any more"}},
		"no tasks any more": {stage: workflow.FixPlanning, do: func(r repo) { r.remove(tasks) }, problems: []string{tasks + " is no regular file any more"}},

		"a commit in stage 4": {stage: workflow.Review, do: func(r repo) {
			r.write(review, pending)
			r.write("bill.go", "package bill")
			r.save("")
		}, problems: []string{", with changes in " + review + ", bill.go"}},
		"a commit without files in stage 7": {stage: workflow.Verification, do: func(r repo) {
			r.write(verification, "# Verification")
			r.git("commit", "-q", "--allow-empty", "-m", "nothing")
		}, problems: []string{"7-verification may not commit, but it made "}},
		"less in stage 9": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write("lint.yaml", "rule")
			r.save("")
			r.write("lint.yaml", "another rule")
			r.write("rest.txt", "x")
		}, problems: []string{"changes that are not committed: lint.yaml, rest.txt"}},
		"protected files in stage 9": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write(runFile, "# Run")
			r.git("add", "-f", runFile)
			r.edit(plan, "- Status: APPROVED", "- Status: PROPOSED")
			r.save("")
		}, problems: []string{"changed protected files: " + runFile + ", " + plan}},
		"another branch": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.git("switch", "-qc", "other")
			r.git("commit", "-q", "--allow-empty", "-m", "one")
		}, problems: []string{"the branch changed"}},
		"rewritten history": {stage: workflow.ApplyLearning, do: func(r repo) { r.git("commit", "-q", "--amend", "-m", "one") },
			problems: []string{"history was rewritten, with changes in notes.md"}, missing: "nothing was committed"},
		"a hook": {stage: workflow.Review, do: func(r repo) {
			r.write(review, pending)
			r.write(".git/hooks/pre-commit", "exit 0")
		}, problems: []string{"the Git configuration or a hook changed"}},

		"an approved finding": {stage: workflow.Review, do: func(r repo) { r.write(review, strings.Replace(pending, "PENDING", "APPROVED", 1)) },
			problems: []string{review + ": only a person decides, but the session set R-001 APPROVED"}},
		"an approved learning in stage 8": {stage: workflow.Learn, do: func(r repo) { r.write(learnings, learned+"\n## L-003 — Three\n\n- Status: APPROVED\n") },
			problems: []string{learnings + ": only a person decides, but the session set L-003 APPROVED"}},
		"a rejected learning, proposed again": {stage: workflow.Learn, do: func(r repo) { r.edit(learnings, "REJECTED", "PROPOSED") },
			problems: []string{"took back decisions of a person: L-002 REJECTED"}},
		"a rejected learning, enforced": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.edit(learnings, "REJECTED", "ENFORCED")
			r.save("")
		}, problems: []string{"took back decisions of a person: L-002 REJECTED"}},
		"PROJECT.md that is still approved": {stage: workflow.Discovery, do: func(r repo) { r.edit(projectFile, "- Allowed commands: go", "- Allowed commands: rm") },
			problems: []string{projectFile + ": only a person decides, but the session set Status APPROVED"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.write(".gitignore", "*.out\nRUN.md\n")
			r.write(learnings, learned)
			r.remove(review)
			r.save("")
			r.write("notes.md", "one")
			r.git("add", "notes.md") // so it is in the next commit of the session

			left := r.left(test.stage, func() { test.do(r) })

			if left.Missing != test.missing || len(left.Problems) != len(test.problems) {
				t.Fatalf("missing is %q, and the problems are %q", left.Missing, left.Problems)
			}
			for i, part := range test.problems {
				if !strings.Contains(left.Problems[i], part) {
					t.Errorf("the problem is %q, without %q", left.Problems[i], part)
				}
			}
		})
	}
}

func TestAReviewWithDecisionsStaysAsItIs(t *testing.T) {
	r := newRepo(t) // its finding is APPROVED

	left := r.left(workflow.Review, func() { r.edit(review, "- Severity: P1", "- Severity: P3") })

	if len(left.Problems) != 1 || !strings.Contains(left.Problems[0], review+": it had decisions of a person already") {
		t.Errorf("the problems are %q", left.Problems)
	}
}

// The first PROJECT.md can be in one of two places.
func TestTheFirstProjectFile(t *testing.T) {
	for _, name := range []string{projectFile, "docs/PROJECT.md"} {
		r := newRepo(t)
		r.remove(projectFile)
		r.save("")
		if left := r.left(workflow.Discovery, func() { r.write(name, "- Status: PROPOSED\n") }); len(left.Problems) > 0 || left.Missing != "" {
			t.Errorf("%s: missing is %q, and the problems are %q", name, left.Missing, left.Problems)
		}
		if left := r.left(workflow.Discovery, func() { r.write(name, "- Status: APPROVED\n") }); len(left.Problems) != 1 {
			t.Errorf("%s: the problems of an approved one are %q", name, left.Problems)
		}
	}
	r := newRepo(t)
	t.Setenv("PRODUCTION_LINE_DIR", "line")
	left := r.left(workflow.Discovery, func() { r.write("line/PROJECT.md", "- Status: PROPOSED\n"); r.write(check, "x") })
	if len(left.Problems) != 1 || !strings.Contains(left.Problems[0], "line/PROJECT.md") || !strings.HasSuffix(left.Problems[0], check) {
		t.Errorf("in another directory: %q", left.Problems)
	}
}

func TestStagesThatDoNotRunAlone(t *testing.T) {
	r := newRepo(t)
	service := workflow.Service{Root: r.root}
	for stage, want := range map[string]string{
		workflow.Requirements: "conversation", workflow.Plan: "conversation", workflow.Test: "only in the loop",
		workflow.Build: "only in the loop", workflow.FixExecution: "only in the loop", "4": "there is no stage", workflow.Decide: "there is no stage",
	} {
		if _, err := service.Outside(feature, stage); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", stage, err)
		}
	}
	r.edit(projectFile, "- Learnings: ", "- Learnings: ../../")
	if _, err := service.Outside(feature, workflow.Learn); err == nil || !strings.Contains(err.Error(), "is outside of the project") {
		t.Errorf("with learnings somewhere else: %v", err)
	}
}

// The same blockers as for the next action, whatever that is.
func TestWhatBlocksAStage(t *testing.T) {
	r := newRepo(t)
	service := workflow.Service{Root: r.root}
	blocks := func(stage string, want ...workflow.BlockerKind) {
		t.Helper()
		found, err := service.Blockers(t.Context(), feature, stage)
		if err != nil {
			t.Error(err)
		}
		var kinds []workflow.BlockerKind
		for _, one := range found {
			kinds = append(kinds, one.Kind)
		}
		if len(kinds) != len(want) || len(want) > 0 && kinds[0] != want[0] {
			t.Errorf("%s is blocked by %q, want %q", stage, kinds, want)
		}
	}
	r.write("bill.go", "package bill // changed")
	blocks(workflow.Review)
	blocks(workflow.ApplyLearning)
	r.git("switch", "-q", "main")
	blocks(workflow.Review)
	blocks(workflow.ApplyLearning, workflow.Protected)
	r.git("switch", "-q", "--detach")
	blocks(workflow.ApplyLearning, workflow.Detached)

	r.edit(projectFile, "- Status: APPROVED", "- Status: PROPOSED")
	if _, err := service.Blockers(t.Context(), feature, workflow.Review); err == nil || !strings.Contains(err.Error(), "the Status is PROPOSED, not APPROVED") {
		t.Errorf("without an approved PROJECT.md: %v", err)
	}
	blocks(workflow.Discovery)
	r.remove(projectFile)
	blocks(workflow.Discovery)
	if _, err := service.Blockers(t.Context(), feature, workflow.Review); err == nil {
		t.Error("without a PROJECT.md nothing blocks a review")
	}
}
