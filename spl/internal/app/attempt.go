package app

import (
	"context"

	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

type (
	// Attempt is an attempt behind the figures. See metrics.Attempt.
	Attempt = metrics.Attempt
	// Event is something that a run said or did. See store.Event.
	Event = store.Event
	// Intervention is something that a person did, or seems to have done. See store.Intervention.
	Intervention = store.Intervention
)

// Record is the evidence of an attempt: what the database, its log and Git have about it.
type Record struct {
	Events  []Event  // in the order in which they came
	Verdict *Verdict // nil if the loop did not judge its tests
	Log     Log
	// The commits before and after its session. One that is not known, or that Git no longer has, has a Problem.
	Before, After Point
}

// Verdict says if the tests of an attempt failed as they should before the code was there.
type Verdict struct {
	Valid    bool
	Reasons  []string // why it is not valid
	Evidence []string // the lines that the loop wrote for a person, ready to be shown
}

// Log is what a session and its checks printed.
type Log struct {
	Path    string   // of the file, from the root if it is there, and empty if the attempt has none
	Lines   []string // ready to be shown
	LeftOut int64    // the bytes before the first of the lines
	Problem string   // why it cannot be read, and empty if it can
}

// ReadAttempt has the evidence of an attempt that ReadMetrics found in the project that has this directory.
func ReadAttempt(ctx context.Context, directory string, attempt Attempt) (*Record, error) {
	return nil, nil
}

// Outcome says how an attempt ended, and "unknown" if it still runs or nobody saw its end.
func Outcome(attempt Attempt) string { return "" }
