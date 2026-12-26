package store

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// oldRows are rows as the spl of migration 1 wrote them: a run that ended, one that runs or was killed, and
// one that failed. No spl wrote a cost or an intervention, but the columns were there.
const oldRows = `
INSERT INTO runs (id, kind, feature, branch, worktree, start_sha, end_sha, framework_sha, adapter, args, started_at,
  ended_at, outcome, result_line, exit_code, parent_run_id) VALUES
  (1, 'loop', 'docs/tips', 'feature/x', '/work', 'a1', 'b2', 'c3', 'codex', '["docs/tips"]', '2026-12-25T10:00:00.000000000Z',
    '2026-12-25T11:00:00.000000000Z', 'DONE', 'ralph: DONE', 0, NULL),
  (4, 'loop', 'docs/other', '', '/work', 'a1', NULL, NULL, 'claude', NULL, '2026-12-25T12:00:00.000000000Z',
    NULL, NULL, NULL, NULL, 1),
  (5, 'loop', 'docs/tips', 'feature/x', '/work', 'b2', 'b2', 'c3', 'codex', '[]', '2026-12-25T13:00:00.000000000Z',
    '2026-12-25T13:01:00.000000000Z', 'FAILED', 'ralph: FAILED T02 2-test: "ü"', 1, NULL);
INSERT INTO attempts (id, run_id, task, stage, attempt, risk, before_sha, after_sha, tool, model, effort, route_rule,
  started_at, ended_at, outcome, reason, tokens_in, tokens_out, cost_usd, log_path) VALUES
  (1, 1, 'T01', '2-test', 1, 'High', 'a1', 'b1', 'codex', 'm', 'high', 'rule', '2026-12-25T10:00:01.000000000Z',
    '2026-12-25T10:10:00.000000000Z', 'red_valid', NULL, 5, 0, 0.1, 'logs/1'),
  (2, 1, 'T01', '3-build', 1, NULL, 'b1', 'b2', 'codex', NULL, NULL, NULL, '2026-12-25T10:10:01.000000000Z',
    '2026-12-25T11:00:00.000000000Z', 'accepted', NULL, NULL, NULL, 0.0, NULL),
  (7, 4, 'T01', '2-test', 1, NULL, 'a1', NULL, 'claude', NULL, NULL, NULL, '2026-12-25T12:00:01.000000000Z',
    NULL, NULL, NULL, NULL, NULL, NULL, 'logs/7'),
  (8, 5, 'T02', '2-test', 1, NULL, 'b2', NULL, 'codex', NULL, NULL, NULL, '2026-12-25T13:00:01.000000000Z',
    '2026-12-25T13:01:00.000000000Z', 'red_rejected', 'why', NULL, NULL, 0.0000000015, NULL);
INSERT INTO events (id, run_id, attempt_id, at, kind, text) VALUES
  (1, 1, NULL, '2026-12-25T10:00:00.000000000Z', 'log', ''),
  (2, 1, 1, '2026-12-25T10:00:01.000000000Z', 'session', '== T01 2-test'),
  (9, 4, 7, '2026-12-25T12:00:01.000000000Z', 'session', '== T01 2-test');
INSERT INTO red_verdicts (attempt_id, valid, reasons, evidence) VALUES (1, 1, NULL, 'as it should'), (8, 0, 'why', 'more');`

// oldDatabase makes a database of migration 1 with these rows.
func oldDatabase(t *testing.T, rows string) (root string) {
	t.Helper()
	root = testrepo.New(t, "go")
	all := migrations
	defer func() { migrations = all }()
	migrations = migrations[:1]
	db := opened(t, root)
	_, err := db.db.ExecContext(t.Context(), rows)
	must(t, err)
	return root
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func opened(t *testing.T, root string) *Store {
	t.Helper()
	db, err := Open(t.Context(), root)
	must(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// table has the rows of a query, each value as SQL writes it.
func table(t *testing.T, db *sql.DB, columns, from string) []string {
	t.Helper()
	quoted := "quote(" + strings.ReplaceAll(columns, ", ", ") || ' ' || quote(") + ")"
	rows, err := list(t.Context(), db, func(row *string) []any { return []any{row} }, "SELECT "+quoted+" FROM "+from)
	must(t, err)
	return rows
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%q\nwant:\n%q", name, got, want)
	}
}

// oldColumns are those that migration 2 does not change.
var oldColumns = map[string]string{
	"runs": "id, kind, feature, branch, worktree, start_sha, end_sha, framework_sha, adapter, args, started_at, " +
		"ended_at, outcome, result_line, exit_code, parent_run_id",
	"attempts": "id, run_id, task, stage, attempt, risk, before_sha, after_sha, tool, model, effort, route_rule, " +
		"started_at, ended_at, outcome, reason, tokens_in, tokens_out, log_path",
	"events":       "id, run_id, attempt_id, at, kind, text",
	"red_verdicts": "attempt_id, valid, reasons, evidence",
}

// contents has all rows of the tables in oldColumns.
func contents(t *testing.T, root string, known int) map[string][]string {
	t.Helper()
	all := migrations
	defer func() { migrations = all }()
	migrations = migrations[:known]
	db := opened(t, root)
	found := map[string][]string{}
	for name, columns := range oldColumns {
		found[name] = table(t, db.db, columns, name+" ORDER BY 1")
	}
	return found
}

func TestMigration2KeepsTheRowsOfEveryTable(t *testing.T) {
	root := oldDatabase(t, oldRows)
	before := contents(t, root, 1)
	same(t, "how many runs there were", len(before["runs"]), 3)

	db := opened(t, root)
	same(t, "the schema", table(t, db.db, "user_version", "pragma_user_version"), []string{"2"})
	same(t, "the rows", contents(t, root, len(migrations)), before)
	same(t, "the features and the costs", table(t, db.db, "id, feature, cost_nanousd, cost_source", "attempts ORDER BY id"),
		[]string{"1 'docs/tips' 100000000 'estimated'", "2 'docs/tips' 0 'estimated'", "7 'docs/other' NULL NULL",
			"8 'docs/tips' 2 'estimated'"})
	same(t, "what is broken", table(t, db.db, "integrity_check", "pragma_integrity_check"), []string{"'ok'"})
	same(t, "what belongs to nothing", len(table(t, db.db, "rowid", "pragma_foreign_key_check")), 0)

	// The run that did not end can go on, as if the database had always been like this.
	next := Attempt{RunID: 4, Task: new("T01"), Stage: "2-test", BeforeSHA: "a1", StartedAt: time.Now()}
	if err := db.StartAttempt(t.Context(), &next); err != nil || next.Number != 2 {
		t.Errorf("the next attempt has the number %d, %v", next.Number, err)
	}
	runs, err := db.Runs(t.Context())
	if err != nil || len(runs) != 3 {
		t.Fatalf("there are %d runs, %v", len(runs), err)
	}
	runs[1].Outcome = new(RunDone)
	if err := db.UpdateRun(t.Context(), runs[1]); err != nil {
		t.Error(err)
	}
}

// The first schema took any cost and any number, also from another program than spl.
func TestMigration2AcceptsWhatTheFirstSchemaAccepted(t *testing.T) {
	root := oldDatabase(t, `INSERT INTO runs (id, kind, feature, branch, worktree, start_sha, adapter, started_at)
		VALUES (1, 'loop', 'docs/tips', '', '', '', '', ''), (2, 'loop', 'docs/other', '', '', '', '', ''), (3, 'loop', 'docs/tips', '', '', '', '', '');
	INSERT INTO attempts (id, run_id, task, stage, attempt, before_sha, started_at, cost_usd) VALUES
		(1, 1, 'T01', '2-test', 1, '', '', -0.5), (2, 1, 'T01', '2-test', 1, '', '', 9e999), (3, 3, 'T01', '2-test', 3, '', '', 1e10),
		(4, 3, 'T01', '2-test', 1, '', '', 'free'), (5, 2, 'T01', '2-test', 1, '', '', NULL), (6, 1, NULL, '4-review', 2, '', '', NULL),
		(7, 3, NULL, '4-review', 2, '', '', NULL), (8, 1, 'T02', '2-test', 2, '', '', NULL), (9, 1, 'T02', '2-test', 5, '', '', NULL);
	INSERT INTO interventions (id, feature, at, kind, sha, note) VALUES (1, 'docs/tips', 'now', 'restart', 'a1', 'why'),
		(2, 'docs/tips', 'now', 'restart', 'a1', NULL), (5, 'docs/tips', 'now', 'cancel', NULL, NULL);`)
	db := opened(t, root)
	// With a repeated number, all attempts of that feature, task and stage get the numbers of their order.
	same(t, "the numbers", table(t, db.db, "id, attempt", "attempts ORDER BY id"),
		[]string{"1 1", "2 2", "3 3", "4 4", "5 1", "6 1", "7 2", "8 2", "9 5"})
	// What cannot be a cost is unknown.
	same(t, "the costs", table(t, db.db, "count(cost_nanousd), count(cost_source)", "attempts"), []string{"0 0"})
	same(t, "the interventions", table(t, db.db, "id, feature, at, kind, source, evidence, ref, sha", "interventions ORDER BY id"),
		[]string{"1 'docs/tips' 'now' 'restart' 'inferred' 'why' 'row 1' 'a1'",
			"2 'docs/tips' 'now' 'restart' 'inferred' '' 'row 2' 'a1'", "5 'docs/tips' 'now' 'cancel' 'inferred' '' 'row 5' NULL"})
}

// This test starts itself twice, as two programs that open the database.
func TestTwoProgramsMigrateAtTheSameTime(t *testing.T) {
	if root := os.Getenv("SPL_TEST_ROOT"); root != "" {
		db, err := Open(context.Background(), root)
		if err == nil {
			err = db.Close()
		}
		must(t, err)
		return
	}
	root := oldDatabase(t, oldRows)
	before := contents(t, root, 1)
	program, err := os.Executable()
	must(t, err)

	// Both find the old schema and then wait, because this transaction is before theirs.
	directory, err := Directory(root)
	must(t, err)
	connection, err := sql.Open("sqlite", filepath.Join(directory, "spl.db"))
	must(t, err)
	defer connection.Close()
	connection.SetMaxOpenConns(1)
	_, err = connection.ExecContext(t.Context(), "BEGIN IMMEDIATE")
	must(t, err)
	ended := make(chan error, 2)
	for range cap(ended) {
		cmd := exec.CommandContext(t.Context(), program, "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), "SPL_TEST_ROOT="+root)
		go func() {
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("a program that opens the database: %v\n%s", err, out)
			}
			ended <- err
		}()
	}
	select {
	case <-ended:
		t.Error("a program did not wait")
		ended <- nil
	case <-time.After(500 * time.Millisecond):
	}
	_, err = connection.ExecContext(t.Context(), "COMMIT")
	must(t, err)
	for range cap(ended) {
		<-ended
	}
	var version int
	if err := connection.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil || version != 2 {
		t.Errorf("the schema is %d, %v, want 2", version, err)
	}
	same(t, "the rows", contents(t, root, len(migrations)), before)
}
