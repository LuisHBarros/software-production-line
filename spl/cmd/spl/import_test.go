package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// ralph runs the loop itself, so the database hears nothing of it.
func ralph(t *testing.T, project, agent string, args ...string) ended {
	t.Helper()
	return starts(t, project, clone(t, "scripts", "ralph.sh"), append([]string{"--agent", agent, tips}, args...)...)
}

const (
	importedAll = tips + ": 3 attempts added from the commits on feature/x\n" +
		"  T01 2-test, attempt 1: red_valid\n" +
		"  T01 3-build, attempt 1: accepted\n" +
		"  FIX-001 6-fix-execution, attempt 1: accepted\n" +
		"Git does not say how long they took, which agent it was, what they cost, or which sessions committed nothing.\n"
	importedNothing = tips + ": nothing to add, the database has every session that feature/x shows\n"
)

// expectNothingNew imports again, which must change nothing.
func expectNothingNew(t *testing.T, project, program string) {
	t.Helper()
	before := records(t, project)
	expect(t, "what another import prints", succeeds(t, project, program, "import", tips), importedNothing)
	expect(t, "the database after another import", records(t, project), before)
}

func TestImportAfterALoopWithoutSpl(t *testing.T) {
	program := build(t)
	project, patches, agent := fixture(t, nil, "")
	start := git(t, "-C", project, "rev-parse", "HEAD")
	if got := ralph(t, project, agent, "--", patches); got.code != 0 {
		t.Fatalf("the loop ends with %d\n%s", got.code, got.stdout)
	}
	begin := time.Now()

	expect(t, "what it prints", succeeds(t, project, program, "import", tips), importedAll)

	run := onlyRecord(t, project)
	expect(t, "the attempts", run.summary(), allDone)
	expect(t, "the events", run.events, []store.Event(nil))
	if run.StartedAt.Before(begin) || run.EndedAt == nil || run.EndedAt.Before(run.StartedAt) {
		t.Errorf("the run is from %v to %v", run.StartedAt, run.EndedAt)
	}
	expect(t, "the run", run.Run, store.Run{ID: run.ID, Kind: store.Import, Feature: tips, Branch: "feature/x", Worktree: project,
		StartSHA: start, EndSHA: new(git(t, "-C", project, "rev-parse", "HEAD")), StartedAt: run.StartedAt, EndedAt: run.EndedAt})
	commits := strings.Fields(start + "\n" + git(t, "-C", project, "rev-list", "--reverse", start+"..HEAD"))
	ends := []int{0, 1, 2, 4} // the fix has two commits
	for i, attempt := range run.attempts {
		first := commits[ends[i]+1]
		at, err := time.Parse(time.RFC3339, git(t, "-C", project, "log", "-1", "--format=%aI", first))
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "an attempt", attempt, store.Attempt{ID: attempt.ID, RunID: run.ID, Task: attempt.Task, Stage: attempt.Stage, Number: 1,
			Risk: new("Low"), BeforeSHA: commits[ends[i]], AfterSHA: &commits[ends[i+1]], StartedAt: at.UTC(), Outcome: attempt.Outcome})
	}
	expectNothingNew(t, project, program)
	expect(t, "the export", attemptsIn(t, succeeds(t, project, program, "metrics", "--export", "json")),
		"T01 2-test red_valid\nT01 3-build accepted\nFIX-001 6-fix-execution accepted")
}

func TestImportOfAHistoryThatIsPartlyRecorded(t *testing.T) {
	program := build(t)
	const crash = `[[ $PL_STAGE != 3-build || -e .git/fixed ]] || { touch .git/fixed; exit 3; }; `
	for name, test := range map[string]struct {
		script string
		loops  func(t *testing.T, project, agent string)
		want   []string // the attempts of each run
	}{
		"the end": {script: "work", want: []string{built, "FIX-001 6-fix-execution 1 accepted"},
			loops: func(t *testing.T, project, agent string) {
				starts(t, project, program, "loop", "--agent", agent, tips, "1")
				ralph(t, project, agent)
			}},
		"the start, which comes later": {script: "work", want: []string{"FIX-001 6-fix-execution 1 accepted", built},
			loops: func(t *testing.T, project, agent string) {
				ralph(t, project, agent, "1")
				starts(t, project, program, "loop", "--agent", agent, tips)
			}},
		"an import before the last loop": {script: "work", want: []string{built, "FIX-001 6-fix-execution 1 accepted"},
			loops: func(t *testing.T, project, agent string) {
				ralph(t, project, agent, "1")
				succeeds(t, project, program, "import", tips)
				starts(t, project, program, "loop", "--agent", agent, tips)
			}},
		// The one of spl committed nothing, so what is there is from the other loop.
		"a second session that starts where a failed one did": {script: crash + "work",
			want: []string{redValid + "\nT01 3-build 1 failed: the session failed (exit 3)", "T01 3-build 2 accepted"},
			loops: func(t *testing.T, project, agent string) {
				starts(t, project, program, "loop", "--agent", agent, tips)
				ralph(t, project, agent, "1")
			}},
		// Two sessions of a stage without a commit of a person in between. Only the database can tell them apart.
		// Commits of the same second with the same message would look like copies of one, so the second session waits.
		"a session on top of another one": {script: `[[ $PL_STAGE != 3-build || -e .git/fixed ]] || { touch .git/fixed; echo a >a; commit build; exit; }
			[[ $PL_STAGE != 3-build ]] || sleep 1; work`,
			want: []string{redValid + "\nT01 3-build 1 failed: not marked as completed", "T01 3-build 2 accepted"},
			loops: func(t *testing.T, project, agent string) {
				starts(t, project, program, "loop", "--agent", agent, tips)
				ralph(t, project, agent, "1")
			}},
	} {
		project, agent := quick(t), player(t, test.script)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.loops(t, project, agent)

			stdout, stderr, code := runIn(t, project, program, "", "import", tips)

			if code != 0 || stderr != "" {
				t.Fatalf("it prints %q and %q, and ends with %d", stdout, stderr, code)
			}
			var got []string
			for _, run := range records(t, project) {
				got = append(got, run.summary())
			}
			expect(t, "the runs", got, test.want)
			expectNothingNew(t, project, program)
		})
	}
}

// Once the branch is merged, no later run finds what a person decided after the last one.
func TestImportRecordsTheDecisionsOfAPerson(t *testing.T) {
	program := build(t)
	project, agent := quick(t), player(t, "work")
	starts(t, project, program, "loop", "--agent", agent, tips, "1")
	deferred := changes(t, project, reviewFile, "Decision: APPROVED", "Decision: DEFERRED", "not now")
	first := deferred + " has no trailer of a session and sets " + reviewFile + ":29 R-001 DEFERRED"

	expect(t, "what it prints", succeeds(t, project, program, "import", tips),
		tips+": no session to add, the database has every one that feature/x shows\n"+
			"1 decision of a person added from the commits on feature/x\n  "+first+"\n")

	want := []string{"decision explicit: " + first}
	expect(t, "the interventions", interventions(t, project), want)
	expectNothingNew(t, project, program)
	starts(t, project, program, "loop", "--agent", agent, tips)
	expect(t, "the interventions after another run", interventions(t, project), want)

	changes(t, project, planFile, "APPROVED", "PROPOSED", "think again")
	approved := changes(t, project, planFile, "PROPOSED", "APPROVED", "yes")
	ralph(t, project, agent)
	again := changes(t, project, reviewFile, "Decision: DEFERRED", "Decision: APPROVED", "do it")
	const sets = " has no trailer of a session and sets "
	got := succeeds(t, project, program, "import", tips)
	if end := "2 decisions of a person added from the commits on feature/x\n  " + approved + sets + planFile + ":3 Status APPROVED\n  " +
		again + sets + reviewFile + ":29 R-001 APPROVED\n"; !strings.HasSuffix(got, end) {
		t.Errorf("it prints\n%s\nwant at the end\n%s", got, end)
	}
	expectNothingNew(t, project, program)
}

// Git shows what a session committed, but not that the loop refused it. The state file of the loop does.
func TestImportDoesNotAcceptWhatTheLoopRefused(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ $PL_STAGE != 3-build ]] || { code build; git rm -q src/T01; git commit -q --amend --no-edit; exit 0; }; work`)
	if got := ralph(t, project, agent); got.code != 1 {
		t.Fatalf("the loop ends with %d\n%s", got.code, got.stdout)
	}
	succeeds(t, project, program, "import", tips)
	expect(t, "the attempts", onlyRecord(t, project).summary(), redValid+"\nT01 3-build 1 unknown")
}

func TestImportsAtTheSameTimeAddEverythingOnce(t *testing.T) {
	program := build(t)
	project := quick(t)
	ralph(t, project, player(t, "work"))
	const programs = 8
	var group sync.WaitGroup
	for range programs {
		group.Go(func() {
			cmd := exec.Command(program, "import", tips)
			cmd.Dir = project
			if out, err := cmd.CombinedOutput(); err != nil || string(out) != importedAll && string(out) != importedNothing {
				t.Errorf("an import: %v\n%s", err, out)
			}
		})
	}
	group.Wait()
	expect(t, "the attempts", onlyRecord(t, project).summary(), allDone)
}

// The session of a loop that still runs can commit more, which would be a second attempt in the next import.
func TestImportWaitsForTheEndOfALoop(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `work; touch .git/there; while [[ ! -e .git/go ]]; do sleep 0.05; done`)
	done := make(chan ended, 1)
	go func() { done <- ralph(t, project, agent, "1") }()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(project, ".git", "there")); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the session does not start")
		}
	}
	stdout, stderr, code := runIn(t, project, program, "", "import", tips)
	write(t, project, ".git/go", "")
	<-done
	if code != 1 || stdout != "" || !strings.Contains(stderr, "still running") {
		t.Errorf("exit code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	expect(t, "the runs", records(t, project), []record(nil))
	succeeds(t, project, program, "import", tips)
	expect(t, "the attempts after it", onlyRecord(t, project).summary(), built)
}

func TestImportSaysWhatIsWrong(t *testing.T) {
	program := build(t)
	project := quick(t)
	for _, test := range []struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		{args: nil, code: 2, stderr: "usage: spl version"},
		{args: []string{tips, tips}, code: 2, stderr: "spl import <feature-dir>"},
		{args: []string{"--all"}, code: 2, stderr: "spl import <feature-dir>"},
		{args: []string{"docs/typo"}, code: 1, stderr: "there is no directory docs/typo"},
		{args: []string{tips}, stdout: tips + ": no session to add. No commit on feature/x that is not in main has a trailer of this feature\n"},
		{args: []string{filepath.Join(project, tips)}, stdout: tips + ": no session to add. No commit on feature/x that is not in main has a trailer of this feature\n"},
	} {
		stdout, stderr, code := runIn(t, project, program, "", append([]string{"import"}, test.args...)...)
		if code != test.code || stdout != test.stdout || !strings.Contains(stderr, test.stderr) || (stderr == "") != (test.stderr == "") {
			t.Errorf("import %q: exit code %d, stdout %q, stderr %q", test.args, code, stdout, stderr)
		}
	}
	gitIn(t, project, "switch", "-q", "main")
	expect(t, "in the base branch", succeeds(t, project, program, "import", tips),
		tips+": no session to add. Commits in main do not count: switch to the branch of the feature\n")
	expect(t, "the runs", records(t, project), []record(nil))
}
