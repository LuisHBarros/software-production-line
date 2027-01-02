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
		"checks that fail":  {failed("T01", workflow.Build, "the checks fail"), []string{"Run the command of Check", "work of the session is wrong: Revert the commits"}},
		"a report of tests": {failed("T01", workflow.Test, "the test report changes tracked files: go.mod"), []string{"git restore", "a correction alone does not help", "Revert the commits"}},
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
		"LIMIT":             {workflow.Ended{Loop: true, Outcome: "LIMIT"}, []string{"Start the loop again", "enter on the home screen"}},
		"USAGE":             {workflow.Ended{Loop: true, Outcome: "USAGE", Reason: "there is no agent X"}, []string{"arguments"}},
		"cancelled":         {workflow.Ended{Task: "T01", Stage: workflow.Build, Loop: true, Outcome: "CANCELLED", Reason: "interrupted"}, []string{"Start the loop again"}},
		"cancelled early":   {workflow.Ended{Loop: true, Outcome: "CANCELLED", Reason: "interrupted"}, []string{"Start the loop again"}},
		"a killed loop":     {workflow.Ended{Task: "T01", Stage: workflow.Build, Loop: true}, []string{"Start the loop once before you commit"}},
		"a stage":           {workflow.Ended{Stage: workflow.Review, Outcome: "DONE"}, []string{"next"}},
		"a cancelled stage": {workflow.Ended{Stage: workflow.Review, Outcome: "CANCELLED", Reason: "interrupted; it leaves changes in docs/x/REVIEW.md"}, []string{"docs/x/REVIEW.md", "Start the stage again"}},
		"stage 5 without a task": {workflow.Ended{Stage: workflow.FixPlanning, Outcome: "FAILED", Reason: "the session did not write docs/x/TASKS.md"},
			[]string{"can be right", "decide these findings again", "Otherwise start the stage again"}},
		"stage 8 without a learning": {workflow.Ended{Stage: workflow.Learn, Outcome: "FAILED", Reason: "the session did not write docs/LEARNINGS.md"},
			[]string{"The log shows", "Start the stage again"}},
		"a commit of stage 4": {workflow.Ended{Stage: workflow.Review, Outcome: "FAILED", Reason: "4-review may not commit, but it made abc1234, with changes in go.mod"},
			[]string{"spl status names the commit", "git reset", "git commit --allow-empty", "Start the stage again"}},
		"a report that nobody commits": {workflow.Ended{Stage: workflow.Verification, Outcome: "DONE"}, []string{"docs/x/VERIFICATION.md", "commit it yourself", "next"}},
		"a commit of project-discovery": {workflow.Ended{Stage: workflow.Discovery, Outcome: "FAILED", Reason: "project-discovery may not commit, but it made abc1234"},
			[]string{"spl status names the commit", "git reset", "git commit --allow-empty"}},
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

// Nothing goes on after a commit of a session that spl does not accept until a person has one on top.
func TestTheStepsAfterACommitOfAStage(t *testing.T) {
	for _, reason := range []string{"8-learn may not commit, but it made abc1234", "changed protected files: go.mod",
		"committed changes that were there before the session: go.mod"} {
		text := recovery(t, workflow.Ended{Feature: "docs/x", Stage: workflow.ApplyLearning, Outcome: "FAILED", Reason: reason})
		contains(t, reason, text, "spl status names the commit", "git reset", "git commit --allow-empty")
		if strings.Contains(text, "nothing stops") {
			t.Errorf("%s: the text is\n%s", reason, text)
		}
	}
}

// These stages are parts of a conversation, which has no loop and no stage to start again.
func TestTheStepsAfterStages0And1(t *testing.T) {
	for _, stage := range []string{workflow.Requirements, workflow.Plan} {
		text := recovery(t, workflow.Ended{Feature: "docs/x", Stage: stage, Outcome: "FAILED", Reason: stage + " may not commit, but it made abc1234"})
		contains(t, stage, text, "spl status names the commit", "git reset", "git commit --allow-empty", "conversation")
		for _, wrong := range []string{"nothing stops", "Start the stage again", unexplained} {
			if strings.Contains(text, wrong) {
				t.Errorf("%s: the text has %q:\n%s", stage, wrong, text)
			}
		}
		for _, outcome := range []string{"CANCELLED", "UNKNOWN"} {
			text := recovery(t, workflow.Ended{Feature: "docs/x", Stage: stage, Outcome: outcome, Reason: "interrupted"})
			contains(t, stage+" "+outcome, text, "conversation")
		}
	}
}

// commands are the ones in a step that a person can copy as they are.
var commands = regexp.MustCompile(`git (revert --no-edit( [0-9a-f]{7,})+|commit --allow-empty -m \w+|stash --include-untracked|branch kept-[0-9a-f]{7,}|reset --keep [0-9a-f]{7,}|cherry-pick --allow-empty( [0-9a-f]{7,})+)`)

// follow does what the commands of the first step with these words say, and before that what an earlier step says about files.
func (r repo) follow(ended workflow.Ended, words string) {
	r.Helper()
	steps := (&workflow.Service{Root: r.root}).Recovery(r.Context(), ended)
	at := slices.IndexFunc(steps, func(step string) bool { return strings.Contains(step, words) })
	if at < 0 {
		r.Fatalf("no step has %q: %q", words, steps)
	}
	found := commands.FindAllString(steps[at], -1)
	if len(found) == 0 {
		r.Fatalf("there is no command in %q", steps[at])
	}
	if files := slices.IndexFunc(steps[:at], func(step string) bool { return strings.Contains(step, "git stash") }); files >= 0 {
		found = append(commands.FindAllString(steps[files], -1), found...)
	}
	for _, command := range found {
		r.git(strings.Fields(command)[1:]...)
	}
}

// startsWith fails if the next session of the loop is another one.
func (r repo) startsWith(want string) {
	r.Helper()
	if session, last := r.starts(); session != want {
		r.Errorf("the loop starts %q, want %q. Its last line is %s", session, want, last)
	}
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
		"cancelled": `kill -TERM "$(ps -o ppid= -p "$PPID" | tr -d ' ')"; sleep 20`, // $PPID is timeout, which the loop started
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
			ended := endedAs(t, r.ralph(goodTest+second+end))
			service := workflow.Service{Root: r.root}
			text := strings.Join(service.Recovery(t.Context(), ended), "\n")
			contains(t, name, text, "goes on with stage 3", "tests are missing", r.git("rev-parse", "--short=7", "HEAD"))

			again := repo{t, filepath.Join(t.TempDir(), "again")}
			if err := os.CopyFS(again.root, os.DirFS(r.root)); err != nil {
				t.Fatal(err)
			}
			r.startsWith("T01 " + workflow.Build)

			if name == "killed" { // the loop has to look at it first
				again.starts()
			}
			again.follow(ended, "tests are missing")
			again.startsWith("T01 " + workflow.Test)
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
	const (
		stash  = "Put them away"
		merges = `git switch -q feature/x; git merge -q --no-ff -m merge side`
	)
	for name, test := range map[string]struct {
		agent string
		words string // of the step
		next  string // the session after it
	}{
		"a rejected test":          {badTest, "Revert the commits", "T01 " + workflow.Test},
		"two rejected tests":       {goodTest + badTest, "Revert the commits", "T01 " + workflow.Test},
		"a test without a trailer": {goodTest + `echo >note.txt; git add -A; git commit -qm untagged`, "only that commit", "T01 " + workflow.Build},
		"a changed gate":           {stage2 + `echo >>gate.txt; commit build`, "Revert the commits", "T01 " + workflow.Test},
		"tests beside one without a trailer": {goodTest + `: >tests/passes; git add -A; git commit -qm untagged; exit 3`,
			"Revert the commits", "T01 " + workflow.Test},
		"a test that is not committed":      {`echo test >tests/T01; exit 3`, stash, "T01 " + workflow.Test},
		"a test that somebody forgot":       {`echo test >tests/T01`, stash, "T01 " + workflow.Test},
		"a test, and another file":          {goodTest + `echo >more.txt; exit 3`, stash, "T01 " + workflow.Build},
		"a new file beside the test":        {goodTest + `echo >more.txt`, stash, "T01 " + workflow.Build},
		"a killed loop, and a changed file": {goodTest + `echo >>bill.go; kill_loop`, stash, "T01 " + workflow.Build},
		"a killed build, and a new file":    {stage2 + `echo >src/T01; kill_loop`, stash, "T01 " + workflow.Build},
		"a killed loop, and a new file":     {`echo test >tests/T01; kill_loop`, stash, "T01 " + workflow.Test},
		"a merge":                           {`git switch -qc side; ` + goodTest + merges, "git reset", "T01 " + workflow.Test},
		"a merge of somebody else's work": {`git switch -qc side; echo >side.txt; git add -A; git commit -qm side; ` + merges + `; ` + goodTest,
			"git reset", "T01 " + workflow.Test},
		"a merge after an earlier test": {`[[ -f tests/T01 ]] || { ` + goodTest + `exit 3; }; git switch -qc side; echo >src/T01; commit build; ` + merges,
			"git reset", "T01 " + workflow.Build},
		"a fix that is not committed": {`echo test >tests/FIX-001; commit test; echo >src/FIX-001; exit 3`, stash, "FIX-001 " + workflow.FixExecution},
		"a fix without a test that fails": {`: >tests/FIX-001; commit test; echo >src/FIX-001; tick; commit fix`,
			"Revert the commits", "FIX-001 " + workflow.FixExecution},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			if strings.HasPrefix(test.next, "FIX") {
				r.tasksDone()
			}
			last := r.ralph(test.agent)
			if name == "a merge after an earlier test" {
				last = r.ralph(test.agent)
			}
			ended := endedAs(t, last)
			r.follow(ended, test.words)
			if session, last := r.starts(); session != test.next {
				t.Errorf("after %q the loop starts %q, want %q. Its last line is %s", ended.Reason, session, test.next, last)
			}
		})
	}
}

// The second failure comes before a session, and its steps are the ones for the session that is still open.
func TestTheStepsAfterASecondFailure(t *testing.T) {
	for name, test := range map[string]struct {
		prepare     func(r repo)
		agent       string
		reason      string
		words, next string
	}{
		"a changed file after a kill": {func(repo) {}, goodTest + `echo >>bill.go; kill_loop`, "uncommitted changes: bill.go", "Put them away", "T01 " + workflow.Build},
		"a new file of a build":       {func(repo) {}, `[[ -f tests/T01 ]] || { ` + goodTest + `exit; }; echo >src/T01`, "nothing was committed", "", "T01 " + workflow.Build},
		"a fix whose test passes": {repo.tasksDone, `: >tests/FIX-001; commit test; exit 3`,
			"FIX-001: the checks pass without the implementation", "Revert the commits", "FIX-001 " + workflow.FixExecution},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			test.prepare(r)
			last := r.ralph(test.agent)
			if test.words != "" {
				_, last = r.starts()
			}
			ended := endedAs(t, last)
			contains(t, name, ended.Reason, test.reason)
			if test.words != "" {
				r.follow(ended, test.words)
			} else { // here a commit of the person is right
				contains(t, name, strings.Join((&workflow.Service{Root: r.root}).Recovery(t.Context(), ended), "\n"), "src/T01", "Commit the ones that belong")
				r.save("")
			}
			r.startsWith(test.next)
		})
	}
}

// withMerge is a session that makes a merge, and what a person does before and after it.
type withMerge struct {
	agent  string
	before func(r repo) // the next session, if there is one
	after  func(r repo)
	reason string // of the next run
	next   string
}

// fails runs the session, and says how the loop ended last.
func (m withMerge) fails(r repo) workflow.Ended {
	r.Helper()
	last := r.ralph(m.agent)
	if m.before != nil {
		m.before(r)
		last = r.ralph(m.agent)
	}
	ended := endedAs(r.T, last)
	contains(r.T, "the reason", ended.Reason, "a merge was committed")
	if m.after != nil {
		m.after(r)
	}
	if m.reason != "" {
		_, last = r.starts()
		ended = endedAs(r.T, last)
		contains(r.T, "the next reason", ended.Reason, m.reason)
	}
	return ended
}

// expect follows the steps. They bring what a person committed back, and lead to the next session.
func (m withMerge) expect(r repo) {
	r.Helper()
	r.quick()
	ended := m.fails(r)
	if text := strings.Join((&workflow.Service{Root: r.root}).Recovery(r.Context(), ended), "\n"); strings.Contains(text, "Commit the ones") {
		r.Errorf("a commit would be on top of the merge:\n%s", text)
	}
	head := r.git("rev-parse", "HEAD")
	r.follow(ended, "Take the commits of the session")
	r.startsWith(m.next)
	if got := r.read("mine.txt"); got != "mine" {
		r.Errorf("mine.txt has %q", got)
	}
	if files := r.git("ls-files", "other.txt"); files != "" {
		r.Errorf("%s is back", files)
	}
	if kept := r.git("rev-parse", "kept-"+head[:7]); kept != head {
		r.Errorf("the branch keeps %s, want %s", kept, head)
	}
}

// What a person has committed stays, whenever that was, and what goes out of the branch is kept in another one.
func TestAMergeAndTheCommitsOfAPerson(t *testing.T) {
	const (
		// The loop reads the commits by their date, so this one is the first or the second.
		side      = `git switch -qc side; echo "// more" >>bill.go; GIT_COMMITTER_DATE="${date:-2040}-01-01T00:00:00Z" git commit -qam untagged; git switch -q feature/x; git merge -q --no-ff -m merge side; `
		build     = `[[ -f tests/T01 ]] || { ` + goodTest + `exit 3; }; `
		noTest    = "T01 " + workflow.Test
		noTrailer = "does not have the trailer of stage 2"
	)
	mine := func(r repo) {
		r.write("mine.txt", "mine")
		r.save("")
	}
	for name, test := range map[string]withMerge{
		"before the session":        {build + side, mine, nil, "", "T01 " + workflow.Build},
		"with a file of the person": {build + side, func(repo) {}, func(r repo) { mine(r); r.write("bill.go", "package bill\n") }, "", "T01 " + workflow.Build},
		"on top":                    {goodTest + side, nil, mine, noTrailer, noTest},
		"on top of an older commit": {goodTest + `date=2020; ` + side, nil, mine, "tests fail before the change", noTest},
		"on top, and a revert":      {goodTest + side, nil, func(r repo) { mine(r); r.git("revert", "--no-edit", "-m", "1", "HEAD^") }, noTrailer, noTest},
		"on top, and a revert of that": {goodTest + side, nil, func(r repo) {
			mine(r)
			r.write("other.txt", "")
			r.save("")
			r.git("revert", "--no-edit", "HEAD")
		}, noTrailer, noTest},
		"on top, and a revert of a revert": {goodTest + side, nil, func(r repo) {
			mine(r)
			r.git("revert", "--no-edit", "-m", "1", "HEAD^")
			r.git("revert", "--no-edit", "HEAD")
		}, noTrailer, noTest},
		"a change that is not committed": {goodTest + side, nil, func(r repo) { mine(r); r.write("bill.go", "package bill\n\n// mine\n") },
			"", noTest},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.expect(repo{t, r.root})
		})
	}
}

// Git takes no merge without -m, so nothing says to copy one.
func TestTwoMerges(t *testing.T) {
	r := newRepo(t)
	r.quick()
	ended := endedAs(t, r.ralph(`git switch -qc side; `+goodTest+`git switch -q feature/x; git merge -q --no-ff -m merge side`))
	r.git("switch", "-qc", "mine", "HEAD^")
	r.write("mine.txt", "mine")
	r.save("")
	r.git("switch", "-q", "feature/x")
	r.git("merge", "-q", "--no-ff", "-m", "mine", "mine")
	text := strings.Join((&workflow.Service{Root: r.root}).Recovery(t.Context(), ended), "\n")
	contains(t, "two merges", text, "merge again", r.git("rev-parse", "--short=7", "HEAD"))
	if strings.Contains(text, "git cherry-pick --allow-empty") {
		t.Errorf("the text copies a merge:\n%s", text)
	}
}

// After a kill nobody knows whose the last commits are, so the text names them.
func TestAMergeBeforeAKill(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(goodTest + `git switch -qc side; echo >side.txt; git add -A; git commit -qm side; git switch -q feature/x; git merge -q --no-ff -m merge side; kill_loop`)
	r.write("mine.txt", "mine")
	mine := r.save("")[:7]
	_, last := r.starts()
	ended := endedAs(t, last)
	text := strings.Join((&workflow.Service{Root: r.root}).Recovery(t.Context(), ended), "\n")
	contains(t, "after a kill", text, "killed", mine, "git cherry-pick")
	if tests := r.git("log", "--format=%h", "--abbrev=7", "--grep=^Production-Line: .*/T01 test", "-1"); tests == "" || strings.Contains(text, tests) {
		t.Errorf("the text takes a commit of the session, %q, for one of the person:\n%s", tests, text)
	}
	if strings.Contains(text, "git cherry-pick --allow-empty") {
		t.Errorf("the text says which one is of the person:\n%s", text)
	}
	again := repo{t, filepath.Join(t.TempDir(), "again")}
	if err := os.CopyFS(again.root, os.DirFS(r.root)); err != nil {
		t.Fatal(err)
	}
	again.git("status") // the copies have other times
	again.git("reset", "-q", "--keep", regexp.MustCompile(`git reset --keep ([0-9a-f]+)`).FindStringSubmatch(text)[1])
	again.startsWith("T01 " + workflow.Test) // without the commit of the person

	r.follow(ended, "Take the commits of the session")
	r.git("reset", "-q", "--keep", "HEAD^") // the commit on top belongs after the next one
	r.git("cherry-pick", mine)
	r.git("commit", "-q", "--allow-empty", "-m", "seen")
	r.startsWith("T01 " + workflow.Test)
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
	r.follow(ended, "since the session began: git diff "+r.before()+". If all of it is right, one more commit")
	r.startsWith("T01 " + workflow.Build)
}
