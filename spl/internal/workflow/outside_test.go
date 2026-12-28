package workflow_test

import (
	"os"
	"path/filepath"
	"slices"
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
		before   func(r repo) // or nil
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
		}, problems: []string{", with changes in " + review + ", bill.go, notes.md"}},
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
			problems: []string{"history was rewritten"}, missing: "nothing was committed"},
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
		}, problems: []string{learnings + ": only stage 9 sets ENFORCED, and only for a learning that is APPROVED, but the session set it for L-002"}},
		"a new learning, enforced": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write(learnings, learned+"\n## L-003 — Three\n\n- Status: ENFORCED\n")
			r.save("")
		}, problems: []string{"the session set it for L-003"}},
		"an approved learning, enforced in stage 8": {stage: workflow.Learn, do: func(r repo) { r.edit(learnings, "APPROVED", "ENFORCED") },
			problems: []string{"the session set it for L-001"}},
		"an approved learning, proposed again": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.edit(learnings, "APPROVED", "PROPOSED")
			r.save("")
		}, problems: []string{"took back decisions of a person: L-001 APPROVED"}},
		"an approved learning, deleted": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write(learnings, "# Engineering Learnings\n\n"+learned[strings.Index(learned, "## L-002"):])
			r.save("")
		}, problems: []string{"took back decisions of a person: L-001 APPROVED"}},
		"the plan of another feature in stage 9": {stage: workflow.ApplyLearning, do: func(r repo) {
			r.write(".production-line/features/other/PLAN.md", "- Status: APPROVED")
			r.write(".production-line/features/other/notes.md", "x")
			r.save("")
		}, problems: []string{"changed protected files: .production-line/features/other/PLAN.md"}},
		"what the person had written, in stage 9": {stage: workflow.ApplyLearning, before: func(r repo) { r.write("own.md", "mine") }, do: func(r repo) {
			r.write("lint.yaml", "rule")
			r.save("")
		}, problems: []string{"committed changes that were there before the session: own.md"}},
		"PROJECT.md that is still approved": {stage: workflow.Discovery, do: func(r repo) { r.edit(projectFile, "- Allowed commands: go", "- Allowed commands: rm") },
			problems: []string{projectFile + ": only a person decides, but the session set Status APPROVED"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.write(".gitignore", "*.out\nRUN.md\n")
			r.write(learnings, learned)
			r.remove(review)
			r.save("")
			switch {
			case test.before != nil:
				test.before(r)
			case test.stage != workflow.ApplyLearning: // that one does not start beside changes
				r.write("notes.md", "one")
				r.git("add", "notes.md")
			}

			left := r.left(test.stage, func() { test.do(r) })

			if !slices.EqualFunc(left.Problems, test.problems, strings.Contains) || left.Missing != test.missing {
				t.Errorf("missing is %q, and the problems are %q, want %q", left.Missing, left.Problems, test.problems)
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

// blocks compares the kinds of what blocks a stage.
func (r repo) blocks(stage string, want ...workflow.BlockerKind) {
	r.Helper()
	service := workflow.Service{Root: r.root}
	found, err := service.Blockers(r.Context(), feature, stage)
	if err != nil {
		r.Error(err)
	}
	var kinds []workflow.BlockerKind
	for _, one := range found {
		kinds = append(kinds, one.Kind)
	}
	if !slices.Equal(kinds, want) {
		r.Errorf("%s is blocked by %+v, want %q", stage, found, want)
	}
}

// alone are the stages that run without the loop, but for project-discovery.
var alone = []string{workflow.Review, workflow.FixPlanning, workflow.Verification, workflow.Learn, workflow.ApplyLearning}

// The same blockers as for the next action, whatever that is.
func TestWhatBlocksAStage(t *testing.T) {
	r := newRepo(t)
	r.write(learnings, learned)
	r.remove(review)
	r.save("")
	for _, stage := range alone {
		r.blocks(stage)
	}
	r.write("new.txt", "x")
	r.write("bill.go", "package bill // changed")
	r.blocks(workflow.Review)
	r.blocks(workflow.ApplyLearning, workflow.Changed)
	r.git("checkout", "bill.go")
	r.git("switch", "-q", "main")
	r.write(learnings, learned)
	r.save("")
	r.blocks(workflow.Verification)
	r.blocks(workflow.ApplyLearning, workflow.Protected)
	r.git("switch", "-q", "--detach")
	r.blocks(workflow.ApplyLearning, workflow.Detached)

	service := workflow.Service{Root: r.root}
	r.edit(projectFile, "- Status: APPROVED", "- Status: PROPOSED")
	if _, err := service.Blockers(t.Context(), feature, workflow.Review); err == nil || !strings.Contains(err.Error(), "the Status is PROPOSED, not APPROVED") {
		t.Errorf("without an approved PROJECT.md: %v", err)
	}
	r.blocks(workflow.Discovery)
	r.remove(projectFile)
	r.blocks(workflow.Discovery)
	if _, err := service.Blockers(t.Context(), feature, workflow.Review); err == nil {
		t.Error("without a PROJECT.md nothing blocks a review")
	}
}

// Only what is committed is decided, because a session that failed can have left the rest.
func TestAStageGoesByWhatIsCommitted(t *testing.T) {
	const uncommitted, changed = workflow.Uncommitted, workflow.Changed
	all := map[string][]workflow.BlockerKind{}
	for _, stage := range alone {
		all[stage] = []workflow.BlockerKind{uncommitted}
	}
	for name, test := range map[string]struct {
		do   func(r repo)
		want map[string][]workflow.BlockerKind
	}{
		"another command in PROJECT.md": {func(r repo) { r.edit(projectFile, "- Allowed commands: go", "- Allowed commands: go, curl") }, all},
		"a change that Git does not look for": {func(r repo) {
			r.git("update-index", "--assume-unchanged", projectFile)
			r.edit(projectFile, "- Allowed commands: go", "- Allowed commands: go, curl")
		}, all},
		"another plan":     {func(r repo) { r.write(plan, r.read(plan)+"\nMore.\n") }, all},
		"no plan any more": {func(r repo) { r.remove(plan) }, all},
		"requirements that are new": {func(r repo) {
			r.write(feature+"/REQUIREMENTS.md", "- Status: APPROVED\n\n- AC-01: x\n")
		}, all},
		"a review that is new": {func(r repo) { r.write(review, pending) }, map[string][]workflow.BlockerKind{
			workflow.FixPlanning: {uncommitted}, workflow.Verification: {uncommitted}, workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"a forged review": {func(r repo) { r.write(review, strings.Replace(pending, "PENDING", "APPROVED", 1)) }, map[string][]workflow.BlockerKind{
			workflow.Review: {workflow.Decided}, workflow.FixPlanning: {uncommitted}, workflow.Verification: {uncommitted},
			workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"fix tasks that nobody approved": {func(r repo) { r.write(tasks, r.read(tasks)+"\n") }, map[string][]workflow.BlockerKind{
			workflow.Verification: {uncommitted}, workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"a learning that is new": {func(r repo) { r.write(learnings, learned+"\n## L-003 — Three\n\n- Status: PROPOSED\n") }, map[string][]workflow.BlockerKind{
			workflow.ApplyLearning: {uncommitted}}},
		"a decision about a learning": {func(r repo) { r.edit(learnings, "REJECTED", "DEFERRED") }, map[string][]workflow.BlockerKind{
			workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"a learning that is enforced": {func(r repo) { r.edit(learnings, "REJECTED", "ENFORCED") }, map[string][]workflow.BlockerKind{
			workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"no learnings any more":        {func(r repo) { r.remove(learnings) }, map[string][]workflow.BlockerKind{workflow.Learn: {uncommitted}, workflow.ApplyLearning: {uncommitted}}},
		"a verification that is new":   {func(r repo) { r.write(verification, "# Verification") }, nil},
		"another file that is changed": {func(r repo) { r.write("bill.go", "package bill") }, map[string][]workflow.BlockerKind{workflow.ApplyLearning: {changed}}},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r.T = t
			r.write(learnings, learned)
			r.remove(review)
			r.save("")
			test.do(r)
			for _, stage := range alone {
				r.blocks(stage, test.want[stage]...)
			}
		})
	}
}

// Stage 4 leaves a report with decisions as it is, so a session could only fail.
func TestAReviewThatIsDecidedBlocksTheNextOne(t *testing.T) {
	r := newRepo(t) // its finding is APPROVED
	r.blocks(workflow.Review, workflow.Decided)
	r.edit(review, "- Decision: APPROVED", "- Decision: PENDING")
	r.blocks(workflow.Review)
}

// Whoever asks later has to know a commit that nobody may take for one of a person. Stage 9 has its own.
func TestWhereAStageLeavesHEAD(t *testing.T) {
	for stage, commits := range map[string]bool{workflow.Discovery: false, workflow.Review: false, workflow.FixPlanning: false,
		workflow.Verification: false, workflow.Learn: false, workflow.ApplyLearning: true} {
		t.Run(stage, func(t *testing.T) {
			r := newRepo(t)
			r.write(learnings, learned)
			r.save("")
			start := r.git("rev-parse", "HEAD")
			left := r.left(stage, func() { r.git("commit", "-q", "--allow-empty", "-m", "one") })
			wantStart, wantMade := start, []string{left.Head}
			if commits {
				wantStart, wantMade = "", nil
			}
			if left.Start != wantStart || !slices.Equal(left.Made, wantMade) {
				t.Errorf("it made %v from %q, want %v from %q", left.Made, left.Start, wantMade, wantStart)
			}
		})
	}
}
