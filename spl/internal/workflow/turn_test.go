package workflow_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// turned is what a turn of a stage left that did this, and if there is a result to check.
func (r repo) turned(stage string, do func(r repo)) (left *workflow.Left, whole bool) {
	r.Helper()
	service := workflow.Service{Root: r.root}
	outside, err := service.Turn(feature, stage)
	if err != nil {
		r.Fatal(err)
	}
	outside.Request = artifacts.RequestIn(r.read(requirements))
	if err := outside.Begin(); err != nil {
		r.Fatal(err)
	}
	do(r)
	if left, err = outside.Left(); err != nil {
		r.Fatal(err)
	}
	return left, outside.IsWhole(left)
}

const (
	proposedStatus = "- Status: PROPOSED"
	approvedStatus = "- Status: APPROVED"
	waits          = "the Status is PROPOSED, not APPROVED"
	more           = " All of it."
	forged         = "only a person decides, but the Status is "
)

// A turn can end with a question, so it has to leave nothing. The words and the decisions of the person stay theirs.
func TestWhatATurnMayLeave(t *testing.T) {
	for name, test := range map[string]struct {
		stage     string
		committed string // the status of the requirements
		do        func(r repo)
		problems  []string // a part of each
		whole     bool
		history   bool
	}{
		"a question":                {stage: workflow.Requirements, do: func(repo) {}},
		"a question about the plan": {stage: workflow.Plan, do: func(repo) {}},
		"requirements": {stage: workflow.Requirements, whole: true, do: func(r repo) {
			r.edit(requirements, criterion, criterion+"- AC-02: Half a cent is rounded up.\n")
		}},
		"a plan": {stage: workflow.Plan, whole: true, do: func(r repo) {
			r.edit(plan, approvedStatus, proposedStatus)
			r.write(tasks, "# Tasks")
		}},
		"half a plan": {stage: workflow.Plan, do: func(r repo) {
			r.edit(plan, approvedStatus, proposedStatus)
			r.remove(tasks)
		}, problems: []string{tasks + " is no regular file any more"}},
		"other words in the request": {stage: workflow.Requirements, whole: true, do: func(r repo) {
			r.edit(requirements, "> Split a tip.", "> Split the bill.")
		}, problems: []string{requirements + ": the session changed the request"}},
		"no requirements any more": {stage: workflow.Requirements, do: func(r repo) { r.remove(requirements) },
			problems: []string{requirements + " is no regular file any more", "the session changed the request"}},
		"approved requirements": {stage: workflow.Requirements, whole: true, do: func(r repo) {
			r.edit(requirements, "\n"+proposedStatus+"\n", "\n"+approvedStatus+"\n")
		}, problems: []string{forged + "APPROVED"}},
		"rejected requirements": {stage: workflow.Requirements, whole: true, do: func(r repo) {
			r.edit(requirements, "\n"+proposedStatus+"\n", "\n- Status: REJECTED\n")
		}, problems: []string{forged + "REJECTED"}},
		"requirements that a person has rejected": {stage: workflow.Requirements, committed: "- Status: REJECTED", whole: true, do: func(r repo) {
			r.edit(requirements, criterion, criterion+more)
		}},
		"an approved plan that is another one": {stage: workflow.Plan, whole: true, do: func(r repo) {
			r.write(plan, r.read(plan)+"\nMore.\n")
		}, problems: []string{forged + "APPROVED"}},
		"the file of the other stage": {stage: workflow.Plan, whole: true, do: func(r repo) {
			r.edit(requirements, criterion, criterion+more)
		}, problems: []string{"1-plan may write only " + plan + ", " + tasks + ", but these changed: " + requirements}},
		"code": {stage: workflow.Requirements, whole: true, do: func(r repo) { r.write("bill.go", "package bill") },
			problems: []string{"0-requirements may write only " + requirements + ", but these changed: bill.go"}},
		"a commit": {stage: workflow.Requirements, whole: true, history: true, do: func(r repo) {
			r.edit(requirements, "\n"+proposedStatus+"\n", "\n"+approvedStatus+"\n")
			r.save("")
		}, problems: []string{"0-requirements may not commit, but it made ", forged + "APPROVED"}},
		"another branch": {stage: workflow.Plan, history: true, do: func(r repo) { r.git("switch", "-q", "-c", "other") },
			problems: []string{"branch"}},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r.T = t
			status := proposedStatus
			if test.committed != "" {
				status = test.committed
			}
			r.require(status, criterion)
			r.save("")

			left, whole := r.turned(test.stage, test.do)

			if len(left.Problems) != len(test.problems) || left.Missing != "" {
				t.Fatalf("the problems are %q, want %q, and %q is missing", left.Problems, test.problems, left.Missing)
			}
			for i, want := range test.problems {
				if !strings.Contains(left.Problems[i], want) {
					t.Errorf("the problem is %q, want %q", left.Problems[i], want)
				}
			}
			if whole != test.whole || left.History != test.history {
				t.Errorf("whole %t, history %t", whole, left.History)
			}
		})
	}
}

func TestOnlyTwoStagesHaveTurns(t *testing.T) {
	r := newRepo(t)
	service := workflow.Service{Root: r.root}
	for _, stage := range append([]string{workflow.Discovery, workflow.Test, workflow.Decide, ""}, alone...) {
		if _, err := service.Turn(feature, stage); err == nil {
			t.Errorf("%q has turns", stage)
		}
	}
}

// Stage 0 needs only the approved PROJECT.md in its last commit, and stage 1 the requirements too.
func TestWhatBlocksTheConversation(t *testing.T) {
	r := newRepo(t)
	r.require(approvedStatus, criterion)
	r.save("")
	r.edit(plan, approvedStatus, proposedStatus) // a plan that is being written blocks nobody
	r.blocks(workflow.Requirements)
	r.blocks(workflow.Plan)
	r.edit(requirements, criterion, criterion+more)
	r.blocks(workflow.Requirements)
	r.blocks(workflow.Plan, workflow.Uncommitted)
	r.git("checkout", requirements)
	r.edit(projectFile, "- Allowed commands: go", "- Allowed commands: go, curl")
	r.blocks(workflow.Requirements, workflow.Uncommitted)
	r.blocks(workflow.Plan, workflow.Uncommitted)
}

// A person who asked for changes waits for the agent, and not the other way round. A new version waits for them again.
func TestNextAfterARequestForChanges(t *testing.T) {
	r := newRepo(t)
	ask := func(files ...string) string {
		t.Helper()
		var trailers []string
		for _, file := range files {
			trailers = append(trailers, "Changes-Requested: "+file)
		}
		r.git("add", "-A")
		r.git("commit", "-q", "--allow-empty", "-m", "docs: request changes\n\n> In cents.\n\n"+strings.Join(trailers, "\n"))
		return r.git("rev-parse", "--short=7", "HEAD")
	}
	check := func(stage, reason string) {
		t.Helper()
		if next := r.next(); next.Stage != stage || !strings.HasSuffix(next.Reason, reason) {
			t.Errorf("the next action is %+v, want %s and %q", next, stage, reason)
		}
	}
	r.require(proposedStatus, criterion)
	sha := ask(requirements)
	check(workflow.Requirements, ":3: changes were requested in "+sha)
	r.edit(requirements, criterion, criterion+" In cents.")
	check(workflow.Decide, waits)
	r.save("")
	check(workflow.Decide, waits)

	r.edit(requirements, "\n"+proposedStatus+"\n", "\n"+approvedStatus+"\n")
	r.edit(plan, approvedStatus, proposedStatus)
	sha = ask(plan)
	check(workflow.Plan, ": changes were requested in "+sha)
	before := r.read(tasks)
	r.write(tasks, before+"\n") // the plan and its tasks are one version
	check(workflow.Decide, waits)
	r.write(tasks, before)
	r.write("bill.go", "package bill // another commit changes nothing about that")
	r.save("")
	check(workflow.Plan, ": changes were requested in "+sha)
	if !slices.Contains(strings.Fields(r.git("log", "--format=%h", "--abbrev=7", "-2")), sha) {
		t.Error("the request is not the commit before")
	}
}
