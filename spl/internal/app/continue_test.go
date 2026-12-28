package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// inTheLoop are routes for the stages of the loop.
const inTheLoop = "- Stage 2-test: first, large, high; second, -, -\n- Stage 3-build: second, -, low\n- Stage 6-fix-execution: second, -, -\n"

// goingOn is the Go fixture with a person at a terminal, whose tasks are open.
func goingOn(t *testing.T, steps ...testagent.Step) alone {
	t.Helper()
	root, agent := simulated(t, everyStage+inTheLoop, testagent.Script{Steps: steps, Limit: 60})
	atTerminal(t)
	return alone{repo{t, root}, agent}
}

// built ticks the last task and takes the review away, so stage 4 is next.
func (a alone) built() alone {
	a.Helper()
	tasks, _, _ := strings.Cut(text(a.T, filepath.Join(a.root, goTasks)), "## Review fixes")
	a.write(goTasks, strings.Replace(tasks, "- [ ] T01", "- [x] T01", 1))
	a.git("rm", "-q", goReview)
	a.git("add", "-A")
	a.git("commit", "-qm", "T01 is done")
	return a
}

func (a alone) plans() *app.NextStep {
	a.Helper()
	step, err := app.PlanNext(a.Context(), a.root, goTips)
	if err != nil {
		a.Fatal(err)
	}
	return step
}

// sessionsOf has a line for each session of a step: its name, its route, and its fallbacks.
func sessionsOf(step *app.NextStep) (lines []string) {
	for _, one := range step.Sessions {
		var routes []string
		for _, route := range one.Candidates {
			routes = append(routes, app.RouteText(route))
		}
		lines = append(lines, one.Session+": "+strings.Join(routes, "; "))
	}
	return lines
}

// nextIs checks the next action, and that Continue would start these sessions for it.
func (a alone) nextIs(stage string, sessions ...string) *app.NextStep {
	a.Helper()
	step := a.plans()
	if got := strings.TrimSpace(step.Status.Next.Stage + " " + step.Status.Next.Task); got != stage {
		a.Fatalf("the next action is %q, want %q", got, stage)
	}
	same(a.T, sessionsOf(step), sessions)
	return step
}

// continues lets Continue go on, and waits for the end of that.
func (a alone) continues(step *app.NextStep) *app.Ending {
	a.Helper()
	one, err := step.Start(a.Context(), "")
	if err != nil {
		a.Fatal(err)
	}
	a.Cleanup(func() { one.Stop() })
	follower := app.Follow(a.root, goTips, one)
	for {
		if _, ending := follower.Next(a.Context()); ending != nil {
			return ending
		}
	}
}

const (
	firstOfT01 = "2-test T01"
	isApproved = "- Status: APPROVED"
	isProposed = "- Status: PROPOSED"

	theStep    = "the step is %+v"
	theEnding  = "the ending is %+v"
	theError   = "the error is %v"
	theWarning = "the warning"

	testRoute  = "T01 2-test: first (stage 2-test), large (stage 2-test), high (stage 2-test); second (stage 2-test), the tool decides, the tool decides"
	buildRoute = "T01 3-build: second (stage 3-build), the tool decides, low (stage 3-build)"
	fixRoute   = "FIX-001 6-fix-execution: second (stage 6-fix-execution), the tool decides, the tool decides"
	viewRoute  = "4-review: first (stage 4-review), large (stage 4-review), high (stage 4-review)"
)

// One start of the loop does one task, so the preview has all sessions of that task that are still to come.
func TestTheSessionsOfTheNextStep(t *testing.T) {
	a := goingOn(t)
	step := a.nextIs(firstOfT01, testRoute, buildRoute)
	if !step.Status.Next.IsSession() || step.Sessions[0].Command != "first --model large --effort high" {
		t.Errorf(theStep, step)
	}
	a.write("bill_test.go", text(t, filepath.Join(a.root, "bill_test.go"))+"\n// A test.\n")
	a.git("commit", "-qam", "test: T01\n\nProduction-Line: tips/T01 test")
	a.nextIs("3-build T01", buildRoute)
	a.replacesIn(goTasks, "- [ ] T01", "- [x] T01")
	a.git("commit", "-qam", "T01 is done")
	a.nextIs("6-fix-execution FIX-001", fixRoute)
	a.built()
	a.nextIs(workflow.Review, viewRoute)
	if turns := a.turns(); len(turns) > 0 {
		t.Errorf("the preview had %d sessions", len(turns))
	}
}

// replacesIn replaces a text in any file.
func (a alone) replacesIn(file, old, changed string) {
	a.Helper()
	a.write(file, strings.Replace(text(a.T, filepath.Join(a.root, file)), old, changed, 1))
}

// What is no session of its own has no preview: a person decides, talks with the agent, or has nothing left to do.
func TestNextStepsWithoutASession(t *testing.T) {
	a := goingOn(t)
	a.replacesIn(goPlan, isApproved, isProposed)
	a.git("commit", "-qam", "another plan")
	if step := a.nextIs("decide"); step.Status.Next.IsSession() || step.Status.Next.File != goPlan {
		t.Errorf(theStep, step.Status.Next)
	}
	a.git("rm", "-q", goPlan, goTasks, goReview)
	a.git("commit", "-qm", "a new feature")
	a.write(goAsked, "# Requirements\n\n- Status: PROPOSED\n\n## Request\n\n> Split it.\n")
	if step := a.nextIs("0-requirements"); step.Status.Next.IsSession() {
		t.Errorf(theStep, step.Status.Next)
	}
	step, err := app.PlanNext(t.Context(), a.root, "")
	if err != nil || step.Status.Next != nil || len(step.Sessions) > 0 {
		t.Errorf("without a feature the step is %+v, %v", step, err)
	}
	if _, err := app.PlanNext(t.Context(), a.root, "docs/nowhere"); err == nil {
		t.Error("a feature that is not there has a next step")
	}
}

// Without a PROJECT.md the next session writes one, for the whole project.
func TestTheNextStepOfANewProject(t *testing.T) {
	a := goingOn(t)
	config := filepath.Join(os.Getenv("HOME"), ".config", "spl", "config.toml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(config), 0o755), os.WriteFile(config, []byte("[route]\ndefault = \"second, small, low\"\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	a.git("rm", "-q", projectFile)
	a.git("commit", "-qm", "a new project")
	step, err := app.PlanNext(t.Context(), a.root, "")
	if err != nil {
		t.Fatal(err)
	}
	same(t, sessionsOf(step), []string{"project-discovery: second (user default), small (user default), low (user default)"})
	if ending := a.continues(step); ending.Outcome != "DONE" {
		t.Errorf(theEnding, ending)
	}
	same(t, a.changes(), "?? "+projectFile)
}

// What such a session writes waits for a decision, which is a commit.
func TestContinueNamesWhatWouldStopTheDecision(t *testing.T) {
	a := goingOn(t).built()
	a.write("other.txt", "")
	a.git("add", "other.txt")
	has(t, theWarning, strings.Join(a.nextIs(workflow.Review, viewRoute).Warnings, "\n"), "other files are staged: other.txt")
	a.git("rm", "-q", projectFile)
	a.git("commit", "-qm", "a new project")
	a.git("switch", "-q", "--detach")
	if _, err := app.PlanNext(t.Context(), a.root, ""); err == nil || !strings.Contains(err.Error(), "HEAD is on no branch") {
		t.Errorf(theError, err)
	}
}

func TestTheNextStepIsBlocked(t *testing.T) {
	a := goingOn(t)
	a.write("bill.go", "package bill\n")
	step := a.nextIs(firstOfT01)
	if len(step.Status.Next.Blockers) != 1 {
		t.Errorf("the blockers are %+v", step.Status.Next.Blockers)
	}
	if _, err := step.Start(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "uncommitted changes: bill.go") {
		t.Errorf(theError, err)
	}
	same(t, len(a.turns()), 0)
}

// A mistake in the rules is an error before anybody says yes.
func TestTheNextStepWithoutARoute(t *testing.T) {
	a := goingOn(t)
	a.replacesIn(".production-line/RUN.md", "3-build: second, -, low", "3-build: third, -, low")
	a.git("commit", "-qam", "another tool")
	if _, err := app.PlanNext(t.Context(), a.root, goTips); err == nil || !strings.Contains(err.Error(), "there is no adapter third") {
		t.Errorf(theError, err)
	}
}

// The yes of a person is for what was on the screen, and for nothing else.
func TestAStepThatIsNotAsItWasShown(t *testing.T) {
	for name, change := range map[string]func(a alone){
		"another route":  func(a alone) { a.replacesIn(".production-line/RUN.md", "first, large, high", "first, small, high") },
		"another commit": func(a alone) { a.write("new.txt", "") },
		"another action": func(a alone) { a.write(goReview, "# Review\n") },
		"another branch": func(a alone) { a.git("switch", "-qc", "elsewhere/tips") },
	} {
		t.Run(name, func(t *testing.T) {
			a := goingOn(t).built()
			step := a.nextIs(workflow.Review, viewRoute)
			change(a)
			if name != "another action" {
				a.git("add", "-A")
				a.git("commit", "-q", "--allow-empty", "-m", "later")
			}
			if _, err := step.Start(t.Context(), ""); !errors.Is(err, app.ErrMoved) {
				t.Errorf("the error is %v, want %v", err, app.ErrMoved)
			}
			same(t, len(a.turns()), 0)
		})
	}
}

// An agent has a terminal if it makes one, but its session is known.
func TestOnlyAPersonContinues(t *testing.T) {
	a := goingOn(t)
	step := a.nextIs(firstOfT01, testRoute, buildRoute)
	t.Setenv("PL_STAGE", workflow.Build)
	if _, err := step.Start(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "PL_STAGE is set") {
		t.Errorf(theError, err)
	}
	same(t, len(a.turns()), 0)
}

// unseenBy says if Continue names a commit of an agent and starts nothing.
func (a alone) unseenBy() {
	a.Helper()
	a.blocked(true)
	step := a.plans()
	if len(step.Sessions) > 0 {
		a.Errorf("Continue would start %q", sessionsOf(step))
	}
	if _, err := a.starts(workflow.Discovery); err == nil || !strings.Contains(err.Error(), seen) {
		a.Errorf("project-discovery: the error is %v, want one with %q", err, seen)
	}
	if err := a.loops(goTips); err == nil || !strings.Contains(err.Error(), seen) {
		a.Errorf("the loop: the error is %v, want one with %q", err, seen)
	}
}

// commitsIn lets the agent commit twice in this stage, which spl does not accept. It has the commits before and after that.
func commitsIn(t *testing.T, stage string) (a alone, start, end string) {
	t.Helper()
	a = goingOn(t, testagent.Step{Commits: true, Writes: map[string]string{goPlan: "# Plan\n\n- Status: APPROVED\n", "new.go": "package bill\n"}},
		testagent.Step{Stage: workflow.Discovery, Hangs: true})
	if stage == workflow.Review {
		a.built()
	}
	if stage == workflow.ApplyLearning {
		a.write(goLearnings, text(t, "../testagent/testdata/go/8-learn/LEARNINGS.md"))
		a.decide(goLearnings, isProposed, isApproved)
	}
	goes := a.afterItsCommit("git commit -q --allow-empty -m 'a second commit'")
	defer goes()
	start = a.says("rev-parse", "HEAD")
	if end := a.runs(stage); end.Failed == nil {
		t.Fatalf("%s: the end is %+v", stage, end)
	}
	return a, start, a.says("rev-parse", "HEAD")
}

// does runs some Git commands with ; between them.
func (a alone) does(commands string) {
	a.Helper()
	for command := range strings.SplitSeq(commands, ";") {
		if command != "" {
			a.git(strings.Fields(command)...)
		}
	}
}

// After a stage that failed, none of its commits is the last one without a word about it, wherever a person goes from there
// and also after a new start of spl. The database has them, and nothing else does.
func TestNothingGoesOnFromACommitOfAStage(t *testing.T) {
	for name, stage := range map[string]string{"stage 4": workflow.Review, "stage 7": workflow.Verification, "stage 9": workflow.ApplyLearning} {
		a, start, end := commitsIn(t, stage)
		branch := a.says("symbolic-ref", "--short", "HEAD")
		for way, test := range map[string]struct {
			does   string
			unseen bool
		}{
			"nothing":                 {"", true},
			"one taken back":          {"reset -q --hard HEAD~", true},
			"all taken back":          {"reset -q --hard " + start, false},
			"another branch and back": {"switch -q --detach " + start + ";switch -q " + branch, true},
			"copied":                  {"switch -q --detach " + start + ";commit -q --allow-empty -m mine;cherry-pick " + end + "~", true},
			"a commit on top":         {"commit -q --allow-empty -m seen", false},
		} {
			t.Run(name+", "+way, func(t *testing.T) {
				inside := alone{repo{t, a.root}, a.agent}
				inside.git("switch", "-q", branch)
				inside.git("reset", "-q", "--hard", end)
				inside.does(test.does)
				if test.unseen {
					inside.unseenBy()
				} else {
					inside.blocked(false)
				}
			})
		}
	}
}

// The commits of a stage 9 that is accepted are its result.
func TestContinueAfterStage9(t *testing.T) {
	a := goingOn(t).built()
	review := text(t, "../testagent/testdata/go/4-review/REVIEW.md")
	a.write(goReview, strings.Replace(review, "- Decision: PENDING", "- Decision: APPROVED\n- Leads to: learning", 1))
	a.write(goLearnings, strings.ReplaceAll(text(t, "../testagent/testdata/go/8-learn/LEARNINGS.md"), "@FEATURE@", "tips"))
	a.decide(goLearnings, isProposed, isApproved)
	step := a.nextIs("9-apply-learnings", "9-apply-learnings: second (stage 9-apply-learnings), the tool decides, the tool decides")
	if ending := a.continues(step); ending.Outcome != "DONE" {
		t.Fatalf(theEnding, ending)
	}
	a.blocked(false)
	same(t, a.plans().Status.Next.Stage, "")
}

// Files that a session left look like those of any other, so Continue says what became of it.
func TestContinueAfterASessionThatIsNotAccepted(t *testing.T) {
	a := goingOn(t, testagent.Step{Stage: workflow.Review, Halfway: true, Cause: "outage"}).built()
	step := a.nextIs(workflow.Review, viewRoute)
	same(t, len(step.Warnings), 0)
	if ending := a.continues(step); ending.Outcome != "FAILED" {
		t.Fatalf(theEnding, ending)
	}
	if err := os.Remove(filepath.Join(a.root, goReview)); err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(a.plans().Warnings, "\n")
	has(t, theWarning, warnings, workflow.Review, "not accepted", "the session failed (exit 1)")
	a.git("commit", "-q", "--allow-empty", "-m", "seen")
	same(t, len(a.plans().Warnings), 0)
}

// If spl was killed, nobody has checked what the session left.
func TestContinueAfterSplWasKilled(t *testing.T) {
	a := goingOn(t).built()
	if ending := a.continues(a.plans()); ending.Outcome != "DONE" {
		t.Fatalf(theEnding, ending)
	}
	if err := os.Remove(filepath.Join(a.root, goReview)); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), a.root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runs, err := db.Runs(t.Context())
	if err != nil || len(runs) != 1 {
		t.Fatalf("the runs are %+v, %v", runs, err)
	}
	attempts, err := db.Attempts(t.Context(), runs[0].ID)
	if err != nil || len(attempts) != 1 {
		t.Fatalf("the attempts are %+v, %v", attempts, err)
	}
	run, attempt := runs[0], attempts[0]
	run.Outcome, run.EndedAt, run.EndSHA, run.ExitCode, run.ResultLine = nil, nil, nil, nil, nil
	attempt.Outcome, attempt.EndedAt, attempt.AfterSHA = nil, nil, nil
	if err := errors.Join(db.UpdateRun(t.Context(), run), db.UpdateAttempt(t.Context(), attempt)); err != nil {
		t.Fatal(err)
	}
	has(t, theWarning, strings.Join(a.plans().Warnings, "\n"), workflow.Review, "nobody checked", "git log")
}

// spl commits no report, and a second one would stop the loop then.
func TestContinueBesideAReportThatIsNotCommitted(t *testing.T) {
	a := goingOn(t)
	report := goTips + "/VERIFICATION.md"
	a.write(report, "# Verification\n")
	has(t, theWarning, strings.Join(a.plans().Warnings, "\n"), report, "commit it yourself")
	a.git("add", "-A")
	a.git("commit", "-qm", "docs: verify")
	same(t, len(a.plans().Warnings), 0)
}

// Without the database nobody knows if an agent made the last commit.
func TestContinueWithoutTheDatabase(t *testing.T) {
	a := goingOn(t).built()
	a.continues(a.plans())
	if err := errors.Join(os.Remove(filepath.Join(a.root, goReview)),
		os.WriteFile(filepath.Join(a.root, ".git", "spl", "spl.db"), []byte("no database at all, only a text"), 0o600)); err != nil {
		t.Fatal(err)
	}
	has(t, theWarning, strings.Join(a.plans().Warnings, "\n"), "spl cannot say if an earlier session made a commit")
}
