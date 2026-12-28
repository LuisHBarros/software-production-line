// Package store keeps the history of the runs in a SQLite database beside the Git repository. Git and the
// Markdown files win over it: what it has can be lost without harm to a feature.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

// Store is the open database of a repository. Several goroutines may use it, and several programs may
// have the same database open.
type Store struct {
	db   *sql.DB
	path string
}

// Path is the file of the database.
func (s *Store) Path() string { return s.path }

// Directory is where spl keeps its files about a repository, which all its worktrees share. It is in
// the Git directory, so nothing there can be committed.
func Directory(root string) (string, error) {
	common, err := gitx.Repository{Root: root}.CommonDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "spl"), nil
}

// Open opens the database of the repository that has this worktree. It makes the database if there is
// none, and brings the schema of an older one up to date.
func Open(ctx context.Context, root string) (*Store, error) {
	directory, err := Directory(root)
	if err != nil {
		return nil, err
	}
	// Only the owner, because a run can say things that are not for everybody.
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(directory, "spl.db")
	store, err := open(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("the database %s: %w", path, err)
	}
	return store, nil
}

// patience is how long to wait for another program that has locked the database.
const patience = 10 * time.Second

func open(ctx context.Context, path string) (*Store, error) {
	settings := url.Values{
		"_foreign_keys": {"on"},
		"_busy_timeout": {strconv.FormatInt(patience.Milliseconds(), 10)},
		// A transaction that first reads and then writes would fail if another one wrote in between.
		"_txlock": {"immediate"},
	}
	// As a URL, because the path can have a character like "?".
	name := url.URL{Scheme: "file", Path: path, RawQuery: settings.Encode()}
	connector, err := sqlite.NewConnector(name.String())
	if err != nil {
		return nil, err
	}
	store := &Store{db: sql.OpenDB(connector), path: path}
	if err = useWAL(ctx, store.db); err == nil {
		err = migrate(ctx, store.db)
	}
	if err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return store, nil
}

// useWAL lets others read while one writes. The database keeps this mode, so only the first call changes
// something. If two programs make the database at the same time, SQLite does not wait here, whatever the
// setting says: one of them gets the error at once, and has to try again.
func useWAL(ctx context.Context, db *sql.DB) error {
	for end := time.Now().Add(patience); ; {
		_, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL")
		var problem *sqlite.Error
		if !errors.As(err, &problem) || problem.Code()&0xff != sqlite3.SQLITE_BUSY || time.Now().After(end) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

const (
	runColumns = `kind, feature, branch, worktree, start_sha, end_sha, framework_sha, adapter, args,
		started_at, ended_at, outcome, result_line, exit_code, parent_run_id`
	runMarks = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"

	insertRun = "INSERT INTO runs (" + runColumns + ") VALUES " + runMarks

	attemptColumns = `run_id, task, stage, attempt, risk, before_sha, after_sha, tool, model, effort,
		route_rule, started_at, ended_at, outcome, reason, tokens_in, tokens_out, log_path, cost_nanousd,
		cost_source, reported_tool, reported_model, reported_effort`
	// The feature is always the one of the run. Without that run the error is the one of the foreign key.
	withFeature  = "feature, " + attemptColumns
	attemptMarks = `(coalesce((SELECT feature FROM runs WHERE id = ?1), ''),
		?1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	insertAttempt = "INSERT INTO attempts (" + withFeature + ") VALUES " + attemptMarks

	eventColumns = "run_id, attempt_id, at, kind, text"

	interventionColumns = "feature, at, kind, source, evidence, ref, sha"

	insertIntervention = "INSERT INTO interventions (" + interventionColumns + ") VALUES (?, ?, ?, ?, ?, ?, ?)" +
		" ON CONFLICT (feature, kind, ref) DO NOTHING"

	verdictColumns = "attempt_id, valid, reasons, evidence"

	// selectID comes before the columns of a table to read them.
	selectID = "SELECT id, "
)

// fields are the values of runColumns, to write them or to scan into them.
func (r *Run) fields() []any {
	return []any{&r.Kind, &r.Feature, &r.Branch, &r.Worktree, &r.StartSHA, &r.EndSHA, &r.FrameworkSHA,
		&r.Adapter, &r.Args, moment{&r.StartedAt}, maybeMoment{&r.EndedAt}, &r.Outcome, &r.ResultLine,
		&r.ExitCode, &r.ParentRunID}
}

func (a *Attempt) fields() []any {
	return []any{&a.RunID, &a.Task, &a.Stage, &a.Number, &a.Risk, &a.BeforeSHA, &a.AfterSHA, &a.Tool,
		&a.Model, &a.Effort, &a.RouteRule, moment{&a.StartedAt}, maybeMoment{&a.EndedAt}, &a.Outcome,
		&a.Reason, &a.TokensIn, &a.TokensOut, &a.LogPath, &a.CostNanoUSD, &a.CostSource,
		&a.ReportedTool, &a.ReportedModel, &a.ReportedEffort}
}

// check finds a number that was not set, which would be stored as 0.
func (a *Attempt) check() error {
	if a.Number < 1 {
		return fmt.Errorf("an attempt cannot have the number %d", a.Number)
	}
	return nil
}

func (e *Event) fields() []any {
	return []any{&e.RunID, &e.AttemptID, moment{&e.At}, &e.Kind, &e.Text}
}

func (i *Intervention) fields() []any {
	return []any{&i.Feature, moment{&i.At}, &i.Kind, &i.Source, &i.Evidence, &i.Ref, &i.SHA}
}

// check finds what the schema does not refuse, because it is only empty.
func (i *Intervention) check() error {
	for name, value := range map[string]string{"kind": string(i.Kind), "source": string(i.Source),
		"evidence": i.Evidence, "ref": i.Ref} {
		if value == "" {
			return fmt.Errorf("an intervention has no %s", name)
		}
	}
	return nil
}

// check finds a run without an adapter, which only an import may be.
func (r *Run) check() error {
	if r.Adapter == nil && r.Kind != Import {
		return fmt.Errorf("a run of the kind %s has no adapter", r.Kind)
	}
	return nil
}

// AddRun adds a run and sets its ID.
func (s *Store) AddRun(ctx context.Context, run *Run) error {
	if err := run.check(); err != nil {
		return err
	}
	return s.add(ctx, &run.ID, insertRun, run.fields())
}

// UpdateRun writes every field of a run that was added before.
func (s *Store) UpdateRun(ctx context.Context, run Run) error {
	if err := run.check(); err != nil {
		return err
	}
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		err := update(ctx, tx, run.ID, "UPDATE runs SET ("+runColumns+") = "+runMarks+" WHERE id = ?", run.fields())
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE attempts SET feature = ?1 WHERE run_id = ?2 AND feature <> ?1",
			run.Feature, run.ID)
		return err
	})
}

// Runs has all runs, in the order in which they were added.
func (s *Store) Runs(ctx context.Context) ([]Run, error) {
	return list(ctx, s.db, func(run *Run) []any { return append([]any{&run.ID}, run.fields()...) },
		selectID+runColumns+" FROM runs ORDER BY id")
}

// AddAttempt adds an attempt and sets its ID.
func (s *Store) AddAttempt(ctx context.Context, attempt *Attempt) error {
	if err := attempt.check(); err != nil {
		return err
	}
	return s.add(ctx, &attempt.ID, insertAttempt, attempt.fields())
}

// StartAttempt adds an attempt and sets its ID and its number: one more than the highest that the feature
// has for the same task and stage in all its runs.
func (s *Store) StartAttempt(ctx context.Context, attempt *Attempt) error {
	started := *attempt
	// One transaction, so that no other program starts one with the same number in between.
	err := s.inTransaction(ctx, func(tx *sql.Tx) error { return start(ctx, tx, &started) })
	if err != nil {
		return err
	}
	*attempt = started
	return nil
}

func start(ctx context.Context, tx *sql.Tx, attempt *Attempt) error {
	row := tx.QueryRowContext(ctx, `SELECT 1 + coalesce(max(attempt), 0) FROM attempts
		WHERE feature = (SELECT feature FROM runs WHERE id = ?)
			AND coalesce(task, '') = coalesce(?, '') AND stage = ?`,
		attempt.RunID, attempt.Task, attempt.Stage)
	if err := row.Scan(&attempt.Number); err != nil {
		return err
	}
	return insert(ctx, tx, &attempt.ID, insertAttempt, attempt.fields())
}

// ErrChanged says that somebody added an attempt after the last one that the caller knows.
var ErrChanged = errors.New("the database has got another attempt in the meantime")

// AddImport adds a run with its attempts, and sets their IDs and numbers: all of them, or nothing if there is an
// error. The caller chose the attempts by what the database had, up to the one with the ID last. If it has a newer
// one, the error is ErrChanged.
func (s *Store) AddImport(ctx context.Context, run *Run, attempts []Attempt, last int64) error {
	if err := run.check(); err != nil {
		return err
	}
	added, all := *run, slices.Clone(attempts)
	err := s.inTransaction(ctx, func(tx *sql.Tx) error {
		var newest int64
		if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(id), 0) FROM attempts").Scan(&newest); err != nil {
			return err
		}
		if newest != last {
			return ErrChanged
		}
		if err := insert(ctx, tx, &added.ID, insertRun, added.fields()); err != nil {
			return err
		}
		for i := range all {
			all[i].RunID = added.ID
			if err := start(ctx, tx, &all[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	*run = added
	copy(attempts, all)
	return nil
}

// SetRedVerdict writes the verdict of an attempt, in place of an earlier one.
func (s *Store) SetRedVerdict(ctx context.Context, verdict RedVerdict) error {
	// The schema does not refuse it, and no attempt would have the verdict.
	if verdict.AttemptID < 1 {
		return fmt.Errorf("a verdict cannot belong to attempt %d", verdict.AttemptID)
	}
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO red_verdicts ("+verdictColumns+") VALUES (?, ?, ?, ?)",
		verdict.fields()...)
	return err
}

// RedVerdict is the verdict of an attempt, or nil if it has none.
func (s *Store) RedVerdict(ctx context.Context, attempt int64) (*RedVerdict, error) {
	found, err := list(ctx, s.db, (*RedVerdict).fields, "SELECT "+verdictColumns+" FROM red_verdicts WHERE attempt_id = ?", attempt)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// UpdateAttempt writes every field of an attempt that was added before.
func (s *Store) UpdateAttempt(ctx context.Context, attempt Attempt) error {
	if err := attempt.check(); err != nil {
		return err
	}
	return update(ctx, s.db, attempt.ID, "UPDATE attempts SET ("+withFeature+") = "+attemptMarks+" WHERE id = ?",
		attempt.fields())
}

// Attempts has the attempts of a run, in the order in which they were added.
func (s *Store) Attempts(ctx context.Context, run int64) ([]Attempt, error) {
	return s.attempts(ctx, "attempts WHERE run_id = ?", run)
}

// attempts has those that come from this part of a query.
func (s *Store) attempts(ctx context.Context, from string, args ...any) ([]Attempt, error) {
	return list(ctx, s.db, func(attempt *Attempt) []any { return append([]any{&attempt.ID}, attempt.fields()...) },
		selectID+attemptColumns+" FROM "+from+" ORDER BY id", args...)
}

// AllAttempts has the attempts of all runs, in the order in which they were added.
func (s *Store) AllAttempts(ctx context.Context) ([]Attempt, error) {
	return s.attempts(ctx, "attempts")
}

// Retries has the attempts that repeat one that did not work: the one before it, of the same feature, task and
// stage, did not end accepted, or in stage 2 with a valid Red. An attempt whose end nobody saw did not work.
func (s *Store) Retries(ctx context.Context) ([]Attempt, error) {
	return s.attempts(ctx, `(SELECT *, lag(attempt) OVER one AS previous, lag(outcome) OVER one AS result
			FROM attempts WINDOW one AS (PARTITION BY feature, coalesce(task, ''), stage ORDER BY attempt))
			WHERE previous IS NOT NULL AND coalesce(result, '') NOT IN (?, ?)`, Accepted, RedValid)
}

// AddEvent adds an event and sets its ID.
func (s *Store) AddEvent(ctx context.Context, event *Event) error {
	// The schema does not refuse it, and no list would have the event.
	if event.RunID < 1 {
		return fmt.Errorf("an event cannot belong to run %d", event.RunID)
	}
	return s.add(ctx, &event.ID, "INSERT INTO events ("+eventColumns+") VALUES (?, ?, ?, ?, ?)", event.fields())
}

// Events has the events of a run, in the order in which they were added.
func (s *Store) Events(ctx context.Context, run int64) ([]Event, error) {
	return list(ctx, s.db, func(event *Event) []any { return append([]any{&event.ID}, event.fields()...) },
		selectID+eventColumns+" FROM events WHERE run_id = ? ORDER BY id", run)
}

// EventsOf has the events of this kind from all runs, in the order in which they were added.
func (s *Store) EventsOf(ctx context.Context, kind string) ([]Event, error) {
	return list(ctx, s.db, func(event *Event) []any { return append([]any{&event.ID}, event.fields()...) },
		selectID+eventColumns+" FROM events WHERE kind = ? ORDER BY id", kind)
}

// AddIntervention adds an intervention and sets its ID. If the database has one with the same feature, kind
// and ref already, that one stays as it is, and the ID is its ID.
func (s *Store) AddIntervention(ctx context.Context, intervention *Intervention) error {
	if err := intervention.check(); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, insertIntervention, intervention.fields()...); err != nil {
		return err
	}
	return s.db.QueryRowContext(ctx, "SELECT id FROM interventions WHERE feature = ? AND kind = ? AND ref = ?",
		intervention.Feature, intervention.Kind, intervention.Ref).Scan(&intervention.ID)
}

// AddInterventions adds all of them as AddIntervention does, or none if there is an error.
func (s *Store) AddInterventions(ctx context.Context, interventions []Intervention) error {
	return s.ChooseInterventions(ctx, func([]Intervention) []Intervention { return interventions })
}

// ChooseInterventions does the same with those that are chosen when it is known what the database has. No other
// program can add one in between.
func (s *Store) ChooseInterventions(ctx context.Context, choose func(known []Intervention) []Intervention) error {
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		known, err := interventions(ctx, tx)
		if err != nil {
			return err
		}
		for _, one := range choose(known) {
			if err := one.check(); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, insertIntervention, one.fields()...); err != nil {
				return err
			}
		}
		return nil
	})
}

// Interventions has all interventions, in the order in which they were added.
func (s *Store) Interventions(ctx context.Context) ([]Intervention, error) {
	return interventions(ctx, s.db)
}

func interventions(ctx context.Context, db querier) ([]Intervention, error) {
	return list(ctx, db, func(one *Intervention) []any { return append([]any{&one.ID}, one.fields()...) },
		selectID+interventionColumns+" FROM interventions ORDER BY id")
}

func (v *RedVerdict) fields() []any { return []any{&v.AttemptID, &v.Valid, &v.Reasons, &v.Evidence} }

func (s *Store) add(ctx context.Context, id *int64, statement string, fields []any) error {
	return insert(ctx, s.db, id, statement, fields)
}

// inTransaction does all of the work or, if there is an error, nothing.
func (s *Store) inTransaction(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after the commit
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// executor is the database or a transaction.
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// insert adds a row and sets its ID.
func insert(ctx context.Context, db executor, id *int64, statement string, fields []any) error {
	result, err := db.ExecContext(ctx, statement, fields...)
	if err != nil {
		return err
	}
	*id, err = result.LastInsertId()
	return err
}

func update(ctx context.Context, db executor, id int64, statement string, fields []any) error {
	result, err := db.ExecContext(ctx, statement, append(fields, id)...)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows == 0 {
		return fmt.Errorf("the database has nothing with the ID %d to update", id)
	}
	return err
}

// querier is the database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func list[T any](ctx context.Context, db querier, fields func(*T) []any, query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []T
	for rows.Next() {
		var one T
		if err := rows.Scan(fields(&one)...); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
