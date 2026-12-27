package workflow_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// The files of the Go fixture. Its feature has the open tasks T01 and FIX-001, and a review with the
// approved finding R-001.
const (
	projectFile  = ".production-line/PROJECT.md"
	learnings    = ".production-line/LEARNINGS.md"
	feature      = ".production-line/features/tips"
	requirements = feature + "/REQUIREMENTS.md"
	plan         = feature + "/PLAN.md"
	tasks        = feature + "/TASKS.md"
	review       = feature + "/REVIEW.md"
	verification = feature + "/VERIFICATION.md"
	branch       = "feature/x"
)

// repo is a project in a throwaway repository.
type repo struct {
	*testing.T
	root string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	return repo{t, testrepo.New(t, "go")}
}

func (r repo) git(args ...string) string {
	r.Helper()
	cmd, err := gitx.Command(r.root, args...)
	if err != nil {
		r.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) read(path string) string {
	r.Helper()
	text, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil {
		r.Fatal(err)
	}
	return string(text)
}

func (r repo) write(path, text string) {
	r.Helper()
	path = filepath.Join(r.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.Fatal(err)
	}
}

func (r repo) remove(path string) {
	r.Helper()
	if err := os.Remove(filepath.Join(r.root, path)); err != nil {
		r.Fatal(err)
	}
}

// edit replaces a text that is in the file once.
func (r repo) edit(path, old, text string) {
	r.Helper()
	before := r.read(path)
	if count := strings.Count(before, old); count != 1 {
		r.Fatalf("%s has %q %d times", path, old, count)
	}
	r.write(path, strings.Replace(before, old, text, 1))
}

// save commits every file and returns the SHA. The trailer is one like "T01 test", or empty.
func (r repo) save(trailer string) string {
	r.Helper()
	message := "a commit"
	if trailer != "" {
		message += "\n\nProduction-Line: tips/" + trailer
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

// at is "<file>:<line>: " for the first line that starts with this text.
func (r repo) at(path, start string) string {
	r.Helper()
	for i, line := range strings.Split(r.read(path), "\n") {
		if strings.HasPrefix(line, start) {
			return path + ":" + strconv.Itoa(i+1) + ": "
		}
	}
	r.Fatalf("%s has no line that starts with %q", path, start)
	return ""
}

func (r repo) next() workflow.NextAction {
	r.Helper()
	service := workflow.Service{Root: r.root}
	action, err := service.Next(context.Background(), feature)
	if err != nil {
		r.Fatal(err)
	}
	return action
}

// Steps through a feature. Each one goes on from the one before it, and commits.

func (r repo) finish(task string) {
	r.Helper()
	r.edit(tasks, "- [ ] "+task+" ", "- [x] "+task+" ")
	r.save("")
}

func (r repo) reopen(task string) {
	r.Helper()
	r.edit(tasks, "- [x] "+task+" ", "- [ ] "+task+" ")
	r.save("")
}

// verify writes a VERIFICATION.md for HEAD.
func (r repo) verify(status, recommendation string) {
	r.Helper()
	r.write(verification, "# Verification — tips\n\n- Verified commit: "+r.git("rev-parse", "HEAD")+
		"\n\n## R-001 — One\n\nStatus: "+status+"\n\n## Recommendation\n\n"+recommendation+"\n")
	r.save("")
}

// learn writes a LEARNINGS.md that cites the finding.
func (r repo) learn(status, enforcement string) {
	r.Helper()
	r.write(learnings, "# Engineering Learnings\n\n## L-001 — One\n\n- Status: "+status+
		"\n- Enforcement commit: "+enforcement+"\n\n### Evidence\n\n- tips/R-001\n")
	r.save("")
}

func (r repo) tasksDone()      { r.finish("T01") }
func (r repo) fixesDone()      { r.tasksDone(); r.finish("FIX-001") }
func (r repo) verified()       { r.fixesDone(); r.verify("RESOLVED", "APPROVE — it holds") }
func (r repo) everythingDone() { r.verified(); r.learn("ENFORCED", "0123abc") }

// withoutFixes takes the fix task out of TASKS.md.
func (r repo) withoutFixes() {
	r.Helper()
	text, _, _ := strings.Cut(r.read(tasks), "## Review fixes")
	r.write(tasks, text)
}

func (r repo) decide(decision string) {
	r.Helper()
	r.edit(review, "- Decision: APPROVED", "- Decision: "+decision)
}

// require writes a REQUIREMENTS.md, and removes these files.
func (r repo) require(status, criteria string, without ...string) {
	r.Helper()
	r.write(requirements, "# Requirements — tips\n\n"+status+"\n\n## Request\n\n> Split a tip.\n>\n> - Status: APPROVED\n\n"+
		"## Acceptance Criteria\n\n"+criteria)
	for _, file := range without {
		r.remove(file)
	}
}

const criterion = "- AC-01: The tip is split.\n"

// The rules, in the order in which Next asks them.
func TestNextHasARuleForEachStage(t *testing.T) {
	type want struct{ stage, task, reason string }
	for _, test := range []struct {
		name    string
		prepare func(r repo) want
	}{
		{"no PROJECT.md", func(r repo) want {
			r.remove(projectFile)
			return want{workflow.Discovery, "",
				"no PROJECT.md in .production-line/ or docs/: run project-discovery first"}
		}},
		{"PROJECT.md is not approved", func(r repo) want {
			r.edit(projectFile, "- Status: APPROVED", "- Status: PROPOSED")
			return want{workflow.Decide, "", r.at(projectFile, "- Status") +
				"the Status is PROPOSED, not APPROVED"}
		}},
		{"PROJECT.md has no status", func(r repo) want {
			r.edit(projectFile, "- Status: APPROVED\n", "")
			return want{workflow.Decide, "", projectFile + ":1: the Status is missing, not APPROVED"}
		}},
		{"a feature without files", func(r repo) want {
			for _, file := range []string{plan, tasks, review} {
				r.remove(file)
			}
			return want{workflow.Requirements, "", plan + ": there is no plan"}
		}},
		{"a request that stage 0 has not worked out", func(r repo) want {
			r.require("- Status: PROPOSED", "", plan, tasks, review)
			return want{workflow.Requirements, "", requirements + ":3: the Status is PROPOSED, and there are no acceptance criteria"}
		}},
		{"a request without a status", func(r repo) want {
			r.require("", "", plan, tasks, review)
			return want{workflow.Requirements, "", requirements + ":1: the Status is missing, and there are no acceptance criteria"}
		}},
		{"requirements that wait for a person", func(r repo) want {
			r.require("- Status: PROPOSED", criterion, plan, tasks, review)
			return want{workflow.Decide, "", requirements + ":3: the Status is PROPOSED, not APPROVED"}
		}},
		{"requirements without a status", func(r repo) want {
			r.require("", criterion, plan, tasks, review)
			return want{workflow.Decide, "", requirements + ":1: the Status is missing, not APPROVED"}
		}},
		{"rejected requirements", func(r repo) want {
			r.require("- Status: REJECTED", criterion, plan, tasks, review)
			return want{workflow.Requirements, "", requirements + ":3: the Status is REJECTED"}
		}},
		{"approved requirements", func(r repo) want {
			r.require("- Status: APPROVED", criterion, plan, tasks, review)
			return want{workflow.Plan, "", plan + ": there is no plan"}
		}},
		// A person can write them without stage 0.
		{"approved requirements without a criterion", func(r repo) want {
			r.require("- Status: APPROVED", "", plan, tasks, review)
			return want{workflow.Plan, "", plan + ": there is no plan"}
		}},
		{"new requirements beside an approved plan", func(r repo) want {
			r.require("- Status: PROPOSED", criterion)
			return want{workflow.Decide, "", requirements + ":3: the Status is PROPOSED, not APPROVED"}
		}},
		{"rejected requirements beside an approved plan", func(r repo) want {
			r.require("- Status: REJECTED", criterion)
			return want{workflow.Requirements, "", requirements + ":3: the Status is REJECTED"}
		}},
		{"a rejected plan", func(r repo) want {
			r.edit(plan, "- Status: APPROVED", "- Status: REJECTED")
			return want{workflow.Plan, "", r.at(plan, "- Status") + "the Status is REJECTED"}
		}},
		{"a plan without tasks", func(r repo) want {
			r.remove(tasks)
			return want{workflow.Plan, "", tasks + ": there are no tasks"}
		}},
		{"tasks without a plan", func(r repo) want {
			r.remove(plan)
			return want{workflow.Plan, "", plan + ": there are tasks, but no plan"}
		}},
		{"the plan is not approved", func(r repo) want {
			r.edit(plan, "- Status: APPROVED", "- Status: PROPOSED")
			return want{workflow.Decide, "", r.at(plan, "- Status") + "the Status is PROPOSED, not APPROVED"}
		}},
		{"an open task", func(r repo) want {
			return want{workflow.Test, "T01", r.at(tasks, "- [ ] T01") + "T01 is open"}
		}},
		{"an open task with its tests", func(r repo) want {
			sha := r.save("T01 test")
			return want{workflow.Build, "T01", r.at(tasks, "- [ ] T01") +
				"T01 is open, and its tests are in " + sha[:7]}
		}},
		{"an open task after an open fix, as the loop takes them", func(r repo) want {
			r.edit(tasks, "- [ ] T01 ", "- [x] T01 ")
			r.write(tasks, r.read(tasks)+"\n- [ ] T02 — Later\n\n  Depends on: none\n")
			return want{workflow.FixExecution, "FIX-001", r.at(tasks, "- [ ] FIX-001") + "FIX-001 is open"}
		}},
		{"no review", func(r repo) want {
			r.withoutFixes()
			r.tasksDone()
			r.remove(review)
			return want{workflow.Review, "", review + ": every task is done, and there is no review"}
		}},
		{"a finding without an answer", func(r repo) want {
			r.tasksDone()
			r.decide("PENDING")
			return want{workflow.Decide, "", r.at(review, "- Decision") + "the Decision of R-001 is PENDING"}
		}},
		{"a finding with another word", func(r repo) want {
			r.tasksDone()
			r.decide("approved")
			return want{workflow.Decide, "", r.at(review, "- Decision") + "the Decision of R-001 is approved"}
		}},
		{"a finding without a decision", func(r repo) want {
			r.tasksDone()
			r.edit(review, "- Decision: APPROVED\n", "")
			return want{workflow.Decide, "", r.at(review, "### R-001") + "the Decision of R-001 is missing"}
		}},
		{"an approved finding without a fix task", func(r repo) want {
			r.withoutFixes()
			r.tasksDone()
			return want{workflow.FixPlanning, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and has no fix task"}
		}},
		{"a fix task that is not committed", func(r repo) want {
			text := r.read(tasks)
			r.withoutFixes()
			r.save("")
			r.write(tasks, strings.Replace(text, "- [ ] T01", "- [x] T01", 1))
			return want{workflow.Decide, "FIX-001", r.at(tasks, "- [ ] FIX-001") +
				"FIX-001 is not committed. Committing it approves it"}
		}},
		{"an open fix task", func(r repo) want {
			r.tasksDone()
			return want{workflow.FixExecution, "FIX-001", r.at(tasks, "- [ ] FIX-001") + "FIX-001 is open"}
		}},
		{"an open fix task with its test", func(r repo) want {
			r.tasksDone()
			r.save("FIX-001 test")
			return want{workflow.FixExecution, "FIX-001", r.at(tasks, "- [ ] FIX-001") + "FIX-001 is open"}
		}},
		{"no verification", func(r repo) want {
			r.fixesDone()
			return want{workflow.Verification, "", verification + ": the fixes are done, and nobody verified them"}
		}},
		{"a finding that was not verified", func(r repo) want {
			r.fixesDone()
			r.verify("RESOLVED", "APPROVE")
			r.edit(verification, "R-001", "R-002")
			return want{workflow.Verification, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and has no section in VERIFICATION.md"}
		}},
		{"a verification of an unknown commit", func(r repo) want {
			r.verified()
			r.edit(verification, "- Verified commit: ", "- Verified commit: 0123456789")
			return want{workflow.Verification, "", r.at(verification, "- Verified commit") +
				"the verified commit is not in this repository"}
		}},
		{"a verification without its commit", func(r repo) want {
			r.verified()
			r.edit(verification, "- Verified commit: ", "- Verified: ")
			return want{workflow.Verification, "", verification + ":1: the verified commit is not in this repository"}
		}},
		{"a fix after the verification", func(r repo) want {
			r.tasksDone()
			r.verify("RESOLVED", "APPROVE")
			r.finish("FIX-001")
			return want{workflow.Verification, "", r.at(tasks, "- [x] FIX-001") +
				"FIX-001 was finished after the verified commit"}
		}},
		{"a new fix after changes were requested", func(r repo) want {
			r.fixesDone()
			r.verify("UNRESOLVED", "REQUEST_CHANGES")
			r.write(tasks, r.read(tasks)+"\n- [x] FIX-002 — Again\n\n  Finding: R-001\n")
			r.save("")
			return want{workflow.Verification, "", r.at(tasks, "- [x] FIX-002") +
				"FIX-002 was finished after the verified commit"}
		}},
		// README: to repeat a task, revert all its commits, so that its box is open again.
		{"a fix that was done again after the verification", func(r repo) want {
			r.verified()
			r.reopen("FIX-001")
			r.finish("FIX-001")
			return want{workflow.Verification, "", r.at(tasks, "- [x] FIX-001") +
				"FIX-001 was finished after the verified commit"}
		}},
		{"a fix that was done again after requested changes", func(r repo) want {
			r.fixesDone()
			r.verify("UNRESOLVED", "REQUEST_CHANGES")
			r.reopen("FIX-001")
			r.finish("FIX-001")
			r.save("")
			return want{workflow.Verification, "", r.at(tasks, "- [x] FIX-001") +
				"FIX-001 was finished after the verified commit"}
		}},
		{"a fix that was done again and is not committed", func(r repo) want {
			r.verified()
			r.reopen("FIX-001")
			r.edit(tasks, "- [ ] FIX-001", "- [x] FIX-001")
			return want{workflow.Verification, "", r.at(tasks, "- [x] FIX-001") +
				"FIX-001 was finished after the verified commit"}
		}},
		{"a verification of whatever HEAD is", func(r repo) want {
			r.verified()
			r.edit(verification, r.git("rev-parse", "HEAD^"), "HEAD")
			return want{workflow.Verification, "", r.at(verification, "- Verified commit") +
				"the verified commit is not in this repository"}
		}},
		{"an approval with a finding that could not be verified", func(r repo) want {
			r.fixesDone()
			r.verify("BLOCKED", "APPROVE")
			return want{workflow.Verification, "", r.at(verification, "Status: BLOCKED") +
				"R-001 is BLOCKED. Provide what is missing first"}
		}},
		{"an approval with a finding that is not resolved", func(r repo) want {
			r.fixesDone()
			r.verify("PARTIALLY_RESOLVED", "APPROVE")
			return want{workflow.FixPlanning, "", r.at(verification, "Status: PARTIALLY_RESOLVED") +
				"R-001 is PARTIALLY_RESOLVED"}
		}},
		{"requested changes", func(r repo) want {
			r.fixesDone()
			r.verify("PARTIALLY_RESOLVED", "REQUEST_CHANGES — R-001 is partial")
			return want{workflow.FixPlanning, "", r.at(verification, "REQUEST_CHANGES") +
				"the recommendation is REQUEST_CHANGES"}
		}},
		{"a new defect, although every finding is resolved", func(r repo) want {
			r.fixesDone()
			r.verify("RESOLVED", "REQUEST_CHANGES")
			return want{workflow.FixPlanning, "", r.at(verification, "REQUEST_CHANGES") +
				"the recommendation is REQUEST_CHANGES"}
		}},
		{"a finding that could not be verified", func(r repo) want {
			r.fixesDone()
			r.verify("BLOCKED", "REQUEST_CHANGES")
			return want{workflow.Verification, "", r.at(verification, "Status: BLOCKED") +
				"R-001 is BLOCKED. Provide what is missing first"}
		}},
		{"a finding that could not be verified beside one that needs a fix", func(r repo) want {
			r.fixesDone()
			r.verify("BLOCKED", "REQUEST_CHANGES")
			r.edit(verification, "## Recommendation", "## R-002 — Two\n\nStatus: UNRESOLVED\n\n## Recommendation")
			return want{workflow.FixPlanning, "", r.at(verification, "REQUEST_CHANGES") +
				"the recommendation is REQUEST_CHANGES"}
		}},
		{"no recommendation", func(r repo) want {
			r.fixesDone()
			r.verify("RESOLVED", "")
			return want{workflow.Verification, "", r.at(verification, "## Recommendation") +
				"the recommendation is neither APPROVE nor REQUEST_CHANGES"}
		}},
		{"a finding that is in no learning", func(r repo) want {
			r.verified()
			return want{workflow.Learn, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and not in " + learnings}
		}},
		{"a finding of another feature with the same ID", func(r repo) want {
			r.verified()
			r.learn("ENFORCED", "0123abc")
			r.edit(learnings, "- tips/R-001", "- other/R-001")
			return want{workflow.Learn, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and not in " + learnings}
		}},
		{"a finding that leads to a learning needs no fix", func(r repo) want {
			r.withoutFixes()
			r.tasksDone()
			r.decide("APPROVED\n- Leads to: learning")
			return want{workflow.Learn, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and not in " + learnings}
		}},
		{"a learning without an answer", func(r repo) want {
			r.verified()
			r.learn("PROPOSED", "none")
			return want{workflow.Decide, "", r.at(learnings, "- Status") + "the Status of L-001 is PROPOSED"}
		}},
		{"a learning that is approved", func(r repo) want {
			r.verified()
			r.learn("APPROVED", "none")
			return want{workflow.ApplyLearning, "", r.at(learnings, "- Status") +
				"L-001 is APPROVED and not applied"}
		}},
		{"a learning before its commit is known", func(r repo) want {
			r.verified()
			r.learn("APPROVED", "<SHA, or none>")
			return want{workflow.ApplyLearning, "", r.at(learnings, "- Status") +
				"L-001 is APPROVED and not applied"}
		}},
		// An instruction that nothing checks keeps its status after stage 9.
		{"a learning that became an instruction", func(r repo) want {
			r.verified()
			r.learn("APPROVED", "0123abc")
			return want{workflow.Nothing, "", review + ": every finding is settled, and nothing is left"}
		}},
		{"nothing left", func(r repo) want {
			r.everythingDone()
			return want{workflow.Nothing, "", review + ": every finding is settled, and nothing is left"}
		}},
		{"nothing left after a deferred learning", func(r repo) want {
			r.verified()
			r.learn("DEFERRED", "none")
			return want{workflow.Nothing, "", review + ": every finding is settled, and nothing is left"}
		}},
		{"nothing left after a rejected finding", func(r repo) want {
			r.withoutFixes()
			r.tasksDone()
			r.decide("REJECTED")
			return want{workflow.Nothing, "", review + ": every finding is settled, and nothing is left"}
		}},
		{"nothing left after an invalid finding", func(r repo) want {
			r.fixesDone()
			r.verify("INVALID", "APPROVE")
			return want{workflow.Nothing, "", review + ": every finding is settled, and nothing is left"}
		}},
		// Only a component that was reviewed by itself has no plan.
		{"the review of a component", func(r repo) want {
			r.remove(plan)
			r.remove(tasks)
			r.decide("PENDING")
			return want{workflow.Decide, "", r.at(review, "- Decision") + "the Decision of R-001 is PENDING"}
		}},
		{"requirements for what the review of a component found", func(r repo) want {
			r.require("- Status: APPROVED", criterion, plan, tasks)
			return want{workflow.Plan, "", plan + ": there is no plan"}
		}},
		{"the review of a component with its decisions", func(r repo) want {
			r.remove(plan)
			r.remove(tasks)
			return want{workflow.Learn, "", r.at(review, "- Decision") +
				"R-001 is APPROVED and not in " + learnings}
		}},
	} {
		r := newRepo(t)
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			want := test.prepare(r)
			got := r.next()
			if got.Stage != want.stage || got.Task != want.task {
				t.Errorf("next is %q for %q, want %q for %q", got.Stage, got.Task, want.stage, want.task)
			}
			if got.Reason != want.reason {
				t.Errorf("because\n%s, want\n%s", got.Reason, want.reason)
			}
		})
	}
}

// A merge brings the ticked boxes to a branch that did not have them, but it is no new fix.
func TestNextKeepsTheVerificationOfAMergedBranch(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-qc", "side")
	r.verified()
	r.git("switch", "-q", branch)
	r.save("") // so that the merge has news from both sides
	r.git("merge", "-q", "--no-ff", "-m", "merge", "side")
	if got := r.next(); got.Stage != workflow.Learn {
		t.Errorf("after the merge next is %q because %s, want %q", got.Stage, got.Reason, workflow.Learn)
	}

	r.git("switch", "-qc", "again")
	r.reopen("FIX-001")
	r.finish("FIX-001")
	r.git("switch", "-q", branch)
	r.git("merge", "-q", "--no-ff", "-m", "merge", "again")
	if got := r.next(); got.Stage != workflow.Verification {
		t.Errorf("after a new fix next is %q because %s, want %q", got.Stage, got.Reason, workflow.Verification)
	}
}

// One decision is about all new fix tasks, because they are in one file. The first of them names it.
func TestNextNamesTheFileWithTheFixTasks(t *testing.T) {
	r := newRepo(t)
	text := r.read(tasks)
	r.withoutFixes()
	r.tasksDone()
	r.save("")
	r.write(tasks, r.read(tasks)+text[strings.Index(text, "\n## Review fixes"):])
	if got := r.next(); got.Stage != workflow.Decide || got.File != tasks || got.Of != "FIX-001" {
		t.Errorf("next is %q in %q of %q, want %q in %q of FIX-001", got.Stage, got.File, got.Of, workflow.Decide, tasks)
	}
}

// An open task has its tests only if its last attempt still counts, as in the loop.
func TestNextGoesOnWithTheLastAttempt(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(r repo)
		want    string
	}{
		"the tests were reverted": {func(r repo) {
			r.write("a_test.go", "package bill\n")
			r.save("T01 test")
			r.git("revert", "--no-edit", "HEAD")
		}, workflow.Test},
		"the revert was reverted": {func(r repo) {
			r.write("a_test.go", "package bill\n")
			r.save("T01 test")
			r.git("revert", "--no-edit", "HEAD")
			r.git("revert", "--no-edit", "HEAD")
		}, workflow.Build},
		"a part of the code is there": {func(r repo) {
			r.save("T01 test")
			r.save("T01 build")
			r.save("")
		}, workflow.Build},
		"only code": {func(r repo) { r.save("T01 build") }, workflow.Test},
		"the box was opened again": {func(r repo) {
			r.save("T01 test")
			r.edit(tasks, "- [ ] T01", "- [x] T01")
			r.save("T01 build")
			r.edit(tasks, "- [x] T01", "- [ ] T01")
			r.save("")
		}, workflow.Test},
		"new tests before the box was opened again": {func(r repo) {
			r.edit(tasks, "- [ ] T01", "- [x] T01")
			r.save("T01 build")
			r.save("T01 test")
			r.edit(tasks, "- [x] T01", "- [ ] T01")
			r.save("")
		}, workflow.Build},
		"a commit of a session reverts nothing": {func(r repo) {
			sha := r.save("T01 test")
			r.git("commit", "-q", "--allow-empty", "-m",
				"This reverts commit "+sha+".\n\nProduction-Line: tips/T01 build")
		}, workflow.Build},
		"another task": {func(r repo) { r.save("T011 test") }, workflow.Test},
		"another feature": {func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "x\n\nProduction-Line: other/T01 test")
		}, workflow.Test},
		"the base branch has them": {func(r repo) {
			r.save("T01 test")
			r.git("branch", "-f", "main", "HEAD")
		}, workflow.Test},
		// The loop does not look there.
		"a merged branch has them": {func(r repo) {
			r.git("switch", "-qc", "task")
			r.save("T01 test")
			r.git("switch", "-q", branch)
			r.git("merge", "-q", "--no-ff", "-m", "merge", "task")
		}, workflow.Test},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			test.prepare(r)
			if got := r.next(); got.Stage != test.want || got.Task != "T01" {
				t.Errorf("next is %q for %q, want %q for T01", got.Stage, got.Task, test.want)
			}
			attempt := r.loop(`tasks=$feature/TASKS.md bases=(refs/heads/main)
				find_interrupted_work T01; echo "${#commits[@]}"`)
			if (attempt != "0") != (test.want == workflow.Build) {
				t.Errorf("the loop finds %s commits", attempt)
			}
		})
	}
}

func TestNextCannotAnswer(t *testing.T) {
	for name, test := range map[string]struct {
		prepare       func(r repo)
		feature, want string
	}{
		"no such feature": {func(r repo) {}, "docs/none", "there is no directory docs/none"},
		"no base branch": {func(r repo) { r.git("branch", "-qD", "main") }, feature,
			"there is no base branch main, here or in origin"},
		"a missing setting": {func(r repo) { r.edit(projectFile, "- Base branch: main\n", "") }, feature,
			projectFile + ": the setting Base branch is missing"},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			test.prepare(r)
			service := workflow.Service{Root: r.root}
			_, err := service.Next(context.Background(), test.feature)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, want %s", err, test.want)
			}
		})
	}
}

func TestNextStopsWithItsContext(t *testing.T) {
	r := newRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := workflow.Service{Root: r.root}
	if _, err := service.Next(ctx, feature); !errors.Is(err, context.Canceled) {
		t.Errorf("the error is %v, want the one of the context", err)
	}
}

func TestNextWritesNothing(t *testing.T) {
	r := newRepo(t)
	r.write("new.txt", "")
	r.edit("bill.go", "package bill", "package bill ")
	before := r.git("status", "--porcelain") + r.git("for-each-ref") + r.git("stash", "list")
	files := r.names()

	r.next()

	if after := r.git("status", "--porcelain") + r.git("for-each-ref") + r.git("stash", "list"); after != before {
		t.Errorf("Git says\n%s, and before\n%s", after, before)
	}
	if after := r.names(); !slices.Equal(after, files) {
		t.Errorf("the files are %q, and before %q", after, files)
	}
}

// names has the path of every file, also those of Git.
func (r repo) names() []string {
	r.Helper()
	var found []string
	err := filepath.WalkDir(r.root, func(path string, _ os.DirEntry, err error) error {
		found = append(found, path)
		return err
	})
	if err != nil {
		r.Fatal(err)
	}
	return found
}
