package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	goReview    = goTips + "/REVIEW.md"
	goTasks     = goTips + "/TASKS.md"
	goLearnings = ".production-line/LEARNINGS.md"

	everyStage = "- Stage 4-review: first, large, high\n- Stage 5-fix-planning: first, -, -\n- Stage 7-verification: second, -, low\n" +
		"- Stage 8-learn: first, -, -\n- Stage 9-apply-learnings: second, -, -\n"
)

// alone is a project in which every stage has a route, and one has no review yet.
type alone struct {
	repo
	agent testagent.Agent
}

func newAlone(t *testing.T, steps ...testagent.Step) alone {
	t.Helper()
	root, agent := simulated(t, everyStage, testagent.Script{Steps: steps, Limit: 60})
	a := alone{repo{t, root}, agent}
	a.git("rm", "-q", goReview)
	a.git("commit", "-qm", "no review yet")
	a.hasDefault("second")
	return a
}

// hasDefault sets the tool that the person uses where no rule says another one.
func (a alone) hasDefault(tool string) {
	a.Helper()
	config := filepath.Join(os.Getenv("HOME"), ".config", "spl", "config.toml")
	text := "[route]\ndefault = \"" + tool + ", small, low\"\n"
	if err := errors.Join(os.MkdirAll(filepath.Dir(config), 0o755), os.WriteFile(config, []byte(text), 0o644)); err != nil {
		a.Fatal(err)
	}
}

func (a alone) starts(stage string) (*session.Session, error) {
	a.Helper()
	start := app.StageStart{RouteQuestion: app.RouteQuestion{Stage: stage, Feature: goTips}}
	if stage == workflow.Discovery {
		start.Feature = ""
	}
	one, err := app.StartStage(a.Context(), a.root, start)
	if err == nil {
		a.Cleanup(func() { one.Stop() })
	}
	return one, err
}

// runs runs a stage, and returns its end.
func (a alone) runs(stage string) session.End {
	a.Helper()
	one, err := a.starts(stage)
	if err != nil {
		a.Fatal(err)
	}
	return one.Wait()
}

func (a alone) says(args ...string) string {
	a.Helper()
	cmd, err := gitx.Command(a.root, args...)
	if err != nil {
		a.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		a.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

// changes are the files that are not committed.
func (a alone) changes() string {
	a.Helper()
	return a.says("status", "--porcelain", "--untracked-files=all")
}

// decide does what a person does with a file that a stage left.
func (a alone) decide(file, from, to string) {
	a.Helper()
	path := filepath.Join(a.root, file)
	a.write(file, strings.ReplaceAll(text(a.T, path), from, to))
	a.git("add", "-A")
	a.git("commit", "-qm", "docs: decide")
}

func (a alone) turns() []testagent.Turn {
	a.Helper()
	turns, err := a.agent.Turns()
	if err != nil {
		a.Fatal(err)
	}
	return turns
}

func (a alone) attempts() []app.Attempt {
	a.Helper()
	found, err := app.ReadMetrics(a.Context(), a.root, app.MetricsFilter{})
	if err != nil {
		a.Fatal(err)
	}
	return found.Attempts
}

func known(text *string) string {
	if text == nil {
		return "-"
	}
	return *text
}

// recordedAs has what the database says about an attempt.
func recordedAs(one app.Attempt) string {
	outcome := "-"
	if one.Outcome != nil {
		outcome = string(*one.Outcome)
	}
	return strings.Join([]string{one.Stage, known(one.Tool), known(one.Model), known(one.Effort), known(one.RouteRule), outcome}, " ")
}

// The way from the last task to the end, without the loop. Each stage leaves its file, and the last one two commits.
func TestEachStageRunsAlone(t *testing.T) {
	a := newAlone(t)
	runs := func(stage, changes string) {
		t.Helper()
		if end := a.runs(stage); end != (session.End{}) {
			t.Fatalf("%s ends with %+v", stage, end)
		}
		same(t, a.changes(), changes)
	}
	runs(workflow.Review, "?? "+goReview)
	a.decide(goReview, "- Decision: PENDING", "- Decision: APPROVED")
	a.write(goTasks, strings.Split(text(t, filepath.Join(a.root, goTasks)), "## Review fixes")[0])
	a.git("commit", "-qam", "no fixes yet")
	runs(workflow.FixPlanning, " M "+goTasks)
	a.git("commit", "-qam", "docs: approve FIX-001 of tips")
	runs(workflow.Verification, "?? "+goTips+"/VERIFICATION.md")
	a.git("add", "-A")
	a.git("commit", "-qm", "docs: verify")
	runs(workflow.Learn, "?? "+goLearnings)
	a.decide(goLearnings, "- Status: PROPOSED", "- Status: APPROVED")
	before := a.says("rev-parse", "HEAD")
	runs(workflow.ApplyLearning, "")
	after := a.says("rev-parse", "HEAD")
	runs(workflow.Verification, " M "+goTips+"/VERIFICATION.md")
	a.git("checkout", "--", goTips)
	runs(workflow.Discovery, " M "+projectFile)

	want := []string{"4-review first large high stage 4-review", "5-fix-planning first - - stage 5-fix-planning",
		"7-verification second small low stage 7-verification", "8-learn first - - stage 8-learn",
		"9-apply-learnings second small low stage 9-apply-learnings",
		"7-verification second small low stage 7-verification", "project-discovery second small low user default"}
	attempts, turns := a.attempts(), a.turns()
	if len(attempts) != len(want) || len(turns) != len(want) {
		t.Fatalf("there are %d attempts and %d sessions", len(attempts), len(turns))
	}
	for i, one := range attempts {
		same(t, recordedAs(one), want[i]+" accepted")
		number := 1
		if i == 5 { // stage 7 ran before
			number = 2
		}
		if one.Number != number {
			t.Errorf("%s has the number %d, want %d", one.Stage, one.Number, number)
		}
		a.isComplete(one)
		isFresh(t, turns[i], one.Stage)
	}
	same(t, []string{attempts[4].BeforeSHA, known(attempts[4].AfterSHA)}, []string{before, after})
	same(t, []string{attempts[0].Feature, attempts[6].Feature}, []string{goTips, ""})

	decided, committed := a.interventions()
	same(t, decided, []string{"29 R-001 APPROVED", "6 L-001 APPROVED"})
	// Those of stage 9 are not from a person.
	same(t, committed, []string{"manual_commit no fixes yet", "manual_commit docs: approve FIX-001 of tips", "manual_commit docs: verify"})
}

// isComplete checks what the database has about an accepted attempt.
func (a alone) isComplete(one app.Attempt) {
	a.Helper()
	if one.Duration == nil || one.TokensIn == nil || *one.TokensIn != 1000 || one.Reason != nil || one.Task != nil {
		a.Errorf("the attempt is %+v", one)
	}
	record, err := app.ReadAttempt(a.Context(), a.root, one)
	if err != nil {
		a.Fatal(err)
	}
	same(a.T, record.Log.Lines, []string{one.Stage + " is done."})
	var said []string
	for _, event := range record.Events {
		said = append(said, event.Kind+" "+event.Text)
	}
	same(a.T, said, []string{"session == " + one.Stage, "result DONE: " + one.Stage})
}

// interventions are the lines and values of the decisions, and the commits of persons.
func (a alone) interventions() (decided, committed []string) {
	a.Helper()
	found, err := app.ReadMetrics(a.Context(), a.root, app.MetricsFilter{})
	if err != nil {
		a.Fatal(err)
	}
	for _, one := range found.Decisions {
		_, value, _ := strings.Cut(one.Evidence, ".md:")
		decided = append(decided, value)
	}
	for _, one := range found.Inferred {
		_, subject, _ := strings.Cut(one.Evidence, ": ")
		committed = append(committed, string(one.Kind)+" "+subject)
	}
	return decided, committed
}

// isFresh checks that a session got the rules, the prompt of its stage and its commands, and is no turn of another one.
func isFresh(t *testing.T, turn testagent.Turn, stage string) {
	t.Helper()
	heading := "\n# Stage " + stage[:1] + " — "
	if stage == workflow.Discovery {
		heading = "\n# Project discovery\n"
	}
	if turn.Stage != stage || turn.Interactive != "" || !strings.HasPrefix(turn.Message, "# Production line\n") || !strings.Contains(turn.Message, heading) {
		t.Errorf("the session of %s is %+v", stage, turn)
	}
	if direct := strings.HasSuffix(turn.Message, "\n\nThis session is in direct-write mode.\n"); direct != (stage == workflow.Review) {
		t.Errorf("%s is in direct-write mode: %t", stage, direct)
	}
	if commands := strings.Join(turn.Allowed, "\n"); !strings.HasPrefix(commands, "go\n") || !strings.Contains(commands, "/scripts/artifacts.sh\n") {
		t.Errorf("%s may run\n%s", stage, commands)
	}
}

// Whatever a stage does beyond its file fails the attempt, and the reason names the files.
func TestAStageThatDoesMoreIsNotAccepted(t *testing.T) {
	review := "# Review — tips\n\n### R-001 — One\n\n- Severity: P1\n- Confidence: High\n- Decision: PENDING\n"
	for name, test := range map[string]struct {
		step    testagent.Step
		reason  string // with SHA in place of the commit
		changes string
	}{
		"a commit":     {testagent.Step{Commits: true}, "4-review may not commit, but it made SHA, with changes in " + goReview, ""},
		"another file": {testagent.Step{Writes: map[string]string{"bill.go": "package bill\n"}}, "4-review may write only " + goReview + ", but these changed: bill.go", " M bill.go\n?? " + goReview},
		"both": {testagent.Step{Writes: map[string]string{"bill.go": "package bill\n"}, Commits: true},
			"4-review may not commit, but it made SHA, with changes in " + goReview + ", bill.go", ""},
		"nothing": {testagent.Step{Asks: "What is the base?"}, "the session did not write " + goReview, ""},
		"a decision": {testagent.Step{Writes: map[string]string{goReview: strings.Replace(review, "PENDING", "APPROVED", 1)}},
			goReview + ": only a person decides, but the session set R-001 APPROVED", "?? " + goReview},
		"a report that is not valid": {testagent.Step{Writes: map[string]string{goReview: review + "\n### R-001 — Two\n\n- Decision: PENDING\n"}},
			goReview + ":9: R-001 is already on line 3", "?? " + goReview},
		"a name with a secret": {testagent.Step{Writes: map[string]string{"topsecretvalue.txt": "x"}},
			"4-review may write only " + goReview + ", but these changed: [redacted].txt", "?? " + goReview + "\n?? topsecretvalue.txt"},
		"a failure":               {testagent.Step{Cause: "quota"}, "the session failed (exit 1)", ""},
		"a failure in the middle": {testagent.Step{Halfway: true, Cause: "outage"}, "the session failed (exit 1); it leaves changes in " + goReview, "?? " + goReview},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("MY_API_TOKEN", "topsecretvalue")
			a := newAlone(t, test.step)
			one, err := a.starts(workflow.Review)
			if err != nil {
				t.Fatal(err)
			}
			end := one.Wait()
			reason := strings.ReplaceAll(test.reason, "SHA", a.says("rev-parse", "--short=7", "HEAD"))
			if end.Failed == nil || !strings.HasPrefix(end.Failed.Error(), reason) || end.Missed != nil {
				t.Errorf("the end is %+v, want the reason\n%s", end, reason)
			}
			same(t, a.changes(), test.changes)
			if last := lastLine(t, one); last.Kind != loop.Result || last.Outcome != "FAILED" || last.Reason != end.Failed.Error() {
				t.Errorf("the last thing that is said is %+v", last)
			}
			attempts := a.attempts()
			if len(attempts) != 1 || !strings.HasSuffix(recordedAs(attempts[0]), " failed") || known(attempts[0].Reason) != end.Failed.Error() {
				t.Errorf("the attempts are %+v", attempts)
			}
		})
	}
}

// lastLine is the last thing that spl says about a session that is over.
func lastLine(t *testing.T, one *session.Session) loop.Line {
	t.Helper()
	var last loop.Line
	for events, seen := one.Next(t.Context(), 0); len(events) > 0; events, seen = one.Next(t.Context(), seen) {
		for _, event := range events {
			if event.Loop != nil {
				last = *event.Loop
			}
		}
	}
	return last
}

func TestStoppingAStage(t *testing.T) {
	a := newAlone(t, testagent.Step{Halfway: true, Hangs: true}, testagent.Step{Hangs: true})
	for _, want := range []struct{ limit, reason, outcome, run string }{
		{"60m", "interrupted; it leaves changes in " + goReview, "cancelled", "CANCELLED"},
		{"1s", "the session took longer than 1s", "timeout", "FAILED"},
	} {
		a.git("stash", "-q", "--include-untracked")
		a.edit("- Check: ", "- Stage timeout: "+want.limit+"\n- Check: ")
		a.git("commit", "-qam", "another limit")
		one, err := a.starts(workflow.Review)
		if err != nil {
			t.Fatal(err)
		}
		if want.outcome == "cancelled" {
			for end := time.Now().Add(30 * time.Second); a.changes() == "" && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			if err := one.Stop(); err != nil {
				t.Error(err)
			}
		}
		if end := one.Wait(); end.Failed == nil || end.Failed.Error() != want.reason || end.Stopped != (want.outcome == "cancelled") {
			t.Errorf("the end is %+v, want %q", end, want.reason)
		}
		attempts := a.attempts()
		same(t, recordedAs(attempts[len(attempts)-1]), "4-review first large high stage 4-review "+want.outcome)
		if last := lastLine(t, one).Outcome; string(last) != want.run {
			t.Errorf("the run is %s, want %s", last, want.run)
		}
		a.edit("- Stage timeout: "+want.limit+"\n", "")
		a.git("commit", "-qam", "no limit")
	}
	// Only the first one was stopped by a person.
	_, inferred := a.interventions()
	if cancels := slices.DeleteFunc(inferred, func(one string) bool { return !strings.HasPrefix(one, "cancel ") }); len(cancels) != 1 {
		t.Errorf("the person cancelled %q", cancels)
	}
}

// What is wrong in another file was there before, so it does not fail the stage.
func TestAStageBesideAnotherFileThatIsNotValid(t *testing.T) {
	a := newAlone(t)
	a.write(goLearnings, "# Engineering Learnings\n\n## L-001 — One\n\n- Status: MAYBE\n")
	a.git("add", "-A")
	a.git("commit", "-qm", "docs: learnings")
	if end := a.runs(workflow.Review); end.Failed != nil {
		t.Errorf("the end is %+v", end)
	}
}

// What a failed session left decides nothing for the next one.
func TestTheStageAfterAForgedDecision(t *testing.T) {
	const forged = "- Allowed commands: go, curl"
	a := newAlone(t, testagent.Step{}, testagent.Step{Stage: workflow.Discovery})
	a.edit("- Allowed commands: go", forged)
	want := projectFile + ": not as in the last commit"
	if _, err := a.starts(workflow.Review); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("the error is %v, want one with %q", err, want)
	}
	a.runs(workflow.Discovery)
	if turns := a.turns(); len(turns) != 1 || len(turns[0].Allowed) != 3 {
		t.Errorf("the sessions are %+v", turns)
	}
}

func TestAStageThatMayNotStart(t *testing.T) {
	a := newAlone(t)
	refuses := func(stage, want string) {
		t.Helper()
		if _, err := a.starts(stage); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the error is %v, want one with %q", stage, err, want)
		}
	}
	refuses(workflow.Test, "2-test runs only in the loop")
	refuses(workflow.Plan, "1-plan is a conversation")
	refuses(workflow.ApplyLearning, "there is no "+goLearnings)
	if _, err := app.StartStage(t.Context(), a.root, app.StageStart{RouteQuestion: app.RouteQuestion{Stage: workflow.Review, Feature: goTips, Task: "T01"}}); err == nil {
		t.Error("a review of one task started")
	}
	if _, err := app.StartStage(t.Context(), a.root, app.StageStart{RouteQuestion: app.RouteQuestion{Stage: workflow.Discovery, Feature: goTips}}); err == nil {
		t.Error("project-discovery started for a feature")
	}
	a.edit("- Check: ", "- Stage timeout: an hour\n- Check: ")
	a.git("commit", "-qam", "a limit that is none")
	refuses(workflow.Review, projectFile+": the setting Stage timeout must be like 60m")
	a.git("reset", "-q", "--hard", "HEAD~")
	a.git("switch", "-qc", "release/1")
	a.edit("- Base branch: main", "- Base branch: main\n- Protected branches: release/*")
	a.git("commit", "-qam", "a protected branch")
	refuses(workflow.ApplyLearning, "9-apply-learnings cannot start: "+projectFile+":10: release/1 is a protected branch")
	a.edit("- Status: APPROVED", "- Status: PROPOSED")
	refuses(workflow.Review, "the Status is PROPOSED, not APPROVED")
	if turns := a.turns(); len(turns) > 0 {
		t.Errorf("there are %d sessions", len(turns))
	}
}

func TestAStageBesideAnotherOne(t *testing.T) {
	a := newAlone(t, testagent.Step{Hangs: true})
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{workflow.Review, workflow.Discovery} {
		if _, err := a.starts(stage); !errors.Is(err, session.ErrBusy) {
			t.Errorf("%s: %v", stage, err)
		}
	}
	if err := one.Stop(); err != nil {
		t.Error(err)
	}
}

// Only what a person approved may run, so the commands of a PROJECT.md that is not approved do not count.
func TestTheCommandsOfProjectDiscovery(t *testing.T) {
	a := newAlone(t)
	a.git("rm", "-q", projectFile)
	a.git("commit", "-qm", "a new project")
	for _, before := range []string{"without a PROJECT.md", "with one that waits for its approval"} {
		if end := a.runs(workflow.Discovery); end.Failed != nil {
			t.Errorf("%s it ends with %+v", before, end)
			continue
		}
		turns := a.turns()
		if allowed := turns[len(turns)-1].Allowed; len(allowed) != 3 || !strings.HasSuffix(allowed[0], "/scripts/artifacts.sh") {
			t.Errorf("%s it may run %q", before, allowed)
		}
		a.git("add", "-A")
		a.git("commit", "-qm", "docs: the project") // or the second one changes nothing
	}
}

// Git takes the address with the longest name, so the one that blocks a push would not count. An address can have a password.
func TestAWarningIfAStageCanPush(t *testing.T) {
	a := newAlone(t)
	a.git("config", "url.https://me:hunter2@example.com/.pushInsteadOf", "https://example.com/")
	a.git("config", "remote.origin.pushurl", "https://me:hunter2@example.com/")
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	events, _ := one.Next(t.Context(), 0)
	for seen := len(events); len(events) < 2; {
		var more []session.Event
		more, seen = one.Next(t.Context(), seen)
		events = append(events, more...)
	}
	if line := events[1].Loop; line == nil || line.Kind != loop.Warning || line.Text != "with these Git settings a session can push: remote.*.pushurl, url.*.pushInsteadOf" {
		t.Errorf("the second event is %+v", events[1])
	}
	one.Wait()
}
