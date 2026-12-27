package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite" // the driver of raw

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// started is in another time zone than UTC, and has every digit that a time can have.
var started = time.Date(2026, 12, 25, 21, 30, 0, 123456789, time.FixedZone("", -3*60*60))

func open(t *testing.T, root string) *store.Store {
	t.Helper()
	opened, err := store.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { check(t, opened.Close()) })
	return opened
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// file is where the plan says that the database is.
func file(t *testing.T, root string) string {
	t.Helper()
	return filepath.Join(git(t, root, "rev-parse", "--absolute-git-dir"), "spl", "spl.db")
}

// raw opens the database without the store.
func raw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	return db
}

func ask[T any](t *testing.T, db *sql.DB, query string) T {
	t.Helper()
	var answer T
	if err := db.QueryRowContext(t.Context(), query).Scan(&answer); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return answer
}

func git(t *testing.T, directory string, args ...string) string {
	t.Helper()
	cmd, err := gitx.Command(directory, args...)
	check(t, err)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%+v\nwant:\n%+v", name, got, want)
	}
}

// smallRun has only what is always known.
func smallRun() store.Run {
	return store.Run{Kind: store.Loop, Feature: "docs/tips", Branch: "feature/x", Worktree: "/work", StartSHA: "a1",
		Adapter: new("stub"), StartedAt: started.UTC()}
}

func smallAttempt(run int64) store.Attempt {
	return store.Attempt{RunID: run, Stage: "4-review", Number: 1, BeforeSHA: "a1", StartedAt: started.UTC()}
}

func TestRunsReadBackAsTheyWereWritten(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	small := smallRun()
	check(t, db.AddRun(t.Context(), &small))
	full := store.Run{
		Kind: store.Replay, Feature: "docs/tips", Branch: "feature/x", Worktree: "/work", StartSHA: "a1",
		EndSHA: new("b2"), FrameworkSHA: new("c3"), Adapter: new("stub"), Args: new("'; DROP TABLE runs; --\n\"ü\""),
		StartedAt: started, EndedAt: new(started.Add(time.Nanosecond)), Outcome: new(store.RunDone),
		ResultLine: new("ralph: DONE"), ExitCode: new(0), ParentRunID: new(small.ID),
	}
	check(t, db.AddRun(t.Context(), &full))
	if small.ID == 0 || full.ID == 0 || small.ID == full.ID {
		t.Errorf("the IDs are %d and %d", small.ID, full.ID)
	}

	full.StartedAt, full.EndedAt = full.StartedAt.UTC(), new(full.EndedAt.UTC())
	runs, err := db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{small, full})

	// What was known can be unknown again, and the other run stays as it is.
	small.EndedAt, small.Outcome, small.ExitCode = new(started.UTC()), new(store.RunUnknown), new(1)
	check(t, db.UpdateRun(t.Context(), small))
	full.Outcome, full.ExitCode = nil, nil
	check(t, db.UpdateRun(t.Context(), full))
	runs, err = db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs after the update", runs, []store.Run{small, full})
}

func TestAttemptsReadBackAsTheyWereWritten(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	run, other := smallRun(), smallRun()
	other.Feature = "docs/other"
	check(t, db.AddRun(t.Context(), &run))
	check(t, db.AddRun(t.Context(), &other))

	small, elsewhere := smallAttempt(run.ID), smallAttempt(other.ID)
	full := store.Attempt{
		RunID: run.ID, Task: new("T01"), Stage: "2-test", Number: 2, Risk: new("High"), BeforeSHA: "a1",
		AfterSHA: new("b2"), Tool: new("tool"), Model: new("model"), Effort: new("high"), RouteRule: new("task T01"),
		StartedAt: started, EndedAt: new(started.Add(time.Hour)), Outcome: new(store.RedValid), Reason: new("why"),
		TokensIn: new(int64(1) << 40), TokensOut: new(int64(7)), LogPath: new("/logs/1"),
		CostNanoUSD: new(int64(100_000_001)), CostSource: new(store.Reported),
		ReportedTool: new("another"), ReportedModel: new("model-4"), ReportedEffort: new("low"),
	}
	for _, attempt := range []*store.Attempt{&small, &elsewhere, &full} {
		check(t, db.AddAttempt(t.Context(), attempt))
	}
	full.StartedAt, full.EndedAt = full.StartedAt.UTC(), new(full.EndedAt.UTC())
	attempts, err := db.Attempts(t.Context(), run.ID)
	check(t, err)
	expect(t, "the attempts of the run", attempts, []store.Attempt{small, full})

	small.Outcome, small.TokensOut = new(store.Accepted), new(int64(3))
	check(t, db.UpdateAttempt(t.Context(), small))
	attempts, err = db.Attempts(t.Context(), run.ID)
	check(t, err)
	expect(t, "the attempts after the update", attempts, []store.Attempt{small, full})
	attempts, err = db.Attempts(t.Context(), other.ID)
	check(t, err)
	expect(t, "the attempts of the other run", attempts, []store.Attempt{elsewhere})
}

func TestEventsReadBackAsTheyWereWritten(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	attempt := smallAttempt(run.ID)
	check(t, db.AddAttempt(t.Context(), &attempt))
	want := []store.Event{
		{RunID: run.ID, At: started.UTC(), Kind: "log", Text: ""},
		// Added later, although it is older.
		{RunID: run.ID, AttemptID: &attempt.ID, At: started.Add(-time.Hour).UTC(), Kind: "stage", Text: "== T01 2-test"},
	}
	for i := range want {
		check(t, db.AddEvent(t.Context(), &want[i]))
	}
	check(t, db.AddEvent(t.Context(), &store.Event{RunID: run.ID + 1, At: started, Kind: "log", Text: "of another run"}))
	events, err := db.Events(t.Context(), run.ID)
	check(t, err)
	expect(t, "the events", events, want)
}

func TestUnknownIsNullAndNotZero(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	unknown, free := smallAttempt(run.ID), smallAttempt(run.ID)
	free.Number, free.TokensIn, free.TokensOut = 2, new(int64(0)), new(int64(0))
	free.CostNanoUSD, free.CostSource = new(int64(0)), new(store.Reported)
	check(t, db.AddAttempt(t.Context(), &unknown))
	check(t, db.AddAttempt(t.Context(), &free))

	attempts, err := db.Attempts(t.Context(), run.ID)
	check(t, err)
	if len(attempts) != 2 {
		t.Fatalf("there are %d attempts, want 2", len(attempts))
	}
	expect(t, "the unknown cost", attempts[0], unknown)
	expect(t, "the cost of 0", attempts[1], free)

	other := raw(t, file(t, root))
	for _, column := range []string{"task", "risk", "after_sha", "tool", "model", "effort", "route_rule", "ended_at",
		"outcome", "reason", "tokens_in", "tokens_out", "cost_nanousd", "cost_source", "log_path"} {
		expect(t, column, ask[string](t, other, "SELECT typeof("+column+") FROM attempts WHERE id = 1"), "null")
	}
	for _, column := range []string{"end_sha", "framework_sha", "args", "ended_at", "outcome", "result_line",
		"exit_code", "parent_run_id"} {
		expect(t, column, ask[string](t, other, "SELECT typeof("+column+") FROM runs"), "null")
	}
	expect(t, "what SQL counts", ask[int](t, other, "SELECT count(cost_nanousd) FROM attempts"), 1)
}

// Otherwise two fields could change places in both directions, and only SQL would see it.
func TestEveryValueIsInItsColumn(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run := store.Run{Kind: "a", Feature: "b", Branch: "c", Worktree: "d", StartSHA: "e", EndSHA: new("f"),
		FrameworkSHA: new("g"), Adapter: new("h"), Args: new("i"), StartedAt: started, EndedAt: new(started.Add(time.Second)),
		Outcome: new(store.RunOutcome("j")), ResultLine: new("k"), ExitCode: new(7), ParentRunID: new(int64(1))}
	check(t, db.AddRun(t.Context(), &run))
	attempt := store.Attempt{RunID: run.ID, Task: new("a"), Stage: "b", Number: 7, Risk: new("c"), BeforeSHA: "d",
		AfterSHA: new("e"), Tool: new("f"), Model: new("g"), Effort: new("h"), RouteRule: new("i"), StartedAt: started,
		EndedAt: new(started.Add(time.Second)), Outcome: new(store.AttemptOutcome("j")), Reason: new("k"),
		TokensIn: new(int64(8)), TokensOut: new(int64(9)), LogPath: new("l"),
		CostNanoUSD: new(int64(10)), CostSource: new(store.CostSource("m")),
		ReportedTool: new("n"), ReportedModel: new("o"), ReportedEffort: new("p")}
	check(t, db.AddAttempt(t.Context(), &attempt))
	check(t, db.AddEvent(t.Context(), &store.Event{RunID: 1, AttemptID: new(int64(2)), At: started, Kind: "a", Text: "b"}))

	other := raw(t, file(t, root))
	const start, end = "2026-12-26T00:30:00.123456789Z", "2026-12-26T00:30:01.123456789Z"
	for table, want := range map[string]map[string]string{
		"runs": {"kind": "a", "feature": "b", "branch": "c", "worktree": "d", "start_sha": "e", "end_sha": "f",
			"framework_sha": "g", "adapter": "h", "args": "i", "started_at": start, "ended_at": end, "outcome": "j",
			"result_line": "k", "exit_code": "7", "parent_run_id": "1"},
		"attempts": {"run_id": "1", "feature": "b", "task": "a", "stage": "b", "attempt": "7", "risk": "c", "before_sha": "d",
			"after_sha": "e", "tool": "f", "model": "g", "effort": "h", "route_rule": "i", "started_at": start,
			"ended_at": end, "outcome": "j", "reason": "k", "tokens_in": "8", "tokens_out": "9", "cost_nanousd": "10",
			"cost_source": "m", "log_path": "l", "reported_tool": "n", "reported_model": "o", "reported_effort": "p"},
		"events": {"run_id": "1", "attempt_id": "2", "at": start, "kind": "a", "text": "b"},
	} {
		for column, value := range want {
			expect(t, table+"."+column, ask[string](t, other, "SELECT "+column+" FROM "+table), value)
		}
	}
}

func TestTimesSortAndCompareInSQL(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	second := time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC)
	for _, at := range []time.Time{second.Add(time.Millisecond), second, second.In(started.Location()).Add(-time.Nanosecond)} {
		check(t, db.AddEvent(t.Context(), &store.Event{RunID: run.ID, At: at, Kind: "log"}))
	}
	other := raw(t, file(t, root))
	expect(t, "the order", ask[string](t, other, "SELECT group_concat(id) FROM (SELECT id FROM events ORDER BY at)"), "3,2,1")
	expect(t, "a time of SQLite", ask[string](t, other, "SELECT datetime(at) FROM events WHERE id = 3"), "2026-01-01 00:00:00")
}

// A time that cannot be read again would hide all the other rows too.
func TestATimeIsWrittenOnlyIfItCanBeReadAgain(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	want := smallRun()
	first, last := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	want.StartedAt, want.EndedAt = first, &last
	check(t, db.AddRun(t.Context(), &want))
	for _, at := range []time.Time{first.Add(-1), last.Add(1), last.Add(1).In(started.Location())} {
		run := smallRun()
		run.StartedAt = at
		if err := db.AddRun(t.Context(), &run); err == nil || !strings.Contains(err.Error(), "year") {
			t.Errorf("%v: the error is %v, want one about the year", at, err)
		}
		run = want
		run.EndedAt = &at
		if err := db.UpdateRun(t.Context(), run); err == nil || !strings.Contains(err.Error(), "year") {
			t.Errorf("an update with %v: the error is %v, want one about the year", at, err)
		}
	}
	runs, err := db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{want})
}

func TestWhatMustBeKnownIsNotWrittenWithoutIt(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	withoutStart, withoutNumber, withoutRun := smallAttempt(run.ID), smallAttempt(run.ID), smallAttempt(run.ID+1)
	withoutStart.StartedAt, withoutNumber.Number = time.Time{}, 0
	never := smallRun()
	never.EndedAt = new(time.Time{})
	for name, test := range map[string]struct {
		err  error
		want string
	}{
		"a run without a start":         {db.AddRun(t.Context(), &store.Run{Kind: store.Loop, Adapter: new("stub")}), "time is missing"},
		"a run that ended at no time":   {db.AddRun(t.Context(), &never), "time is missing"},
		"an attempt without a start":    {db.AddAttempt(t.Context(), &withoutStart), "time is missing"},
		"an attempt without a number":   {db.AddAttempt(t.Context(), &withoutNumber), "number 0"},
		"an attempt of no run":          {db.AddAttempt(t.Context(), &withoutRun), "FOREIGN KEY"},
		"an event of no run":            {db.AddEvent(t.Context(), &store.Event{At: started}), "run 0"},
		"an event without a time":       {db.AddEvent(t.Context(), &store.Event{RunID: run.ID}), "time is missing"},
		"an update of no run":           {db.UpdateRun(t.Context(), smallRun()), "ID 0"},
		"an update of no attempt":       {db.UpdateAttempt(t.Context(), smallAttempt(run.ID)), "ID 0"},
		"an update without that number": {db.UpdateAttempt(t.Context(), withoutNumber), "number 0"},
	} {
		if test.err == nil || !strings.Contains(test.err.Error(), test.want) {
			t.Errorf("%s: the error is %v, want one with %q", name, test.err, test.want)
		}
	}
	runs, err := db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{run})
}

func TestTwoWorktreesWriteWithoutLosingRows(t *testing.T) {
	root := testrepo.New(t, "go")
	second := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", second)
	const writers, rows = 4, 25

	// Every writer has its own connection, and all of them start with no database.
	var group sync.WaitGroup
	start := make(chan struct{})
	for writer := range writers {
		group.Go(func() {
			<-start
			if err := write(t.Context(), []string{root, second}[writer%2], rows); err != nil {
				t.Errorf("writer %d: %v", writer, err)
			}
		})
	}
	close(start)
	group.Wait()

	db := open(t, second)
	runs, err := db.Runs(t.Context())
	check(t, err)
	if len(runs) != writers {
		t.Fatalf("there are %d runs, want %d", len(runs), writers)
	}
	for _, run := range runs {
		events, err := db.Events(t.Context(), run.ID)
		check(t, err)
		var texts, want []string
		for i, event := range events {
			texts, want = append(texts, event.Text), append(want, fmt.Sprint(i))
		}
		if len(events) != rows || !slices.Equal(texts, want) {
			t.Errorf("run %d has the events %q, want 0 to %d", run.ID, texts, rows-1)
		}
	}
	if _, err := os.Stat(file(t, root)); err != nil {
		t.Error(err)
	}
}

// write adds a run with events to the database of a worktree, as one spl does.
func write(ctx context.Context, root string, events int) error {
	db, err := store.Open(ctx, root)
	if err != nil {
		return err
	}
	defer db.Close()
	run := smallRun()
	if err := db.AddRun(ctx, &run); err != nil {
		return err
	}
	for i := range events {
		if err := db.AddEvent(ctx, &store.Event{RunID: run.ID, At: started, Kind: "log", Text: fmt.Sprint(i)}); err != nil {
			return err
		}
	}
	return nil
}

func TestAWriterWaitsForAnotherOne(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))

	other, err := raw(t, file(t, root)).Conn(t.Context())
	check(t, err)
	defer other.Close()
	_, err = other.ExecContext(t.Context(), "BEGIN IMMEDIATE; UPDATE runs SET adapter = 'other'")
	check(t, err)

	// It can read in the meantime, also with a new connection.
	runs, err := open(t, root).Runs(t.Context())
	check(t, err)
	expect(t, "the runs before the other one is ready", runs, []store.Run{run})

	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := db.AddEvent(short, &store.Event{RunID: run.ID, At: started, Kind: "log"}); err == nil {
		t.Error("an event was written during the transaction of another connection")
	}

	written := make(chan error)
	go func() { written <- db.AddEvent(t.Context(), &store.Event{RunID: run.ID, At: started, Kind: "log"}) }()
	select {
	case err := <-written:
		t.Errorf("the writer did not wait: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	_, err = other.ExecContext(t.Context(), "COMMIT")
	check(t, err)
	check(t, <-written)
}
