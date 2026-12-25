// Package store keeps the history of the runs in a SQLite database beside the Git repository. Git and the
// Markdown files win over it: what it has can be lost without harm to a feature.
package store

import (
	"context"
	"database/sql"
	"errors"
)

var errNotBuilt = errors.New("the store is not built yet")

// Store is the open database of a repository. Several goroutines may use it, and several programs may
// have the same database open.
type Store struct{ db *sql.DB }

// Directory is where spl keeps its files about a repository, which all its worktrees share. It is in
// the Git directory, so nothing there can be committed.
func Directory(root string) (string, error) { return "", errNotBuilt }

// Open opens the database of the repository that has this worktree. It makes the database if there is
// none, and brings the schema of an older one up to date.
func Open(ctx context.Context, root string) (*Store, error) { return nil, errNotBuilt }

// Close closes the database.
func (s *Store) Close() error { return errNotBuilt }

// AddRun adds a run and sets its ID.
func (s *Store) AddRun(ctx context.Context, run *Run) error { return errNotBuilt }

// UpdateRun writes every field of a run that was added before.
func (s *Store) UpdateRun(ctx context.Context, run Run) error { return errNotBuilt }

// Runs has all runs, in the order in which they were added.
func (s *Store) Runs(ctx context.Context) ([]Run, error) { return nil, errNotBuilt }

// AddAttempt adds an attempt and sets its ID.
func (s *Store) AddAttempt(ctx context.Context, attempt *Attempt) error { return errNotBuilt }

// UpdateAttempt writes every field of an attempt that was added before.
func (s *Store) UpdateAttempt(ctx context.Context, attempt Attempt) error { return errNotBuilt }

// Attempts has the attempts of a run, in the order in which they were added.
func (s *Store) Attempts(ctx context.Context, run int64) ([]Attempt, error) {
	return nil, errNotBuilt
}

// AddEvent adds an event and sets its ID.
func (s *Store) AddEvent(ctx context.Context, event *Event) error { return errNotBuilt }

// Events has the events of a run, in the order in which they were added.
func (s *Store) Events(ctx context.Context, run int64) ([]Event, error) { return nil, errNotBuilt }
