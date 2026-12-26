package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

const (
	planFile   = tips + "/PLAN.md"
	reviewFile = tips + "/REVIEW.md"
	noTerminal = "spl did not run in a terminal"
)

// interventions has a line for each one in the database: the kind, the source and the evidence.
func interventions(t *testing.T, project string) []string {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	found, err := db.Interventions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, one := range found {
		expect(t, "the feature", one.Feature, tips)
		lines = append(lines, string(one.Kind)+" "+string(one.Source)+": "+one.Evidence)
	}
	return lines
}

func retries(t *testing.T, project string) []string {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	found, err := db.Retries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(strings.ReplaceAll(record{attempts: found}.summary(), " ", "_"))
}

// changes commits another text in a file, and returns the short name of the commit.
func changes(t *testing.T, project, file, before, after, subject string) string {
	t.Helper()
	text := read(t, filepath.Join(project, file))
	if !strings.Contains(text, before) {
		t.Fatalf("%s has no %q", file, before)
	}
	write(t, project, file, strings.Replace(text, before, after, 1))
	gitIn(t, project, "commit", "-qam", subject)
	return git(t, "-C", project, "rev-parse", "HEAD")[:10]
}

func TestLoopRecordsARetryAManualCommitAndARestart(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ $PL_STAGE != 3-build || -e .git/fixed ]] || { touch .git/fixed; exit 3; }; work`)
	starts(t, project, program, "loop", "--agent", agent, tips, "1")
	expect(t, "the interventions before the restart", interventions(t, project), []string(nil))
	note := changes(t, project, "bill.go", "package", "// Ours.\npackage", "explain it")

	got := starts(t, project, program, "loop", "--agent", agent, tips, "1")

	expect(t, "stderr", got.stderr, "")
	want := []string{"restart inferred: run 2 started after run 1 had FAILED, and " + noTerminal,
		"manual_commit inferred: " + note + " has no trailer of a session: explain it"}
	expect(t, "the interventions", interventions(t, project), want)
	retried := []string{"T01_3-build_2_accepted"}
	expect(t, "the retries", retries(t, project), retried)

	// The next runs read the same runs and commits again, also in another worktree and after a typo.
	worktree := filepath.Join(t.TempDir(), "other")
	gitIn(t, project, "worktree", "add", "-q", "-b", "other", worktree)
	starts(t, worktree, program, "loop", "--agent", agent, tips)
	starts(t, project, program, "loop", "--agent", agent, tips, "typo")
	expect(t, "the last run", starts(t, project, program, "loop", "--agent", agent, tips).code, 0)
	expect(t, "the interventions after more runs", interventions(t, project), want)
	expect(t, "the retries after more runs", retries(t, project), retried)
}

func TestLoopRecordsADecisionOfAPerson(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, "work")
	changes(t, project, planFile, "APPROVED", "PROPOSED", "plan it")
	starts(t, project, program, "loop", "--agent", agent, tips)
	approved := changes(t, project, planFile, "PROPOSED", "APPROVED", "approve it")

	starts(t, project, program, "loop", "--agent", agent, tips)

	// The box of the decision is not a manual commit too.
	expect(t, "the interventions", interventions(t, project), []string{
		"restart inferred: run 2 started after run 1 had FAILED, and " + noTerminal,
		"decision explicit: " + approved + " has no trailer of a session and sets " + planFile + ":3 Status APPROVED"})
}

func waitForCommit(t *testing.T, project, subject string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); git(t, "-C", project, "log", "--format=%s", "--grep", subject) == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("there is no commit %s", subject)
		}
	}
}

// waitForSpl is Bash for an agent whose session goes on after its loop was killed and spl has ended.
const waitForSpl = `loop=$(ps -o ppid= -p $PPID | tr -d ' '); spl=$(ps -o ppid= -p $loop | tr -d ' ')
kill -9 $loop; while kill -0 $spl 2>/dev/null; do sleep 0.1; done
`

// The loop refuses such a commit, and the person takes it away or leaves it.
func TestLoopTakesNoCommitOfASessionForADecision(t *testing.T) {
	program := build(t)
	const decides = "sed -i 's/Decision: APPROVED/Decision: DEFERRED/' " + reviewFile + "; git commit -qam decide"
	for name, test := range map[string]struct {
		script string
		more   int // how many it has after the decisions of the person
	}{
		"with the trailer":    {decides + ` -m "Production-Line: tips/T01 test"; work`, 0},
		"without the trailer": {decides + "; work", 0},
		// Nobody can tell who made the commit then, so it is an inferred manual commit.
		"after the loop was killed": {waitForSpl + decides, 1},
	} {
		project := quick(t)
		changes(t, project, planFile, "APPROVED", "REJECTED", "no")
		changes(t, project, planFile, "REJECTED", "APPROVED", "yes")
		first, second := player(t, test.script), player(t, "work")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			starts(t, project, program, "loop", "--agent", first, tips)
			waitForCommit(t, project, "decide")
			starts(t, project, program, "loop", "--agent", second, tips)
			starts(t, project, program, "loop", "--agent", second, tips)

			var got []string
			for _, one := range interventions(t, project) {
				kind, _, _ := strings.Cut(one, ":")
				if kind != "restart inferred" {
					got = append(got, kind)
				}
			}
			want := []string{"decision explicit", "decision explicit", "manual_commit inferred"}
			expect(t, "the interventions", got, want[:2+test.more])
		})
	}
}

func TestLoopStoresNoSecretOfACommit(t *testing.T) {
	program := build(t)
	project := quick(t)
	token := "ghp" + "_" + strings.Repeat("MADEUP", 6)
	agent := player(t, "exit 3")
	starts(t, project, program, "loop", "--agent", agent, tips)
	note := changes(t, project, "bill.go", "package", "// Ours.\npackage", "use "+token)

	starts(t, project, program, "loop", "--agent", agent, tips)

	expect(t, "the interventions", interventions(t, project), []string{
		"restart inferred: run 2 started after run 1 had FAILED, and " + noTerminal,
		"manual_commit inferred: " + note + " has no trailer of a session: use " + mark})
	if strings.Contains(stored(t, project), token) {
		t.Error("the token is stored")
	}
}

// The record is not complete, and the loop goes on as if nothing had happened.
func TestLoopGoesOnIfGitCannotReadAnOldCommit(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "APPROVED", "REJECTED", "no")
	object := git(t, "-C", project, "rev-parse", "HEAD:"+planFile)
	changes(t, project, planFile, "REJECTED", "APPROVED", "yes")
	if err := os.Remove(filepath.Join(project, ".git", "objects", object[:2], object[2:])); err != nil {
		t.Fatal(err)
	}

	got := starts(t, project, program, "loop", "--agent", player(t, "work"), tips)

	if got.code != 0 || lastLine(got.stdout) != doneLine {
		t.Errorf("exit code %d, it prints\n%s", got.code, got.stdout)
	}
	if !strings.HasPrefix(got.stderr, "spl: warning: ") || strings.Count(got.stderr, "\n") != 1 || !strings.Contains(got.stderr, object) {
		t.Errorf("stderr is %q, want one line with the object", got.stderr)
	}
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), isDone)
	expect(t, "the attempts", run.summary(), allDone)
}

// The commit that the session of the first loop makes is not one of a person for the second one.
func TestASecondLoopLeavesTheCommitsOfTheFirstAlone(t *testing.T) {
	program := build(t)
	project := quick(t)
	inner := `"` + program + `" loop --agent "$0" ` + tips + ` >/dev/null 2>&1 || true`
	agent := player(t, `[[ $PL_STAGE == 3-build ]] || { work; exit; }; echo 1 >notes; git add notes; git commit -qm forgot; `+inner+"; work")
	fails := player(t, "exit 3")
	starts(t, project, program, "loop", "--agent", fails, tips)

	starts(t, project, program, "loop", "--agent", agent, tips, "1")
	starts(t, project, program, "loop", "--agent", agent, tips, "1")

	expect(t, "the interventions", interventions(t, project), []string{"restart inferred: run 2 started after run 1 had FAILED, and " + noTerminal})
}

// The older commits of the other branch are not from the run.
func TestLoopReadsTheCommitsOfABranchThatASessionSwitchedTo(t *testing.T) {
	program := build(t)
	project := quick(t)
	fails := player(t, "exit 3")
	starts(t, project, program, "loop", "--agent", fails, tips)
	gitIn(t, project, "switch", "-qc", "other")
	note := changes(t, project, "bill.go", "package", "// Ours.\npackage", "explain it")
	gitIn(t, project, "switch", "-q", "feature/x")
	time.Sleep(time.Second) // Git has whole seconds

	starts(t, project, program, "loop", "--agent", player(t, "git switch -q other"), tips)
	starts(t, project, program, "loop", "--agent", fails, tips)

	found := interventions(t, project)
	expect(t, "the last one", found[max(0, len(found)-1):], []string{"manual_commit inferred: " + note + " has no trailer of a session: explain it"})
}

// The next run can still read the commits, so nobody has to wait for them.
func TestLoopDoesNotWaitLongForGit(t *testing.T) {
	program := build(t)
	project := quick(t)
	installed, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	slow := filepath.Join(t.TempDir(), "git")
	script := "#!/usr/bin/env bash\n[[ \" $* \" != *' --ignore-missing '* ]] || sleep 30\nexec '" + installed + "' \"$@\"\n"
	if err := os.WriteFile(slow, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(slow)+":"+os.Getenv("PATH"))
	begin := time.Now()

	got := starts(t, project, program, "loop", "--agent", player(t, "work"), tips)

	if took := time.Since(begin); got.code != 0 || took > 25*time.Second {
		t.Errorf("exit code %d after %v, it prints\n%s", got.code, took, got.stdout)
	}
	if !strings.HasPrefix(got.stderr, "spl: warning: ") || !strings.Contains(got.stderr, "Git took too long") {
		t.Errorf("stderr is %q, want a warning", got.stderr)
	}
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), isDone)
	expect(t, "the attempts", run.summary(), allDone)
}
