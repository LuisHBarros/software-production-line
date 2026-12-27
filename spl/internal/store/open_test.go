package store_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func TestTheDatabaseIsInTheGitDirectoryOfAllWorktrees(t *testing.T) {
	// SQLite gets the path in a URL, where these characters mean something.
	root := filepath.Join(filepath.Dir(testrepo.New(t, "go")), "a ?b=c&d#e%20ü")
	check(t, os.Rename(filepath.Join(filepath.Dir(root), "project"), root))
	second := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", second)
	status := git(t, root, "status", "--porcelain", "--ignored")
	want := filepath.Dir(file(t, root))

	for _, worktree := range []string{second, root} {
		directory, err := store.Directory(worktree)
		check(t, err)
		expect(t, "the directory", directory, want)
		open(t, worktree)
	}
	info, err := os.Stat(want)
	check(t, err)
	expect(t, "who can read the directory", info.Mode().Perm(), os.FileMode(0o700))
	if _, err := os.Stat(file(t, root)); err != nil {
		t.Error(err)
	}
	expect(t, "what Git sees", git(t, root, "status", "--porcelain", "--ignored"), status)
	expect(t, "what Git sees in the other worktree", git(t, second, "status", "--porcelain", "--ignored"), "")
}

func TestTheSchemaIsTheOneOfThePlan(t *testing.T) {
	root := testrepo.New(t, "go")
	open(t, root)
	db := raw(t, file(t, root))
	expect(t, "the journal", ask[string](t, db, "PRAGMA journal_mode"), "wal")

	// Each column with its type, "!" if it cannot be NULL, and "key" for the primary key.
	for table, want := range map[string]string{
		"runs": "id INTEGER key, kind TEXT!, feature TEXT!, branch TEXT!, worktree TEXT!, start_sha TEXT!, end_sha TEXT, " +
			"framework_sha TEXT, adapter TEXT, args TEXT, started_at TEXT!, ended_at TEXT, outcome TEXT, " +
			"result_line TEXT, exit_code INTEGER, parent_run_id INTEGER",
		"attempts": "id INTEGER key, run_id INTEGER!, task TEXT, stage TEXT!, attempt INTEGER!, risk TEXT, " +
			"before_sha TEXT!, after_sha TEXT, tool TEXT, model TEXT, effort TEXT, route_rule TEXT, " +
			"started_at TEXT!, ended_at TEXT, outcome TEXT, reason TEXT, tokens_in INTEGER, tokens_out INTEGER, " +
			"log_path TEXT, feature TEXT!, cost_nanousd INTEGER, cost_source TEXT, " +
			"reported_tool TEXT, reported_model TEXT, reported_effort TEXT",
		"events":       "id INTEGER key, run_id INTEGER!, attempt_id INTEGER, at TEXT!, kind TEXT!, text TEXT!",
		"red_verdicts": "attempt_id INTEGER key, valid INTEGER!, reasons TEXT, evidence TEXT!",
		"interventions": "id INTEGER key, feature TEXT!, at TEXT!, kind TEXT!, source TEXT!, evidence TEXT!, " +
			"ref TEXT!, sha TEXT",
	} {
		got := ask[string](t, db, `SELECT group_concat(name || ' ' || type || iif("notnull", '!', '') || iif(pk, ' key', ''), ', ')
			FROM pragma_table_info('`+table+`')`)
		expect(t, table, got, want)
	}

	_, err := db.ExecContext(t.Context(), `INSERT INTO search VALUES ('docs/tips', 'finding', 'R-001', 'a total that is wrong');
		INSERT INTO search VALUES ('docs/tips', 'finding', 'R-002', 'a missing test')`)
	check(t, err)
	expect(t, "what the search finds", ask[string](t, db, "SELECT group_concat(ref) FROM search WHERE search MATCH 'body: total'"), "R-001")
}

func TestMigrationsRunTwiceWithoutChange(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	other := raw(t, file(t, root))
	// SQLite counts every change of the schema, and data_version every commit of another connection.
	connection, err := other.Conn(t.Context())
	check(t, err)
	defer connection.Close()
	state := func() (values [3]int) {
		for i, name := range []string{"schema_version", "user_version", "data_version"} {
			check(t, connection.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&values[i]))
		}
		return values
	}
	before := state()

	again := open(t, root)
	expect(t, "the versions", state(), before)
	runs, err := again.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{run})
}

// Without WAL mode SQLite does not wait here, but says at once that the database is locked.
func TestTwoThatMakeTheDatabaseWaitForEachOther(t *testing.T) {
	root := testrepo.New(t, "go")
	path := file(t, root)
	check(t, os.Mkdir(filepath.Dir(path), 0o700))
	first, err := raw(t, path).Conn(t.Context())
	check(t, err)
	defer first.Close()
	// The second one reads the file again and again, and the commit has to wait for that.
	_, err = first.ExecContext(t.Context(), "PRAGMA busy_timeout = 10000")
	check(t, err)
	_, err = first.ExecContext(t.Context(), "BEGIN IMMEDIATE")
	check(t, err)

	opened := make(chan error)
	go func() {
		db, err := store.Open(t.Context(), root)
		if err == nil {
			err = db.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		t.Fatalf("the second one did not wait: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	_, err = first.ExecContext(t.Context(), "COMMIT")
	check(t, err)
	check(t, <-opened)
}

// hold begins a transaction that does not end before the test.
func hold(t *testing.T, path, begin string) {
	t.Helper()
	connection, err := raw(t, path).Conn(t.Context())
	check(t, err)
	t.Cleanup(func() { connection.Close() })
	_, err = connection.ExecContext(t.Context(), begin)
	check(t, err)
}

func TestADatabaseThatCannotBeUsedIsAnError(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(t *testing.T, path string)
		want    string
	}{
		"it is no database": {func(t *testing.T, path string) {
			check(t, os.WriteFile(path, []byte(strings.Repeat("no database\n", 100)), 0o600))
		}, "not a database"},
		"a newer spl made it": {func(t *testing.T, path string) {
			_, err := raw(t, path).ExecContext(t.Context(), "PRAGMA user_version = 1000")
			check(t, err)
		}, "a newer spl made it"},
		"it is damaged": {func(t *testing.T, path string) {
			_, err := raw(t, path).ExecContext(t.Context(), "PRAGMA user_version = -3")
			check(t, err)
		}, "schema -3"},
		"something else is there": {func(t *testing.T, path string) {
			_, err := raw(t, path).ExecContext(t.Context(), "CREATE TABLE events (x)")
			check(t, err)
		}, "migration 1"},
		"another program reads and writes it": {func(t *testing.T, path string) { hold(t, path, "BEGIN EXCLUSIVE") }, ""},
		"another program makes it":            {func(t *testing.T, path string) { hold(t, path, "BEGIN IMMEDIATE") }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			path := file(t, root)
			check(t, os.Mkdir(filepath.Dir(path), 0o700))
			test.prepare(t, path)
			ctx := t.Context()
			if test.want == "" { // another program has it, and only the end of the context ends the wait
				short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
				defer cancel()
				ctx = short
			}
			begin := time.Now()
			db, err := store.Open(ctx, root)
			if err == nil {
				db.Close()
			}
			if took := time.Since(begin); took > 5*time.Second {
				t.Errorf("the error came after %v, and not when the context ended", took)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("the error is %v, want one with %q and the path", err, test.want)
			}
		})
	}

	if _, err := store.Open(t.Context(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "git rev-parse") {
		t.Errorf("the error outside a repository is %v, want the one of git rev-parse", err)
	}
}
