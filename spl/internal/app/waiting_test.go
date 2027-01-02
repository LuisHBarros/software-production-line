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
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// twice is the prepared review with two findings that have these decisions.
func twice(t *testing.T, first, second string) string {
	t.Helper()
	review := strings.ReplaceAll(text(t, "../testagent/testdata/go/4-review/REVIEW.md"), "@FEATURE@", "tips")
	before, rest, _ := strings.Cut(review, "### R-001")
	finding, after, _ := strings.Cut(rest, "## Risks")
	return before + "### R-001" + strings.Replace(finding, "PENDING", first, 1) +
		"### R-002" + strings.Replace(finding, "PENDING", second, 1) + "## Risks" + after
}

// noQuestion expects that nobody can decide that, and why.
func (a alone) noQuestion(file, of string, want ...string) {
	a.Helper()
	_, err := app.ReadQuestion(a.Context(), a.root, file, of)
	if err == nil {
		a.Errorf("there is a question about %s in %s", of, file)
		return
	}
	has(a.T, "the error", err.Error(), want...)
}

// A review that gives a decision itself is not accepted, and its file is still there. The next decision would commit it.
func TestNoDecisionCommitsTheOneOfAnAgent(t *testing.T) {
	a := goingOn(t, testagent.Step{Stage: workflow.Review, Writes: map[string]string{goReview: twice(t, "APPROVED", "PENDING")}}).built()
	ending := a.continues(a.plans())
	if ending.Outcome != "FAILED" {
		t.Fatalf(theEnding, ending)
	}
	has(t, "what to do", strings.Join(ending.Steps, "\n"), "or remove the file")

	a.noQuestion(goReview, "R-002", "R-001 is APPROVED", "the last commit does not have that")
	step := a.nextIs("decide")
	if blockers := step.Status.Next.Blockers; len(blockers) != 1 || !strings.Contains(blockers[0].Reason, "R-001 is APPROVED") {
		t.Errorf("the blockers are %+v", blockers)
	}

	a.replacesIn(goReview, "- Decision: APPROVED", "- Decision: PENDING")
	a.repo.decides(goReview, "R-001", app.Rejected, "")
	a.repo.decides(goReview, "R-002", app.Approved, "")
}

// The commit of a decision would tell the loop that a person has looked at what its session did.
func TestNoDecisionOverASessionThatTheLoopRefused(t *testing.T) {
	a := goingOn(t, testagent.Step{Stage: workflow.Test}, testagent.Step{Stage: workflow.Build, Commits: true,
		Writes: map[string]string{goReview: twice(t, "APPROVED", "PENDING")}})
	before := a.asks(projectFile, statusField)
	if code, _, err := app.RunLoop(a.root, []string{"--agent", "first", goTips, "1"}, "", nil, nil, nil); err != nil || code == 0 {
		t.Fatalf("the loop ends with %d, %v", code, err)
	}
	head := a.says("rev-parse", "HEAD")
	const stopped = "the loop stopped at T01 3-build and did not accept it"
	if _, err := before.Decide(t.Context(), app.Approved, ""); err == nil || !strings.Contains(err.Error(), stopped) {
		t.Errorf("the key: the error is %v, want one with %q", err, stopped)
	}
	a.noQuestion(goReview, "R-002", stopped, "commit on top")
	a.noQuestion(goPlan, statusField, stopped)
	a.noQuestion(projectFile, statusField, stopped)
	same(t, a.says("rev-parse", "HEAD"), head)
	same(t, a.changes(), "")

	a.git("commit", "-q", "--allow-empty", "-m", "seen")
	a.asks(goReview, "R-002")
}

// While the loop runs, the person can look at a question. Only the key has to wait.
func TestAQuestionWhileTheLoopRuns(t *testing.T) {
	a := goingOn(t, testagent.Step{Hangs: true})
	one, err := app.StartLoop(a.root, []string{"--agent", "first", goTips, "1"}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { one.Stop() })
	for late := time.Now().Add(time.Minute); len(a.turns()) == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("the agent does not start")
		}
	}
	question := a.asks(goPlan, statusField)
	if _, err := question.Decide(t.Context(), app.Rejected, "no"); err == nil || !strings.Contains(err.Error(), "a loop is running") {
		t.Errorf(theError, err)
	}
}

// The session of a stage has no end yet then, but nobody has stopped spl.
func TestAQuestionWhileAStageRuns(t *testing.T) {
	a := goingOn(t, testagent.Step{Hangs: true}).built()
	if _, err := a.starts(workflow.Review); err != nil {
		t.Fatal(err)
	}
	same(t, a.asks(goPlan, statusField).Note, "")
}

// The file is what the person decides about, so they have to know that nobody accepted the session that wrote it.
func TestADecisionAfterASessionThatIsNotAccepted(t *testing.T) {
	a := goingOn(t, testagent.Step{Stage: workflow.Review, Writes: map[string]string{"other.txt": "more\n"}}).built()
	if ending := a.continues(a.plans()); ending.Outcome != "FAILED" {
		t.Fatalf(theEnding, ending)
	}
	has(t, "the note", a.asks(goReview, "R-001").Note, "The last session, 4-review, was not accepted", "may write only")
	a.repo.decides(goReview, "R-001", app.Approved, "")
	same(t, a.asks(goReview, "R-001").Note, "")
}

// A review and a verification look at commits, so what is in none is not in their report.
func TestContinueNamesWhatASessionDoesNotSee(t *testing.T) {
	a := goingOn(t).built()
	step := a.nextIs(workflow.Review, viewRoute)
	same(t, len(step.Warnings), 0)
	a.write("bill.go", text(t, filepath.Join(a.root, "bill.go"))+"\n// More.\n")
	if _, err := step.Start(t.Context(), ""); !errors.Is(err, app.ErrMoved) {
		t.Errorf("the error is %v, want %v", err, app.ErrMoved)
	}
	for _, name := range []string{"one.go", "two.go", "zoo.go"} {
		a.write(name, "package bill\n")
	}
	has(t, theWarning, strings.Join(a.plans().Warnings, "\n"), "these changes are not committed: bill.go, one.go, two.go and 1 more")
	same(t, len(a.turns()), 0)
	a.git("add", "-A")
	a.git("commit", "-qm", "more")
	same(t, len(a.plans().Warnings), 0)

	// Without the loop nobody looks at that for a stage that reads only the artifacts.
	a.write(goReview, twice(t, "APPROVED", "REJECTED"))
	a.git("add", "-A")
	a.git("commit", "-qm", "docs: decide")
	if err := os.Remove(filepath.Join(a.root, "zoo.go")); err != nil {
		t.Fatal(err)
	}
	same(t, len(a.nextIs("5-fix-planning", "5-fix-planning: first (stage 5-fix-planning), the tool decides, the tool decides").Warnings), 0)
}

// Stage 7 reads the code of the fixes.
func TestAVerificationDoesNotSeeWhatIsNotCommitted(t *testing.T) {
	a := goingOn(t)
	a.write(goTasks, strings.ReplaceAll(text(t, filepath.Join(a.root, goTasks)), "- [ ]", "- [x]"))
	a.git("commit", "-qam", "the fixes are done")
	same(t, strings.Join(a.plans().Warnings, "\n"), "")
	a.write("bill.go", text(t, filepath.Join(a.root, "bill.go"))+"\n// More.\n")
	same(t, a.plans().Status.Next.Stage, workflow.Verification)
	has(t, theWarning, strings.Join(a.plans().Warnings, "\n"), "these changes are not committed: bill.go")
}

// killed is a project whose loop was killed in a build session that had committed these files.
func killed(t *testing.T, writes map[string]string) alone {
	t.Helper()
	a := goingOn(t, testagent.Step{Stage: workflow.Test}, testagent.Step{Stage: workflow.Build, Commits: true, Writes: writes})
	if code, _, err := app.RunLoop(a.root, []string{"--agent", "first", goTips, "1"}, "", nil, nil, nil); err != nil || code == 0 {
		t.Fatalf("the loop ends with %d, %v", code, err)
	}
	a.forgetsTheEnd()
	return a
}

// interrupted is what spl says of its session.
const interrupted = "T01 3-build was interrupted, and nobody checked it"

// The loop wants the approval before it looks at the session that was interrupted, so the decision cannot wait for that.
func TestADecisionThatAKilledLoopNeeds(t *testing.T) {
	a := killed(t, nil)
	a.noQuestion(goReview, "R-001", interrupted, "Start the loop once")

	a.replacesIn(goPlan, isApproved, isProposed)
	same(t, len(a.nextIs("decide").Status.Next.Blockers), 0)
	has(t, "the note", a.asks(goPlan, statusField).Note, interrupted, "commit on top")
	a.replacesIn(projectFile, isApproved, isProposed)
	same(t, len(a.nextIs("decide").Status.Next.Blockers), 0)
	same(t, a.onboarding(), app.Onboarding{File: projectFile})
	question := a.asks(projectFile, statusField)
	has(t, "the note", question.Note, interrupted, "commit on top")
	same(t, strings.Count(question.Note, ".."), 0)
	a.replacesIn(projectFile, "# ", "# The ") // so that there is something to commit
	a.repo.decides(projectFile, statusField, app.Approved, "")
	a.replacesIn(goPlan, "# ", "# The ")
	a.repo.decides(goPlan, statusField, app.Approved, "")
	a.noQuestion(goReview, "R-001", interrupted, "Start the loop once")
}

// The agent has given R-001 a decision itself. What the loop does not need waits until it has looked at that.
func TestNoOtherDecisionBeforeAKilledLoopLooks(t *testing.T) {
	a := killed(t, map[string]string{goReview: twice(t, "APPROVED", "PENDING")})
	for _, file := range []string{goPlan, projectFile} {
		a.replacesIn(file, isApproved, isProposed)
		a.noQuestion(goReview, "R-002", interrupted, "Decide about "+file+" first", "start the loop once")
		question := a.asks(file, statusField)
		has(t, "the note", question.Note, interrupted, "changed "+goReview, "git diff ")
		a.replacesIn(file, isProposed, isApproved)
	}

	// Under another name nobody asks for the approval any more, and the loop does not find the feature.
	other := ".production-line/features/other"
	a.git("mv", goTips, other)
	a.git("commit", "-qm", "docs: another name")
	a.replacesIn(other+"/PLAN.md", isApproved, isProposed)
	for file, of := range map[string]string{other + "/PLAN.md": statusField, other + "/REVIEW.md": "R-002"} {
		a.noQuestion(file, of, interrupted, "there is no "+goPlan, "rm .git/production-line.")
	}
	a.forgetsTheSession()
	a.asks(other+"/REVIEW.md", "R-002")
}

// What the agent wrote into the file that waits for the approval is not to be taken for the text of the person.
func TestAnApprovalShowsWhatAKilledSessionChanged(t *testing.T) {
	for name, test := range map[string]struct {
		file, old, changed string
		shown              string // the title
	}{
		"the plan":   {goPlan, "Half a cent or more is rounded up", "Every cent is dropped", goPlan},
		"the tasks":  {goTasks, "Risk: Low", "Risk: High", goPlan},
		"PROJECT.md": {projectFile, "- Allowed commands: go", "- Allowed commands: go, curl", projectFile},
	} {
		t.Run(name, func(t *testing.T) {
			before := text(t, filepath.Join(goingOn(t).root, test.file))
			now := strings.Replace(before, test.old, test.changed, 1)
			if now == before {
				t.Fatalf("there is no %q in\n%s", test.old, before)
			}
			a := killed(t, map[string]string{test.file: now})
			a.replacesIn(test.shown, isApproved, isProposed)
			question := a.asks(test.shown, statusField)
			var shown []string
			for _, one := range question.Since {
				shown = append(shown, one.Title)
				for _, hunk := range one.Hunks {
					for _, line := range hunk.Lines {
						shown = append(shown, line.Sign+line.Text)
					}
				}
			}
			has(t, "the changes", strings.Join(shown, "\n"), test.file+" since T01 3-build began", "+"+firstLine(t, now, test.changed))
		})
	}
}

func firstLine(t *testing.T, text, part string) string {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, part) {
			return line
		}
	}
	t.Fatalf("there is no %q", part)
	return ""
}

// states are the files that the loop keeps about its sessions.
func (a alone) states() []string {
	a.Helper()
	files, err := filepath.Glob(filepath.Join(a.root, ".git", "production-line.*"))
	if err != nil {
		a.Fatal(err)
	}
	return slices.DeleteFunc(files, func(file string) bool { return filepath.Ext(file) == ".lock" })
}

// forgetsTheSession does what spl says if the loop cannot look any more.
func (a alone) forgetsTheSession() {
	a.Helper()
	for _, file := range a.states() {
		if err := os.Remove(file); err != nil {
			a.Fatal(err)
		}
	}
}

// forgetsTheEnd makes the last session of the loop one that had none, because the loop was killed.
func (a alone) forgetsTheEnd() {
	a.Helper()
	for _, file := range a.states() {
		values := strings.Split(text(a.T, file), "\x00")
		for i, value := range values {
			if strings.HasPrefix(value, "ended=") {
				values[i] = "ended="
			}
		}
		if err := os.WriteFile(file, []byte(strings.Join(values, "\x00")), 0o600); err != nil {
			a.Fatal(err)
		}
	}
}
