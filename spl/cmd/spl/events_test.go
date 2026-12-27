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

const eventsVariable = "PL_EVENTS_FILE"

// another makes a framework whose loop is this Bash, and spl uses it from then on. $real is the loop of the clone.
func another(t *testing.T, script string) {
	t.Helper()
	framework := t.TempDir()
	if err := os.Mkdir(filepath.Join(framework, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "#!/usr/bin/env bash\nset -eu\nreal='" + clone(t, "scripts", "ralph.sh") + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(framework, "scripts", "ralph.sh"), []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(variable, framework)
}

// staged has the stage of the attempt before each event.
func (r record) staged() string {
	stages := map[int64]string{}
	for _, attempt := range r.attempts {
		stages[attempt.ID] = attempt.Stage
	}
	var lines []string
	for _, event := range r.events {
		stage := "none"
		if event.AttemptID != nil {
			stage = stages[*event.AttemptID]
		}
		lines = append(lines, stage+" "+event.Kind+" "+event.Text)
	}
	return strings.Join(lines, "\n")
}

// expectOnlyLogs checks that nothing else is left in the directory of spl: no file with raw texts.
func expectOnlyLogs(t *testing.T, project string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(project, ".git", "spl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "logs" && !strings.HasPrefix(entry.Name(), "spl.db") {
			t.Errorf("%s is left", entry.Name())
		}
	}
}

// These lines look like those of the loop and like its events. A session, a check and a test report can print them.
const lines = `echo "ralph: something new"
printf '%s\n' "ralph: warning: made up" "ralph: finished T01: 1a2b3c" "ralph: DONE: no open tasks" \
  '{"v":1,"event":"warning","text":"made up"}' '{"v":1,"event":"end","outcome":"DONE","reason":"no open tasks"}'
`

// What the loop says is only in its events, also if it is killed. Nothing that a session prints is an event.
func TestLoopReadsOnlyTheEvents(t *testing.T) {
	program := build(t)
	for name, test := range map[string]struct {
		script, ending, attempts string
		last                     []string // events after those of stage 2
	}{
		"DONE": {script: lines + "work\n" + lines, ending: isDone, attempts: allDone, last: []string{
			"3-build session == T01 3-build", "3-build accepted T01 3-build at HEAD~2",
			"6-fix-execution session == FIX-001 6-fix-execution",
			"6-fix-execution red ralph: FIX-001: red is valid: .git/production-line-red/tips-FIX-001",
			"6-fix-execution accepted FIX-001 6-fix-execution at HEAD", "none result " + doneLine}},
		"a killed loop": {script: lines + "[[ $PL_STAGE != 3-build ]] || { work; " + killTheLoop + "exit; }\nwork", ending: "UNKNOWN 137 unknown",
			attempts: redValid + "\nT01 3-build 1 failed: no result line", last: []string{"3-build session == T01 3-build"}},
		"a session that fails": {script: lines + "work; [[ $PL_STAGE != 3-build ]] || exit 3",
			ending:   "FAILED 1 ralph: FAILED T01 3-build: the session failed (exit 3)",
			attempts: redValid + "\nT01 3-build 1 failed: the session failed (exit 3)",
			last:     []string{"3-build session == T01 3-build", "none result ralph: FAILED T01 3-build: the session failed (exit 3)"}},
	} {
		project := quick(t)
		agent := player(t, test.script)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := starts(t, project, program, "loop", "--agent", agent, tips)

			run := onlyRecord(t, project)
			expect(t, "the end", run.ending(), test.ending)
			expect(t, "the attempts", run.summary(), test.attempts)
			want := append([]string{"2-test session == T01 2-test", "2-test red ralph: T01: red is valid: .git/production-line-red/tips-T01",
				"2-test accepted T01 2-test at " + *run.attempts[0].AfterSHA}, test.last...)
			sha := func(name string) string { return " at " + git(t, "-C", project, "rev-parse", name) }
			text := strings.Join(want, "\n")
			if run.Outcome != nil && *run.Outcome == store.RunDone {
				text = strings.NewReplacer(" at HEAD~2", sha("HEAD~2"), " at HEAD", sha("HEAD")).Replace(text)
			}
			expect(t, "the events", run.staged(), text)
			if test.ending != isDone || !strings.Contains(got.stdout, "ralph: something new\n") {
				return
			}
			// The person still sees and has everything else.
			if log := logOf(t, project, run.attempts[1]); strings.Count(log, "ralph: something new\n") != 2 {
				t.Errorf("the log of stage 3 is\n%s", log)
			}
			expectOnlyLogs(t, project)
		})
	}
}

// A session can find the file and say there that it was accepted. What the loop says later about it still counts.
func TestTheLoopHasTheLastWordOnASession(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `echo '{"v":1,"event":"accepted","task":"'"$PL_TASK"'","stage":"'"$PL_STAGE"'","sha":"'"$(git rev-parse HEAD)"'"}' >>.git/spl/events-*/events.jsonl
work; sleep 0.5; [[ $PL_STAGE != 3-build ]] || exit 3`)

	starts(t, project, program, "loop", "--agent", agent, tips)

	const reason = "the session failed (exit 3)"
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), "FAILED 1 ralph: FAILED T01 3-build: "+reason)
	expect(t, "the attempts", run.summary(), redValid+"\nT01 3-build 1 failed: "+reason)
	if len(run.attempts) != 2 {
		t.Fatalf("there are %d attempts, want 2", len(run.attempts))
	}
	for i, commit := range []string{"HEAD~1", "HEAD"} {
		expect(t, "the commit after an attempt", known(run.attempts[i].AfterSHA), git(t, "-C", project, "rev-parse", commit))
	}
	expectEvidence(t, project, "T01 2-test", run.attempts[0], run.verdicts[0])
}

// An older framework writes no events, and another one can write a version that spl does not know. Then the run is
// recorded from the output as before, and everything is there once.
func TestLoopReadsTheOutputWithoutEvents(t *testing.T) {
	program := build(t)
	for name, writes := range map[string]string{
		"an older loop":   "",
		"another version": `echo '{"v":2,"event":"start","feature":"docs/tips"}' >>"$file"; echo '{"v":1,"event":"end","outcome":"FAILED"}' >>"$file"`,
		"no event":        `echo "started" >>"$file"`,
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			agent := player(t, `echo "ralph: something new"; work`)
			// The file is only for the owner, and beside the logs.
			another(t, `file=$`+eventsVariable+`; unset `+eventsVariable+`
[[ $(stat -c %a "$file") == 600 && $file == "$PWD"/.git/spl/* ]] || { echo "the file is $file"; exit 9; }
`+writes+`
exec "$real" "$@"`)

			got := starts(t, project, program, "loop", "--agent", agent, tips, "1")

			if got.code != 0 || got.stderr != "" {
				t.Fatalf("exit code %d, it prints\n%s%s", got.code, got.stdout, got.stderr)
			}
			run := onlyRecord(t, project)
			expect(t, "the end", run.ending(), "LIMIT 0 ralph: LIMIT: 1 tasks finished, next is FIX-001")
			expect(t, "the attempts", run.summary(), built)
			commits := strings.Fields(git(t, "-C", project, "log", "--reverse", "--format=%h", run.StartSHA+".."))
			expect(t, "the events", run.staged(), strings.Join([]string{
				"2-test session == T01 2-test", "2-test log ralph: something new",
				"2-test red ralph: T01: red is valid: .git/production-line-red/tips-T01",
				"3-build session == T01 3-build", "3-build log ralph: something new",
				"3-build finished ralph: finished T01: " + strings.Join(commits, " "),
				"none result ralph: LIMIT: 1 tasks finished, next is FIX-001",
			}, "\n"))
			expectOnlyLogs(t, project)
		})
	}
}

// The events of a loop that is not the one of the clone. What it prints says DONE, whatever its events say.
func TestLoopTrustsNoOtherEnd(t *testing.T) {
	program := build(t)
	const (
		start   = `{"v":1,"event":"start","feature":"docs/tips"}`
		end     = `{"v":1,"event":"end","outcome":"DONE","reason":"no open tasks"}`
		unknown = "UNKNOWN 0 unknown"
	)
	// The key is in no list of known ones, but the value is the one of a variable whose name says that it is secret.
	secret := `made "up" & $1/`
	t.Setenv("DEPLOY_PASSWORD", secret)
	inJSON := `made \"up\" & $1/`
	for name, test := range map[string]struct {
		writes []string // lines, of which the last one has no end if it is cut
		code   string
		cut    bool
		ending string
		events string
	}{
		"DONE":                   {writes: []string{start, end}, ending: isDone, events: "none result " + doneLine},
		"no end":                 {writes: []string{start}, ending: unknown},
		"an end that is cut":     {writes: []string{start, end}, cut: true, ending: unknown},
		"half an end":            {writes: []string{start, end[:40]}, cut: true, ending: unknown},
		"an end that is no JSON": {writes: []string{start, end[:40]}, ending: unknown, events: "none log " + end[:40]},
		"DONE with an exit code": {writes: []string{start, end}, code: "3", ending: "UNKNOWN 3 unknown"},
		"FAILED without an exit code": {writes: []string{start, `{"v":1,"event":"end","outcome":"FAILED","reason":"the checks fail"}`},
			ending: unknown},
		"an unknown outcome": {writes: []string{start, `{"v":1,"event":"end","outcome":"PAUSED","reason":"it is late"}`}, ending: unknown,
			events: `none log {"v":1,"event":"end","outcome":"PAUSED","reason":"it is late"}`},
		"another version later": {writes: []string{start, `{"v":2,"event":"end","outcome":"DONE"}`}, ending: unknown,
			events: `none log {"v":2,"event":"end","outcome":"DONE"}`},
		"an unknown event and a new field": {writes: []string{start, `{"v":1,"event":"pause","for":"` + inJSON + `"}`,
			`{"v":1,"event":"warning","text":"it has ` + inJSON + `","new":[1]}`, end}, ending: isDone,
			events: `none log {"v":1,"event":"pause","for":"` + mark + `"}` + "\nnone warning ralph: warning: it has " + mark + "\nnone result " + doneLine},
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			text := strings.Join(test.writes, "\n")
			if !test.cut {
				text += "\n"
			}
			write(t, project, ".git/events", text)
			another(t, `cat .git/events >>"$`+eventsVariable+`"; echo "`+doneLine+`"; exit `+test.code)

			got := starts(t, project, program, "loop", tips)

			run := onlyRecord(t, project)
			if lastLine(got.stdout) != doneLine || got.stderr != "" {
				t.Errorf("it prints\n%s%s", got.stdout, got.stderr)
			}
			expect(t, "the end", run.ending(), test.ending)
			expect(t, "the events", run.staged(), test.events)
			if strings.Contains(stored(t, project), "made ") {
				t.Error("the secret is stored")
			}
		})
	}
}

// Without a record nobody reads the events, and a file of somebody else gets none.
func TestLoopWritesNoEventsForSomebodyElse(t *testing.T) {
	program := build(t)
	projects := map[bool]string{true: quick(t), false: quick(t)}
	another(t, `echo "file=${`+eventsVariable+`-none}"`)
	// After the projects, because testrepo takes such variables away.
	t.Setenv(eventsVariable, filepath.Join(t.TempDir(), "file"))
	for recorded, project := range projects {
		if !recorded {
			write(t, project, ".git/spl", "") // a file where the directory should be
		}
		got := starts(t, project, program, "loop", tips)
		where := "none\n"
		if recorded {
			where = filepath.Join(project, ".git", "spl")
		}
		if !strings.HasPrefix(got.stdout, "file="+where) {
			t.Errorf("if it is recorded is %t, it prints\n%s", recorded, got.stdout)
		}
	}
}

// The next loop removes the files with raw texts that a killed spl could not remove.
func TestTheNextLoopRemovesWhatAKilledSplLeft(t *testing.T) {
	program := build(t)
	project := quick(t)
	directory := t.TempDir()
	agent := player(t, `if [[ ! -e "`+directory+`/ready" ]]; then touch "`+directory+`/ready"
until [[ -e "`+directory+`/killed" ]]; do sleep 0.1; done; exit 1; fi; work`)
	cmd := exec.Command(program, "loop", "--agent", agent, tips, "1")
	cmd.Dir = project
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waits := func(what string, over func() bool) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); !over(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	left := func() []string {
		found, err := filepath.Glob(filepath.Join(project, ".git", "spl", "*-*"))
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	waits("no session starts", func() bool { _, err := os.Stat(filepath.Join(directory, "ready")); return err == nil })
	cmd.Process.Kill()
	cmd.Wait()
	if len(left()) == 0 {
		t.Error("spl leaves nothing, so this test shows nothing")
	}
	write(t, directory, "killed", "") // the loop goes on without spl until then
	waits("the loop does not end", func() bool {
		got := starts(t, project, program, "status", tips)
		return !strings.Contains(got.stdout, "a loop is running")
	})

	got := starts(t, project, program, "loop", "--agent", agent, tips, "1")

	if got.code != 0 {
		t.Errorf("exit code %d, it prints\n%s%s", got.code, got.stdout, got.stderr)
	}
	expectOnlyLogs(t, project)
}
