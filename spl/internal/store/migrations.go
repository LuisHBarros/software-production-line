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

	// Exact costs with their source, interventions with their source and evidence, one attempt for each
	// number, and runs that were imported. Every run, attempt, event, verdict and intervention stays.
	//
	// No spl wrote a cost before. One that is there does not say where it comes from, so it is only
	// estimated, and what cannot be a cost is unknown. If a number is there twice, the attempts of that
	// feature, task and stage get new ones in the order in which they started, as StartAttempt gives them.
	// No spl wrote an intervention before either. One that is there does not say what shows it.
	`ALTER TABLE runs ALTER COLUMN adapter DROP NOT NULL; -- NULL only for an import

ALTER TABLE attempts ADD COLUMN feature TEXT NOT NULL DEFAULT ''; -- the one of the run
UPDATE attempts SET feature = coalesce((SELECT runs.feature FROM runs WHERE runs.id = run_id), '');

ALTER TABLE attempts ADD COLUMN cost_nanousd INTEGER CHECK (cost_nanousd >= 0); -- billionths of a US dollar
ALTER TABLE attempts ADD COLUMN cost_source TEXT -- reported | estimated
  CHECK ((cost_source IS NULL) = (cost_nanousd IS NULL));
UPDATE attempts SET cost_nanousd = CAST(round(cost_usd * 1e9) AS INTEGER), cost_source = 'estimated'
  WHERE typeof(cost_usd) = 'real' AND cost_usd BETWEEN 0 AND 1e9;
ALTER TABLE attempts DROP COLUMN cost_usd;

UPDATE attempts SET attempt = ordered.number
  FROM (SELECT id, row_number() OVER (PARTITION BY feature, coalesce(task, ''), stage ORDER BY id) AS number
    FROM attempts) AS ordered
  WHERE ordered.id = attempts.id AND (feature, coalesce(task, ''), stage) IN
    (SELECT feature, coalesce(task, ''), stage FROM attempts
      GROUP BY feature, coalesce(task, ''), stage, attempt HAVING count(*) > 1);
CREATE UNIQUE INDEX one_number ON attempts (feature, coalesce(task, ''), stage, attempt);

ALTER TABLE interventions RENAME TO old_interventions;
CREATE TABLE interventions (id INTEGER PRIMARY KEY, feature TEXT NOT NULL, at TEXT NOT NULL,
  kind TEXT NOT NULL,        -- manual_commit restart decision cancel
  source TEXT NOT NULL,      -- explicit | inferred
  evidence TEXT NOT NULL,    -- what shows it, redacted
  ref TEXT NOT NULL,         -- the commit, run or decision that it is about
  sha TEXT, UNIQUE (feature, kind, ref));
INSERT INTO interventions SELECT id, feature, at, kind, 'inferred', coalesce(note, ''), 'row ' || id, sha
  FROM old_interventions;
DROP TABLE old_interventions;
PRAGMA user_version = 2;`,

	// What was asked for and what the tool reported, in columns of their own. Before, model had the name that the
	// arguments of the run asked for or, without one, the name that the tool said. spl knew these arguments only of two
	// tools, and one of them never says its model. The effort is always the one that was asked for.
	`ALTER TABLE attempts ADD COLUMN reported_tool TEXT;
ALTER TABLE attempts ADD COLUMN reported_model TEXT;
ALTER TABLE attempts ADD COLUMN reported_effort TEXT;
UPDATE attempts SET reported_model = model, model = NULL
  WHERE model IS NOT NULL AND tool IS NOT 'codex' AND NOT (tool IS 'claude' AND EXISTS (
    SELECT 1 FROM runs, json_each(CASE WHEN json_valid(runs.args) THEN runs.args ELSE '[]' END) AS argument
    WHERE runs.id = attempts.run_id AND (argument.value = '--model' OR argument.value LIKE '--model=%')));
PRAGMA user_version = 3;`,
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
