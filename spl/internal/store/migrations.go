package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrations make the schema. The first one has the number 1, and each ends with setting its number as
// the user_version of the database. One that was released never changes: a new one comes after it.
var migrations = []string{
	`CREATE TABLE runs (
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL,         -- loop | stage | eval | replay
  feature TEXT NOT NULL, branch TEXT NOT NULL, worktree TEXT NOT NULL,
  start_sha TEXT NOT NULL, end_sha TEXT, framework_sha TEXT,
  adapter TEXT NOT NULL, args TEXT,                    -- redacted
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,                                        -- DONE LIMIT FAILED USAGE CANCELLED UNKNOWN
  result_line TEXT, exit_code INTEGER, parent_run_id INTEGER REFERENCES runs(id));
CREATE TABLE attempts (
  id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES runs(id),
  task TEXT, stage TEXT NOT NULL, attempt INTEGER NOT NULL, risk TEXT,
  before_sha TEXT NOT NULL, after_sha TEXT,
  tool TEXT, model TEXT, effort TEXT, route_rule TEXT,
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,              -- accepted red_valid red_rejected failed cancelled timeout
  reason TEXT, tokens_in INTEGER, tokens_out INTEGER, cost_usd REAL, log_path TEXT);
CREATE TABLE events (id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL, attempt_id INTEGER,
  at TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL);
CREATE TABLE red_verdicts (attempt_id INTEGER PRIMARY KEY, valid INTEGER NOT NULL,
  reasons TEXT, evidence TEXT NOT NULL);
CREATE TABLE interventions (id INTEGER PRIMARY KEY, feature TEXT NOT NULL, at TEXT NOT NULL,
  kind TEXT NOT NULL, sha TEXT, note TEXT); -- manual_commit restart decision cancel
CREATE VIRTUAL TABLE search USING fts5(feature, kind, ref, body);
PRAGMA user_version = 1;`,
}

// migrate runs the migrations that the database does not have yet: all of them, or none if one fails.
func migrate(ctx context.Context, db *sql.DB) error {
	// Without a transaction, so that a reader does not wait for a writer.
	version, err := schemaVersion(ctx, db)
	if err != nil || version == len(migrations) {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after the commit
	// Another spl can have done it in the meantime.
	if version, err = schemaVersion(ctx, tx); err != nil {
		return err
	}
	for number := version + 1; number <= len(migrations); number++ {
		if _, err := tx.ExecContext(ctx, migrations[number-1]); err != nil {
			return fmt.Errorf("migration %d: %w", number, err)
		}
	}
	return tx.Commit()
}

// schemaVersion is the number of the last migration that the database has, and 0 if it is new.
func schemaVersion(ctx context.Context, db interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (int, error) {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version < 0 {
		return 0, fmt.Errorf("it is damaged: it has the schema %d", version)
	}
	if version > len(migrations) {
		return 0, fmt.Errorf("a newer spl made it: it has the schema %d, and this spl knows %d", version, len(migrations))
	}
	return version, nil
}
