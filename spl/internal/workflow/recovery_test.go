package workflow_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// unexplained is in the text for a reason that nothing is known about.
const unexplained = "spl does not know this reason"

// expansion is what Bash puts in place of a variable or a command, without the ones inside.
var expansion = regexp.MustCompile(`\$\{[^{}]*\}|\$\([^()]*\)|\$[A-Za-z_][A-Za-z0-9_]*|\$[0-9]`)

// filled is a text of a script with a word in place of each of them.
func filled(text string) string {
	for expansion.MatchString(text) {
		text = expansion.ReplaceAllString(text, "X")
	}
	return text
}

// textsIn has the texts that these scripts have between quotes after a pattern.
func textsIn(t *testing.T, files, before string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join("../../..", files))
	if err != nil || len(names) == 0 {
		t.Fatalf("%s: there are %d files, %v", files, len(names), err)
	}
	pattern := regexp.MustCompile(`(?m)` + before + `"((?:[^"\\\n]|\\.)*)"`)
	var found []string
	for _, name := range names {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// Bash can have quotes inside of $( ), and a pattern only sees that without the inner ones.
		for _, match := range pattern.FindAllStringSubmatch(filled(strings.ReplaceAll(string(text), `"${`, `${`)), -1) {
			found = append(found, match[1])
		}
	}
	return found
}

func recovery(t *testing.T, ended workflow.Ended) string {
	t.Helper()
	service := workflow.Service{Root: t.TempDir()}
	return strings.Join(service.Recovery(t.Context(), ended), "\n")
}

func failed(task, stage, reason string) workflow.Ended {
	return workflow.Ended{Task: task, Stage: stage, Loop: true, Outcome: "FAILED", Reason: reason}
}

func expectExplained(t *testing.T, reason string) {
	t.Helper()
	for _, where := range [][2]string{{"", ""}, {"T01", workflow.Test}, {"T01", workflow.Build}, {"FIX-001", workflow.FixExecution}} {
		if text := recovery(t, failed(where[0], where[1], reason)); text == "" || strings.Contains(text, unexplained) {
			t.Errorf("%q after %q has no recovery text of its own: %q", reason, where, text)
		}
	}
}

// Each reason with which the scripts stop the loop. Some have the reason in a variable first.
func TestEveryReasonOfTheLoopHasARecoveryText(t *testing.T) {
	reasons := slices.Concat(textsIn(t, "scripts/ralph.sh", `\bfail `), textsIn(t, "scripts/loop/*.sh", `\bfail `),
		textsIn(t, "scripts/loop/session.sh", `\bproblem=`), textsIn(t, "scripts/loop/verdict.sh", `\bpassed=`),
		textsIn(t, "scripts/lib.sh", `echo `))
	for _, only := range []string{"X", "X: X"} { // those that are in a variable, and the verdict
		reasons = slices.DeleteFunc(reasons, func(reason string) bool { return reason == only })
	}
	reasons = slices.DeleteFunc(reasons, func(reason string) bool {
		// Of lib.sh only the one about the file is a reason. The others come before an unexpected error.
		return !strings.Contains(reason, " ") || strings.HasSuffix(reason, "is missing") || strings.HasPrefix(reason, "X: ") && !strings.Contains(reason, "the checks pass")
	})
	reasons = append(reasons, "red is not valid: a new test did not fail, it is passed: X")
	if len(reasons) < 50 {
		t.Fatalf("there are only %d reasons: %q", len(reasons), reasons)
	}
	for _, reason := range reasons {
		expectExplained(t, reason)
	}
}

// The tests of the loop often name only a part of a reason.
var whole = map[string]string{
	"took longer than 1s":            "the session took longer than 1s",
	"must be like 60m":               "Stage timeout and Check timeout must be like 60m",
	"git switch feature/x":           "HEAD is detached. To go back: git switch feature/x",
	"depends on T1, which is open":   "T02 depends on T1, which is open",
	"depends on T02, which is open":  "T01 depends on T02, which is open",
	"depends on T03, which is open":  "T02 depends on T03, which is open",
	"no test failed that is new":     "red is not valid: no test failed that is new or that passed before",
	"src/my file":                    "changed since PROJECT.md was written: src/my file",
	"src/old one":                    "changes hidden from Git: src/old one",
	"change":                         "the test report changes tracked files: gates.conf",
	"results.sh is not committed":    "results.sh is not committed",
	"changed protected files: X:":    "changed protected files: X",
	"red is not valid: X":            "red is not valid: a new test did not fail, it is passed: X",
	"the test report is not valid: ": "the test report is not valid: it is empty",
}

func TestEveryReasonInTheTestsOfTheLoopHasARecoveryText(t *testing.T) {
	const args = `"[^"]*" `
	reasons := slices.Concat(textsIn(t, "tests/*_test.sh", `^[^#\n]*\bexpect_failed `+args), textsIn(t, "tests/*_test.sh", `^[^#\n]*\bexpect_refused `),
		textsIn(t, "tests/*_test.sh", `ralph: FAILED [^:"]*: `))
	seen := 0
	for _, reason := range reasons {
		if reason == "" || strings.Trim(reason, "X ") == "" { // the caller has it, or any reason is right
			continue
		}
		seen++
		if complete, ok := whole[reason]; ok {
			reason = complete
		}
		expectExplained(t, reason)
	}
	if seen < 100 {
		t.Errorf("there are only %d reasons", seen)
	}
}

func contains(t *testing.T, name, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s: the text does not have %q:\n%s", name, want, text)
		}
	}
}

func TestWhatToDoAfterEachOutcome(t *testing.T) {
	for name, test := range map[string]struct {
		ended workflow.Ended
		wants []string
	}{
		"a rejected red":    {failed("T01", workflow.Test, "red is not valid: a new test did not fail, it is passed: TestX"), []string{"Revert the commits of the task", "A commit on top does not change that", "starts again"}},
		"no trailer":        {failed("T01", workflow.Test, "red is not valid: abc1234 does not have the trailer of stage 2"), []string{"only that commit"}},
		"the checks pass":   {failed("T01", workflow.Test, "the checks pass without the implementation"), []string{"Revert the commits of the task"}},
		"protected files":   {failed("T01", workflow.Build, "changed protected files: go.mod"), []string{"commit on top", "one more commit"}},
		"an approval":       {failed("", "", "docs/x/PLAN.md is not APPROVED"), []string{"approve"}},
		"a finding":         {failed("", "", "R-001 is not APPROVED"), []string{"finding"}},
		"the branch":        {failed("", "", "main is the base branch"), []string{"git switch"}},
		"another reason":    {failed("T01", workflow.Build, "the moon is full"), []string{unexplained, "Start the loop again"}},
		"a used-up quota":   {workflow.Ended{Task: "T01", Stage: workflow.Build, Loop: true, Outcome: "FAILED", Reason: "the session failed (exit 1)", Cause: "quota"}, []string{"quota", "RUN.md"}},
		"nobody signed in":  {workflow.Ended{Stage: workflow.Review, Outcome: "FAILED", Reason: "the session failed (exit 1)", Cause: "auth"}, []string{"Sign in"}},
		"DONE":              {workflow.Ended{Loop: true, Outcome: "DONE"}, []string{"next"}},
		"LIMIT":             {workflow.Ended{Loop: true, Outcome: "LIMIT"}, []string{"Start the loop again"}},
		"USAGE":             {workflow.Ended{Loop: true, Outcome: "USAGE", Reason: "there is no agent X"}, []string{"arguments"}},
		"cancelled":         {workflow.Ended{Task: "T01", Stage: workflow.Build, Loop: true, Outcome: "CANCELLED", Reason: "interrupted"}, []string{"Start the loop again"}},
		"cancelled early":   {workflow.Ended{Loop: true, Outcome: "CANCELLED", Reason: "interrupted"}, []string{"Start the loop again"}},
		"a killed loop":     {workflow.Ended{Task: "T01", Stage: workflow.Build, Loop: true}, []string{"Start the loop once before you commit"}},
		"a stage":           {workflow.Ended{Stage: workflow.Review, Outcome: "DONE"}, []string{"next"}},
		"a cancelled stage": {workflow.Ended{Stage: workflow.Review, Outcome: "CANCELLED", Reason: "interrupted; it leaves changes in docs/x/REVIEW.md"}, []string{"docs/x/REVIEW.md", "Start the stage again"}},
		"stage 5 without a task": {workflow.Ended{Stage: workflow.FixPlanning, Outcome: "FAILED", Reason: "the session did not write docs/x/TASKS.md"},
			[]string{"can be right"}},
		"a commit of stage 4": {workflow.Ended{Stage: workflow.Review, Outcome: "FAILED", Reason: "4-review may not commit, but it made abc1234, with changes in go.mod"},
			[]string{"git revert", "before the next stage"}},
		"a forged decision": {workflow.Ended{Stage: workflow.Review, Outcome: "FAILED", Reason: "docs/x/REVIEW.md: only a person decides, but the session set R-001 APPROVED"},
			[]string{"Take", "decision"}},
	} {
		t.Run(name, func(t *testing.T) {
			test.ended.Feature = "docs/x"
			text := recovery(t, test.ended)
			contains(t, name, text, test.wants...)
			if name != "another reason" && strings.Contains(text, unexplained) {
				t.Errorf("the text is %s", text)
			}
		})
	}
}

// What a stage without the loop may not leave has its texts in outside.go and in the package app.
func TestEveryReasonOfAStageHasARecoveryText(t *testing.T) {
	for _, reason := range []string{
		"interrupted", "the session took longer than 60m", "the session failed (exit 3)", "it leaves changes in go.mod",
		"spl cannot say what it changed: no Git", "the Git configuration or a hook changed", "the branch changed",
		"history was rewritten, with changes in go.mod", "nothing was committed", "changes that are not committed: go.mod",
		"changed protected files: docs/x/PLAN.md", "committed changes that were there before the session: go.mod",
		"4-review may not commit, but it made abc1234", "4-review may write only docs/x/REVIEW.md, but these changed: go.mod",
		"docs/x/REVIEW.md is no regular file any more", "the session did not write docs/x/REVIEW.md",
		"docs/x/REVIEW.md: it had decisions of a person already, so a new report has to go somewhere else",
		"docs/x/REVIEW.md: only a person decides, but the session set R-001 APPROVED",
		"docs/x/LEARNINGS.md: only stage 9 sets ENFORCED, and only for a learning that is APPROVED, but the session set it for L-001",
		"docs/x/LEARNINGS.md: the session took back decisions of a person: L-001 APPROVED",
		"docs/x/REVIEW.md:7: the Severity of R-001 is missing", "these processes of the session do not end: sh (12)",
	} {
		for _, stage := range []string{workflow.Review, workflow.ApplyLearning, workflow.Discovery} {
			text := recovery(t, workflow.Ended{Feature: "docs/x", Stage: stage, Outcome: "FAILED", Reason: reason})
			if text == "" || strings.Contains(text, unexplained) || strings.Contains(text, "loop") {
				t.Errorf("%s after %s: the text is %q", reason, stage, text)
			}
		}
	}
}

// step is the first text that has these words, and follow does what its command says, if it has one.
func (r repo) follow(ended workflow.Ended, words string) {
	r.Helper()
	service := workflow.Service{Root: r.root}
	for _, step := range service.Recovery(r.Context(), ended) {
		if !strings.Contains(step, words) {
			continue
		}
		command := regexp.MustCompile(`git (revert --no-edit( [0-9a-f]{7,})+|commit --allow-empty -m \S+)`).FindString(step)
		if command == "" {
			r.Fatalf("there is no command in %q", step)
		}
		r.git(strings.Fields(command)[1:]...)
		return
	}
	r.Fatalf("no step has %q: %q", words, service.Recovery(r.Context(), ended))
}

// endedAs is what the last line of the loop says.
func endedAs(t *testing.T, line string) workflow.Ended {
	t.Helper()
	parts := regexp.MustCompile(`^ralph: FAILED (?:(\S+) (\d-\S+)|before the first session): (.*)$`).FindStringSubmatch(line)
	if parts == nil {
		return workflow.Ended{Feature: feature, Task: "T01", Stage: workflow.Test, Loop: true} // it was killed
	}
	ended := failed(parts[1], parts[2], parts[3])
	ended.Feature = feature
	if ended.Reason == "interrupted" {
		ended.Outcome = "CANCELLED"
	}
	return ended
}

// What the text says about the next run is what the real loop does.
func TestAStage2ThatEndedEarlyAfterItsTests(t *testing.T) {
	const second = `echo two >tests/T01b; commit test; echo three >tests/T01b; commit test; ` // which only a revert in order takes back
	for name, end := range map[string]string{
		"cancelled": `kill -TERM "$PPID"; sleep 20`, // timeout, which the loop started, is not the loop
		"failed":    `exit 3`,
		"too long":  `sleep 20`,
		"killed":    `kill_loop`,
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			if name == "too long" {
				r.edit(projectFile, "- Base branch: main\n", "- Base branch: main\n- Stage timeout: 2s\n")
				r.save("")
			}
			if name == "cancelled" {
				end = strings.Replace(end, "$PPID", "$(ps -o ppid= -p $PPID | tr -d ' ')", 1)
			}
			ended := endedAs(t, r.ralph(goodTest+second+end))
			service := workflow.Service{Root: r.root}
			text := strings.Join(service.Recovery(t.Context(), ended), "\n")
			contains(t, name, text, "goes on with stage 3", "tests are missing", r.git("rev-parse", "--short=7", "HEAD"))

			again := repo{t, filepath.Join(t.TempDir(), "again")}
			if err := os.CopyFS(again.root, os.DirFS(r.root)); err != nil {
				t.Fatal(err)
			}
			if session, last := r.starts(); session != "T01 "+workflow.Build {
				t.Errorf("the loop starts %q, with the last line %s", session, last)
			}

			if name == "killed" { // the loop has to look at it first
				again.starts()
			}
			again.follow(ended, "tests are missing")
			if session, last := again.starts(); session != "T01 "+workflow.Test {
				t.Errorf("after the revert the loop starts %q, with the last line %s", session, last)
			}
			if text := strings.Join((&workflow.Service{Root: again.root}).Recovery(t.Context(), ended), "\n"); strings.Contains(text, "stage 3") {
				t.Errorf("after the revert the text is\n%s", text)
			}
		})
	}
}

// Files that the session did not commit stop the next run, so the text names them.
func TestTheFilesThatASessionLeft(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.write("mine.txt", "")
	ended := endedAs(t, r.ralph(goodTest+`echo >more.txt; echo >>go.mod; exit 3`))
	service := workflow.Service{Root: r.root}
	text := strings.Join(service.Recovery(t.Context(), ended), "\n")
	contains(t, "with files", text, "go.mod, more.txt")
	if strings.Contains(text, "mine.txt") {
		t.Errorf("the text has a file that was there before:\n%s", text)
	}
	if session, _ := r.starts(); session != "" {
		t.Errorf("the loop starts %s", session)
	}
}

// The steps for other failures, as the real loop takes them.
func TestTheStepsLeadToTheNextSession(t *testing.T) {
	for name, test := range map[string]struct {
		agent string
		words string // of the step
		next  string // the session after it
	}{
		"a rejected test":          {badTest, "Revert the commits", "T01 " + workflow.Test},
		"two rejected tests":       {goodTest + badTest, "Revert the commits", "T01 " + workflow.Test},
		"a test without a trailer": {goodTest + `echo >note.txt; git add -A; git commit -qm untagged`, "only that commit", "T01 " + workflow.Build},
		"a changed gate":           {stage2 + `echo >>gate.txt; commit build`, "Revert the commits", "T01 " + workflow.Test},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			ended := endedAs(t, r.ralph(test.agent))
			r.follow(ended, test.words)
			if session, last := r.starts(); session != test.next {
				t.Errorf("after %q the loop starts %q, want %q. Its last line is %s", ended.Reason, session, test.next, last)
			}
		})
	}
}

// After a kill the loop takes a commit of a person for one of the session, until there is another one on top.
func TestAFileThatAPersonCommittedAfterAKill(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(goodTest + `kill_loop`)
	r.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n- Risk High: claude, -, high\n")
	r.save("")
	_, last := r.starts()
	ended := endedAs(t, last)
	contains(t, "the reason", ended.Reason, "changed protected files")
	r.follow(ended, "one more commit")
	if session, last := r.starts(); session != "T01 "+workflow.Build {
		t.Errorf("the loop starts %q, with the last line %s", session, last)
	}
}
