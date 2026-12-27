package main_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite" // to lock the database without spl

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// The cases of a table run at the same time, because the loop takes seconds. testrepo changes the
// environment, so the repositories are made one after the other in the test itself.

// clone is a path in the clone that has these tests.
func clone(t *testing.T, path ...string) string {
	t.Helper()
	found, err := filepath.Abs(filepath.Join(append([]string{"../../.."}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%+v\nwant:\n%+v", name, got, want)
	}
}

// ended is what a program printed, and its exit code as a shell shows it.
type ended struct {
	stdout, stderr string
	code           int
}

// starts runs a program that hangs at most for a minute.
func starts(t *testing.T, project, program string, args ...string) ended {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = project
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil || err != nil && cmd.ProcessState == nil {
		t.Fatalf("%s %q: %v, %v\n%s%s", program, args, err, ctx.Err(), stdout.String(), stderr.String())
	}
	return ended{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return lines[len(lines)-1]
}

// record is what the database has about a run.
type record struct {
	store.Run
	attempts []store.Attempt
	events   []store.Event
	verdicts []*store.RedVerdict // one for each attempt
}

func records(t *testing.T, project string) []record {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runs, err := db.Runs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var found []record
	for _, run := range runs {
		one := record{Run: run}
		if one.attempts, err = db.Attempts(t.Context(), run.ID); err != nil {
			t.Fatal(err)
		}
		if one.events, err = db.Events(t.Context(), run.ID); err != nil {
			t.Fatal(err)
		}
		for _, attempt := range one.attempts {
			verdict, err := db.RedVerdict(t.Context(), attempt.ID)
			if err != nil {
				t.Fatal(err)
			}
			one.verdicts = append(one.verdicts, verdict)
		}
		found = append(found, one)
	}
	return found
}

// onlyRecord is the record of a project whose loop ran once.
func onlyRecord(t *testing.T, project string) record {
	t.Helper()
	found := records(t, project)
	if len(found) != 1 {
		t.Fatalf("there are %d runs, want 1", len(found))
	}
	return found[0]
}

func known[T any](value *T) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprint(*value)
}

// ending is how a run ended: the outcome, the exit code and the last line.
func (r record) ending() string {
	return known(r.Outcome) + " " + known(r.ExitCode) + " " + known(r.ResultLine)
}

// summary has a line for each attempt: the task, the stage, the number, the outcome and the reason.
func (r record) summary() string {
	var lines []string
	for _, a := range r.attempts {
		line := fmt.Sprintf("%s %s %d %s", known(a.Task), a.Stage, a.Number, known(a.Outcome))
		if a.Reason != nil {
			line += ": " + *a.Reason
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// kinds has the kind and the text of each event.
func (r record) kinds() string {
	var lines []string
	for _, event := range r.events {
		lines = append(lines, event.Kind+" "+event.Text)
	}
	return strings.Join(lines, "\n")
}

const (
	redValid = "T01 2-test 1 red_valid"
	built    = redValid + "\nT01 3-build 1 accepted"
	allDone  = built + "\nFIX-001 6-fix-execution 1 accepted"
	doneLine = "ralph: DONE: no open tasks"
	isDone   = "DONE 0 " + doneLine
)

// killTheLoop is Bash for an agent: its parent is timeout, which the loop started.
const killTheLoop = `kill -9 "$(ps -o ppid= -p $PPID | tr -d ' ')"` + "\n"

// fixture is the Go project, its patches, and an adapter that runs this Bash and then plays the agent.
func fixture(t *testing.T, change func(patches string), before string) (project, patches, agent string) {
	t.Helper()
	fixtures := clone(t, "tests", "fixtures")
	project, patches, agent = testrepo.New(t, "go"), t.TempDir(), filepath.Join(t.TempDir(), "agent.sh")
	if err := os.CopyFS(patches, os.DirFS(filepath.Join(fixtures, "go", "patches"))); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(patches)
	}
	script := "#!/usr/bin/env bash\n" + before + `exec "` + filepath.Join(fixtures, "agent.sh") + `" "$@"` + "\n"
	if err := os.WriteFile(agent, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return project, patches, agent
}

// The six ends that the plan names, with the real check of the Go fixture.
func TestLoopRecordsHowARunEnds(t *testing.T) {
	program := build(t)
	const more = "diff --git a/more_test.go b/more_test.go\nnew file mode 100644\n--- /dev/null\n+++ b/more_test.go\n" +
		"@@ -0,0 +1,5 @@\n+package bill\n+\n+import \"testing\"\n+\n+func TestMore(t *testing.T) { Split(900, 3) }\n"
	for name, test := range map[string]struct {
		change      func(patches string)
		before      string   // Bash that the agent runs first
		args        []string // before the patches
		code        int
		ending      string // from known values
		attempts    string
		resultStart string // of the last line, if only its start is known
	}{
		"DONE":  {args: []string{tips}, ending: isDone, attempts: allDone},
		"LIMIT": {args: []string{tips, "1"}, ending: "LIMIT 0 ralph: LIMIT: 1 tasks finished, next is FIX-001", attempts: built},
		"FAILED after a missing build": {args: []string{tips}, code: 1,
			change:   func(patches string) { os.Remove(filepath.Join(patches, "T01-build.patch")) },
			ending:   "FAILED 1 ralph: FAILED T01 3-build: the checks fail",
			attempts: redValid + "\nT01 3-build 1 failed: the checks fail"},
		"a rejected Red": {args: []string{tips}, code: 1,
			change: func(patches string) {
				write(t, patches, "T01-test.patch", read(t, filepath.Join(patches, "T01-test.patch"))+more)
			},
			resultStart: "FAILED 1 ralph: FAILED T01 2-test: red is not valid: "},
		"a usage error": {args: []string{"docs/typo"}, code: 1,
			ending: "USAGE 1 ralph: there is no directory docs/typo (path from the root of the repository)"},
		"a killed loop": {args: []string{tips}, code: 137,
			before:   "[[ $PL_STAGE != 3-build ]] || { " + killTheLoop + "exit; }\n",
			ending:   "UNKNOWN 137 unknown",
			attempts: redValid + "\nT01 3-build 1 failed: no result line"},
	} {
		project, patches, agent := fixture(t, test.change, test.before)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := git(t, "-C", project, "rev-parse", "HEAD")
			args := append(append([]string{"loop", "--agent", agent}, test.args...), "--", patches)
			begin := time.Now()

			got := starts(t, project, program, args...)

			run := onlyRecord(t, project)
			if got.code != test.code || (got.stderr != "") != strings.HasPrefix(test.ending, "USAGE") {
				t.Errorf("exit code %d, want %d. It prints\n%s\non stderr\n%s", got.code, test.code, got.stdout, got.stderr)
			}
			if test.resultStart != "" {
				expectRejected(t, run, test.resultStart)
			} else {
				expect(t, "the end", run.ending(), test.ending)
				expect(t, "the attempts", run.summary(), test.attempts)
			}
			if run.ResultLine != nil && !strings.Contains(got.stdout+got.stderr, *run.ResultLine+"\n") {
				t.Errorf("the line %s is not in the output\n%s", *run.ResultLine, got.stdout)
			}

			expectRun(t, project, run, begin, store.Run{Feature: test.args[0], StartSHA: start, Adapter: new(agent)}, args[1:])
			expectChain(t, project, run)
		})
	}
}

// expectRun checks what every run has. The times and the end have checks of their own.
func expectRun(t *testing.T, project string, run record, begin time.Time, want store.Run, args []string) {
	t.Helper()
	typed, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	want.ID, want.Kind, want.Branch, want.Worktree, want.Args = run.ID, store.Loop, "feature/x", project, new(string(typed))
	want.EndSHA, want.FrameworkSHA = new(git(t, "-C", project, "rev-parse", "HEAD")), new(git(t, "rev-parse", "HEAD"))
	want.StartedAt, want.EndedAt = run.StartedAt, run.EndedAt
	want.Outcome, want.ResultLine, want.ExitCode = run.Outcome, run.ResultLine, run.ExitCode
	expect(t, "the run", run.Run, want)
	if run.EndedAt == nil || run.StartedAt.Before(begin) || run.EndedAt.Before(run.StartedAt) || run.EndedAt.After(time.Now()) {
		t.Errorf("the run is from %v to %v, and it began after %v", run.StartedAt, run.EndedAt, begin)
	}
}

func expectRejected(t *testing.T, run record, start string) {
	t.Helper()
	if !strings.HasPrefix(run.ending(), start) || !strings.Contains(run.ending(), "TestMore") {
		t.Errorf("the end is %s, want one that starts with %s", run.ending(), start)
	}
	if len(run.attempts) != 1 || known(run.attempts[0].Outcome) != string(store.RedRejected) {
		t.Fatalf("the attempts are\n%s", run.summary())
	}
	reason := strings.TrimPrefix(*run.ResultLine, "ralph: FAILED T01 2-test: ")
	expect(t, "the reason", known(run.attempts[0].Reason), reason)
	verdict := run.verdicts[0]
	if verdict == nil {
		t.Fatal("there is no verdict")
	}
	expect(t, "the verdict", verdict.Valid, false)
	expect(t, "the reasons", known(verdict.Reasons), strings.TrimPrefix(reason, "red is not valid: "))
}

// expectChain checks the commits, the times and the verdicts of the attempts of T01 and FIX-001.
func expectChain(t *testing.T, project string, run record) {
	t.Helper()
	commits := strings.Fields(run.StartSHA + "\n" + git(t, "-C", project, "rev-list", "--reverse", run.StartSHA+"..HEAD"))
	ends := map[string]int{"2-test": 1, "3-build": 2, "6-fix-execution": 4} // the last commit of each stage
	from, earliest := run.StartSHA, run.StartedAt
	for i, attempt := range run.attempts {
		name := *attempt.Task + " " + attempt.Stage
		expect(t, name+": the commit before", attempt.BeforeSHA, from)
		expect(t, name+": the risk", known(attempt.Risk), "Low")
		expect(t, name+": the tool", known(attempt.Tool), "agent")
		expectNothingElse(t, name, attempt)
		if known(attempt.Reason) == "no result line" {
			expect(t, name+": the commit after", known(attempt.AfterSHA), "unknown") // nobody checked what it did
		} else {
			from = commits[ends[attempt.Stage]]
			expect(t, name+": the commit after", known(attempt.AfterSHA), from)
		}
		if attempt.EndedAt == nil || !attempt.EndedAt.After(attempt.StartedAt) || attempt.StartedAt.Before(earliest) ||
			attempt.EndedAt.After(*run.EndedAt) {
			t.Fatalf("%s is from %v to %v", name, attempt.StartedAt, known(attempt.EndedAt))
		}
		earliest = *attempt.EndedAt
		expectEvidence(t, project, name, attempt, run.verdicts[i])
	}
}

// expectNothingElse checks that what nobody said is unknown.
func expectNothingElse(t *testing.T, name string, attempt store.Attempt) {
	t.Helper()
	for _, value := range []any{attempt.Model, attempt.Effort, attempt.RouteRule, attempt.TokensIn, attempt.TokensOut,
		attempt.CostNanoUSD, attempt.CostSource} {
		if !reflect.ValueOf(value).IsNil() {
			t.Errorf("%s: something is known that nobody said: %+v", name, attempt)
		}
	}
}

// expectEvidence compares the copy with the file of the loop. Only stage 3 has no verdict.
func expectEvidence(t *testing.T, project, name string, attempt store.Attempt, verdict *store.RedVerdict) {
	t.Helper()
	if (verdict == nil) != (attempt.Stage == "3-build") {
		t.Errorf("%s has the verdict %+v", name, verdict)
	}
	if verdict != nil {
		file := filepath.Join(project, ".git", "production-line-red", "tips-"+*attempt.Task)
		expect(t, name+": the evidence", verdict.Evidence, read(t, file))
	}
}

// quick is the Go fixture with a check and a report that need no Go. A file in tests/ is a test, which
// passes if it is empty or if src/ has a file with its name.
func quick(t *testing.T, settings ...string) string {
	t.Helper()
	project := testrepo.New(t, "go")
	const run = "for t in tests/*; do\n  [[ ! -s $t || -f src/${t##*/} ]] && result=passed || result=failed\n"
	const home = ".production-line/"
	write(t, project, home+"check.sh", "#!/usr/bin/env bash\n"+run+"  [[ $result == passed ]] || exit 1\ndone\n")
	write(t, project, home+"test-report.sh", "#!/usr/bin/env bash\n{\n"+run+
		"  printf '%s\\t%s\\n' \"$result\" \"$t\"\ndone\necho complete; } >\"$PL_TEST_REPORT\"\n")
	if err := os.Mkdir(filepath.Join(project, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, project, "tests/start", "")
	write(t, project, "gate.txt", "") // the other gates are Sources too
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "quick checks")

	text := read(t, filepath.Join(project, home, "PROJECT.md"))
	before := git(t, "-C", project, "rev-parse", "main^")
	text = strings.NewReplacer("- Test paths: *_test.go", strings.Join(append([]string{"- Test paths: tests/"}, settings...), "\n- "),
		"- Gate paths: go.mod", "- Gate paths: gate.txt",
		"- Discovered at: "+before, "- Discovered at: "+git(t, "-C", project, "rev-parse", "HEAD")).Replace(text)
	write(t, project, home+"PROJECT.md", text)
	gitIn(t, project, "commit", "-qam", "describe it")
	return project
}

// player writes an adapter that runs this Bash, where work does what the stage has to do.
func player(t *testing.T, script string) string {
	t.Helper()
	agent := filepath.Join(t.TempDir(), "agent.sh")
	text := `#!/usr/bin/env bash
set -euo pipefail
cat >/dev/null
commit() { git add -A; git commit -qm "$1" -m "Production-Line: tips/$PL_TASK $1"; }
tests() { echo one >"tests/$PL_TASK"; commit test; }
code() { mkdir -p src; touch "src/$PL_TASK"; sed -i "s/^- \[ \] $PL_TASK /- [x] $PL_TASK /" ` + tips + `/TASKS.md; commit "$1"; }
work() {
  case $PL_STAGE in
    2-test) tests ;;
    3-build) code build ;;
    6-fix-execution) tests; code fix ;;
  esac
}
` + script + "\n"
	if err := os.WriteFile(agent, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	return agent
}

// Whatever happens, a person sees the same as without spl.
func TestLoopIsTheSameAsWithoutSpl(t *testing.T) {
	program := build(t)
	// The commits have the same SHA in both repositories if they are made at the same time.
	project := quick(t)
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-26T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-26T00:00:00Z")
	// Without it, Git says something else outside a repository if the temporary directory is on a mount of its own.
	t.Setenv("GIT_DISCOVERY_ACROSS_FILESYSTEM", "1")
	for name, test := range map[string]struct {
		agent   string
		args    []string
		prepare func(project string)
		last    string // the start of the last line, on stdout or stderr
	}{
		"DONE": {agent: `echo "$PL_STAGE $*"; echo "on stderr" >&2; printf 'a\r\x1b[31mb\xff\x00'; work; printf 'no end'`,
			args: []string{tips, "9", "--", "a b", "", "--x"}, last: doneLine},
		"a session that fails":        {agent: `work; exit 3`, args: []string{tips}, last: "ralph: FAILED T01 2-test: the session failed (exit 3)"},
		"a maximum that is no number": {agent: `work`, args: []string{tips, "x"}, last: "usage: "},
		"an unknown option":           {agent: `work`, args: []string{"--typo"}, last: "usage: "},
		"no arguments":                {agent: `work`, last: "usage: "},
		"the root as the feature":     {agent: `work`, args: []string{"."}, last: "usage: "},
		"a loop that is killed":       {agent: killTheLoop, args: []string{tips}, last: "== T01 2-test"},
		"uncommitted changes": {agent: `work`, args: []string{tips}, last: "ralph: FAILED before the first session: uncommitted",
			prepare: func(project string) { write(t, project, "go.mod", "") }},
		"a subdirectory": {agent: `work`, args: []string{tips, "1"}, last: "ralph: LIMIT"},
		"no commit": {agent: `work`, args: []string{tips}, last: "usage: ",
			prepare: func(project string) { gitIn(t, project, "switch", "-q", "--orphan", "empty") }},
		"no repository": {agent: `work`, args: []string{tips}, last: "fatal: not a git repository",
			prepare: func(project string) {
				if err := os.RemoveAll(filepath.Join(project, ".git")); err != nil {
					t.Fatal(err)
				}
			}},
	} {
		agent := player(t, test.agent)
		var directories []string
		for range 2 {
			directory := filepath.Join(t.TempDir(), "project")
			if err := os.CopyFS(directory, os.DirFS(project)); err != nil {
				t.Fatal(err)
			}
			if test.prepare != nil {
				test.prepare(directory)
			}
			if name == "a subdirectory" {
				directory = filepath.Join(directory, ".production-line")
			}
			directories = append(directories, directory)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"--agent", agent}, test.args...)
			want := starts(t, directories[0], clone(t, "scripts", "ralph.sh"), args...)
			if want.code == -1 {
				want.code = 137 // as a shell shows it
			}
			if last := lastLine(want.stdout + want.stderr); !strings.HasPrefix(last, test.last) {
				t.Fatalf("without spl the last line is %q, want %q", last, test.last)
			}

			got := starts(t, directories[1], program, append([]string{"loop"}, args...)...)

			// Only a run that cannot be recorded has one more line.
			got.stderr, _, _ = strings.Cut(got.stderr, "spl: warning: ")
			expect(t, "what it does", got, want)
		})
	}
}

// The agent waits for the test, which waits for the agent.
func TestLoopPrintsTheOutputAsItComes(t *testing.T) {
	program := build(t)
	project, seen := quick(t), filepath.Join(t.TempDir(), "seen")
	agent := player(t, `printf 'no line yet'; for i in {1..200}; do [[ ! -e `+seen+` ]] || { work; exit; }; sleep 0.1; done`)
	cmd := exec.CommandContext(t.Context(), program, "loop", "--agent", agent, tips, "1")
	cmd.Dir = project
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	all, buffer := "", make([]byte, 4096)
	for err == nil {
		var n int
		n, err = out.Read(buffer)
		all += string(buffer[:n])
		if strings.HasSuffix(all, "no line yet") {
			write(t, filepath.Dir(seen), "seen", "")
		}
	}
	if err := cmd.Wait(); err != nil || !strings.HasPrefix(lastLine(all), "ralph: LIMIT") {
		t.Errorf("%v, it prints\n%s", err, all)
	}
}

// An agent that works on this framework prints lines like those of the loop.
func TestLoopIsNotFooledByASession(t *testing.T) {
	program := build(t)
	project := quick(t)
	const lies = `for task in T01 T02 FIX-001; do
  printf '%s\n' "== $task 2-test" "== $task 3-build" "== $task 6-fix-execution" \
    "ralph: $task: red is valid: .git/production-line-red/tips-$task" "ralph: $task: red is not valid: /etc/passwd" \
    "ralph: finished $task: 1a2b3c" "ralph: FAILED $task $PL_STAGE: interrupted" "ralph: LIMIT: 1 tasks finished"
done
`
	agent := player(t, lies+`work; [[ $PL_STAGE != 6* ]] || rm src/FIX-001; `+lies+`printf 'I read ralph: DONE: no open tasks'`)

	got := starts(t, project, program, "loop", "--agent", agent, tips)

	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), "FAILED 1 "+strings.TrimPrefix(lastLine(got.stdout), "I read ralph: DONE: no open tasks"))
	expect(t, "the attempts", run.summary(), built+"\nFIX-001 6-fix-execution 1 failed: uncommitted changes: src/FIX-001")
	for i, verdict := range run.verdicts {
		if (i == 0) != (verdict != nil && verdict.Valid) || verdict != nil && strings.Contains(verdict.Evidence, "root:") {
			t.Errorf("the verdict of attempt %d is %+v", i+1, verdict)
		}
	}
	for i := range run.attempts[1:] {
		expect(t, "the commit after an attempt", known(run.attempts[i].AfterSHA), run.attempts[i+1].BeforeSHA)
	}
}

func TestLoopRecordsTheLinesOfTheLoop(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `echo "$PL_STAGE has the password hunter2"; echo "ralph: something new"; work`)

	starts(t, project, program, "loop", "--agent", agent, tips, "1")

	run := onlyRecord(t, project)
	ids := map[int64]string{}
	for _, attempt := range run.attempts {
		ids[attempt.ID] = attempt.Stage
	}
	var lines []string
	for _, event := range run.events {
		stage := "none"
		if event.AttemptID != nil {
			stage = ids[*event.AttemptID]
		}
		lines = append(lines, stage+" "+event.Kind+" "+event.Text)
		if event.At.Before(run.StartedAt) || event.At.After(*run.EndedAt) {
			t.Errorf("the event %s is not from the time of the run", event.Text)
		}
	}
	commits := strings.Fields(git(t, "-C", project, "log", "--reverse", "--format=%h", run.StartSHA+".."))
	expect(t, "the events", strings.Join(lines, "\n"), strings.Join([]string{
		"2-test session == T01 2-test", "2-test log ralph: something new",
		"2-test red ralph: T01: red is valid: .git/production-line-red/tips-T01",
		"3-build session == T01 3-build", "3-build log ralph: something new",
		"3-build finished ralph: finished T01: " + strings.Join(commits, " "),
		"none result ralph: LIMIT: 1 tasks finished, next is FIX-001",
	}, "\n"))
}

func TestLoopCountsTheAttempts(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ $PL_STAGE != 3-build || -e .git/fixed ]] || { touch .git/fixed; exit 3; }; work`)
	for range 2 {
		starts(t, project, program, "loop", "--agent", agent, tips, "1")
	}
	found := records(t, project)
	if len(found) != 2 {
		t.Fatalf("there are %d runs, want 2", len(found))
	}
	expect(t, "the first run", found[0].summary(), redValid+"\nT01 3-build 1 failed: the session failed (exit 3)")
	// The loop judges the tests of the first run again, which is no session.
	expect(t, "the second run", found[1].summary(), "T01 3-build 2 accepted")
	if first := found[1].events[0]; first.Kind != "red" || first.AttemptID != nil {
		t.Errorf("the first event of the second run is %+v", first)
	}
}

func TestLoopRecordsWhatTheSessionWasAskedFor(t *testing.T) {
	program := build(t)
	for name, test := range map[string]struct {
		settings      []string
		script        string
		tool          string // the name of the adapter
		args          []string
		attempts      string
		model, effort string
	}{
		"a time limit": {settings: []string{"Stage timeout: 1s"}, script: "sleep 30", tool: "agent",
			attempts: "T01 2-test 1 timeout: the session took longer than 1s", model: "unknown", effort: "unknown"},
		"a model": {script: "work", tool: "claude", args: []string{"--model", "opus", "--effort", "high"},
			attempts: built, model: "opus", effort: "high"},
	} {
		project := quick(t, test.settings...)
		agent := filepath.Join(filepath.Dir(player(t, test.script)), "agent.sh")
		named := filepath.Join(filepath.Dir(agent), test.tool+".sh")
		if err := os.Rename(agent, named); err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			starts(t, project, program, append([]string{"loop", "--agent", named, tips, "1", "--"}, test.args...)...)
			run := onlyRecord(t, project)
			expect(t, "the attempts", run.summary(), test.attempts)
			for _, attempt := range run.attempts {
				expect(t, "the tool", known(attempt.Tool), test.tool)
				expect(t, "the model", known(attempt.Model), test.model)
				expect(t, "the effort", known(attempt.Effort), test.effort)
			}
		})
	}
}

// The name of the feature is the one that Git has, however it was typed.
func TestLoopRecordsAWorktreeAndTheDefaultAdapter(t *testing.T) {
	program := build(t)
	project := quick(t)
	worktree := filepath.Join(t.TempDir(), "other")
	gitIn(t, project, "worktree", "add", "-q", "-b", "other", worktree)
	agent := player(t, "work")
	t.Setenv("PRODUCTION_LINE_AGENT", agent)

	starts(t, worktree, program, "loop", filepath.Join(worktree, tips)+"/", "1")

	run := onlyRecord(t, project)
	expect(t, "the run", []string{run.Feature, run.Branch, run.Worktree, known(run.Adapter)}, []string{tips, "other", worktree, agent})
	expect(t, "the attempts", run.summary(), built)
	if verdict := run.verdicts[0]; verdict == nil || !strings.HasPrefix(verdict.Evidence, tips+" T01: red is valid\n") {
		t.Errorf("the verdict is %+v", verdict)
	}
}

func TestTheSecondLoopInAWorktreeFails(t *testing.T) {
	program := build(t)
	project := quick(t)
	inner := filepath.Join(t.TempDir(), "inner")
	agent := player(t, `"`+program+`" loop --agent "$0" `+tips+` >"`+inner+`" 2>&1 || true; work`)

	starts(t, project, program, "loop", "--agent", agent, tips, "1")

	const line = "ralph: FAILED before the first session: another loop or its session is still running"
	expect(t, "the output of the second loop", lastLine(read(t, inner)), line)
	found := records(t, project)
	if len(found) != 3 {
		t.Fatalf("there are %d runs, want one and one in each session", len(found))
	}
	expect(t, "the first loop", found[0].summary(), built)
	for _, second := range found[1:] {
		expect(t, "a second loop", second.ending()+second.summary(), "FAILED 1 "+line)
	}
}

// lock keeps every other program from writing to the database until it is released.
func lock(t *testing.T, project string) (release func()) {
	t.Helper()
	records(t, project) // makes the database
	db, err := sql.Open("sqlite", filepath.Join(project, ".git", "spl", "spl.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	connection, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	statement := func(text string) {
		if _, err := connection.ExecContext(context.Background(), text); err != nil {
			t.Error(err)
		}
	}
	statement("BEGIN IMMEDIATE")
	return func() { statement("ROLLBACK") }
}

// The loop does not wait for the database, and the person sees that the run is not in it.
func TestLoopGoesOnWithoutTheDatabase(t *testing.T) {
	program := build(t)
	for name, prepare := range map[string]func(project string){
		"another program has locked it": func(project string) { lock(t, project) },
		"it is no database": func(project string) {
			records(t, project)
			write(t, project, ".git/spl/spl.db", strings.Repeat("no database\n", 100))
		},
		"its directory is a file": func(project string) { write(t, project, ".git/spl", "") },
	} {
		project := quick(t)
		prepare(project)
		agent := player(t, "work; date +%s >.git/last")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			begin := time.Now()

			got := starts(t, project, program, "loop", "--agent", agent, tips)

			if got.code != 0 || lastLine(got.stdout) != doneLine {
				t.Errorf("exit code %d, it prints\n%s", got.code, got.stdout)
			}
			if !strings.HasPrefix(got.stderr, "spl: warning: ") || strings.Count(got.stderr, "\n") != 1 ||
				!strings.Contains(got.stderr, "not recorded") || !strings.Contains(got.stderr, filepath.Join(project, ".git", "spl")) {
				t.Errorf("stderr is %q, want one line with the reason and the path", got.stderr)
			}
			if took := time.Since(begin); took > 40*time.Second {
				t.Errorf("it took %v", took)
			}
		})
	}
}

// Nothing is lost if the database can be used again before the loop ends.
func TestLoopRecordsWhatADatabaseThatWasLockedMissed(t *testing.T) {
	program := build(t)
	project := quick(t)
	release := lock(t, project)
	ready, waiting := filepath.Join(t.TempDir(), "ready"), filepath.Join(t.TempDir(), "waiting")
	agent := player(t, `[[ $PL_STAGE != 3-build ]] || { touch `+waiting+`; until [[ -e `+ready+` ]]; do sleep 0.1; done; }; work`)
	go func() {
		// Longer than spl waits for the database.
		for {
			if _, err := os.Stat(waiting); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(11 * time.Second)
		release()
		os.WriteFile(ready, nil, 0o600)
	}()

	got := starts(t, project, program, "loop", "--agent", agent, tips)

	expect(t, "stderr", got.stderr, "")
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), isDone)
	expect(t, "the attempts", run.summary(), allDone)
	if took := run.attempts[1].EndedAt.Sub(run.attempts[1].StartedAt); took < 11*time.Second {
		t.Errorf("the times are not those of the loop: 3-build took %v", took)
	}
}

// Without spl a session goes on after its loop was killed, and it can still print and commit.
func TestASessionOutlivesAKilledLoop(t *testing.T) {
	program := build(t)
	project := quick(t)
	directory := t.TempDir()
	agent := player(t, killTheLoop+`until [[ -e `+directory+`/returned ]]; do sleep 0.1; done
echo "still here"; work; echo "all done"`)
	out, err := os.Create(filepath.Join(directory, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd := exec.CommandContext(t.Context(), program, "loop", "--agent", agent, tips)
	cmd.Dir, cmd.Stdout, cmd.Stderr = project, out, out

	err = cmd.Run()

	if cmd.ProcessState.ExitCode() != 137 {
		t.Errorf("spl ends with %v, want the exit code 137", err)
	}
	expect(t, "the end", onlyRecord(t, project).ending(), "UNKNOWN 137 unknown")
	write(t, directory, "returned", "")
	for end := time.Now().Add(20 * time.Second); lastLine(read(t, out.Name())) != "all done"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the session did not go on. The output is\n%s", read(t, out.Name()))
		}
	}
	expect(t, "the last commit", git(t, "-C", project, "log", "-1", "--format=%s"), "test")
}

// Like ralph.sh | head -n 1: nobody reads the rest, so the loop stops too.
func TestLoopEndsWhenNobodyReadsItsOutput(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, "sleep 1; echo more; echo more; work")
	cmd := exec.CommandContext(t.Context(), program, "loop", "--agent", agent, tips)
	cmd.Dir = project
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 100)); err != nil {
		t.Fatal(err)
	}
	out.Close()
	cmd.Wait()
	run := onlyRecord(t, project)
	if run.EndedAt == nil || known(run.Outcome) == "DONE" || len(run.attempts) != 1 {
		t.Errorf("the run ended with %s and\n%s", run.ending(), run.summary())
	}
}

// The evidence of an earlier attempt is still there while a session of the same task runs, and the session
// can print what the loop said about it.
func TestLoopDoesNotTakeAnOldVerdictForANewOne(t *testing.T) {
	program := build(t)
	const quote = "echo 'ralph: T01: red is valid: .git/production-line-red/tips-T01'\n"
	for name, test := range map[string]struct{ then, attempt string }{
		"the session fails":  {"exit 3", "failed: the session failed (exit 3)"},
		"the loop is killed": {killTheLoop, "failed: no result line"},
	} {
		project := quick(t)
		start := git(t, "-C", project, "rev-parse", "HEAD")
		first, second := player(t, "work"), player(t, quote+test.then)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			starts(t, project, program, "loop", "--agent", first, tips, "1")
			gitIn(t, project, "reset", "-q", "--hard", start)

			starts(t, project, program, "loop", "--agent", second, tips)

			run := records(t, project)[1]
			expect(t, "the attempts", run.summary(), "T01 2-test 2 "+test.attempt)
			if verdict := run.verdicts[0]; verdict != nil {
				t.Errorf("it has the verdict %+v", verdict)
			}
		})
	}
}

func TestLoopSaysThatTheDatabaseWasDeleted(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `work; [[ $PL_STAGE != 3-build ]] || rm -r .git/spl`)
	got := starts(t, project, program, "loop", "--agent", agent, tips, "1")
	if got.code != 0 || !strings.HasPrefix(lastLine(got.stdout), "ralph: LIMIT") {
		t.Errorf("exit code %d, it prints\n%s", got.code, got.stdout)
	}
	if !strings.HasPrefix(got.stderr, "spl: warning: ") || !strings.Contains(got.stderr, filepath.Join(project, ".git", "spl", "spl.db")) {
		t.Errorf("stderr is %q, want a warning with the path", got.stderr)
	}
}
