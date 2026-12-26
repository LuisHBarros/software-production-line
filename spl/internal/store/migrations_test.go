package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// withMigrations adds migrations after those of spl until the test ends, as a later version does.
func withMigrations(t *testing.T, more ...string) {
	t.Helper()
	before := migrations
	t.Cleanup(func() { migrations = before })
	migrations = append(before[:len(before):len(before)], more...)
}

func TestAnOlderDatabaseGetsTheNewMigrationsAndKeepsItsRows(t *testing.T) {
	root := testrepo.New(t, "go")
	old, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	run := Run{Kind: Loop, Adapter: new("stub"), StartedAt: time.Now()}
	if err := old.AddRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	// The second one fails after a statement that works.
	withMigrations(t, fmt.Sprintf("CREATE TABLE one (x); PRAGMA user_version = %d;", len(migrations)+1), "CREATE TABLE two (x); CREATE TABLE one (x);")
	all := migrations
	if db, err := Open(t.Context(), root); err == nil {
		db.Close()
		t.Fatal("a migration that fails is no error")
	}
	migrations = all[:len(all)-2]
	expectNewTables(t, root, 0)
	migrations = all[:len(all)-1]
	expectNewTables(t, root, 1)
}

// expectNewTables counts the tables of the test in the database, which still has its one run.
func expectNewTables(t *testing.T, root string, want int) {
	t.Helper()
	db, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables, runs int
	row := db.db.QueryRowContext(t.Context(),
		"SELECT (SELECT count(*) FROM sqlite_schema WHERE name IN ('one', 'two')), (SELECT count(*) FROM runs)")
	if err := row.Scan(&tables, &runs); err != nil {
		t.Fatal(err)
	}
	if tables != want || runs != 1 {
		t.Errorf("there are %d new tables and %d runs, want %d and 1", tables, runs, want)
	}
}

func TestEveryMigrationSetsItsNumber(t *testing.T) {
	root := testrepo.New(t, "go")
	all := migrations
	defer func() { migrations = all }()
	if len(all) == 0 {
		t.Fatal("there are no migrations")
	}
	for number := 1; number <= len(all); number++ {
		migrations = all[:number]
		db, err := Open(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		var version int
		err = db.db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version)
		if closed := db.Close(); err != nil || closed != nil || version != number {
			t.Errorf("after migration %d the version is %d, %v and %v", number, version, err, closed)
		}
	}
}
