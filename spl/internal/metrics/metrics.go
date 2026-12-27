// Package metrics works out figures about the attempts that the store has. Each figure says how many attempts
// or tasks it is about, and one that nobody knows is nil and never 0.
package metrics

import (
	"cmp"
	"context"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// Filter says which attempts count. Nil lets every value through, and an empty text only the attempts for which
// nobody knows the value.
type Filter struct {
	Feature *string // its directory, relative to the root
	Risk    *string
	Stage   *string // like 2-test
	Model   *string // the one of Attempt.UsedModel
}

// Metrics has the figures about the attempts that a filter lets through.
type Metrics struct {
	Filter    Filter
	Choices   Choices
	Attempts  []Attempt // in the order in which they were added
	Outcomes  Outcomes
	FirstPass FirstPass
	Durations Durations
	Cost      Cost
	Retries   int // attempts after one that did not work. See store.Retries

	// What persons did, in the order in which it was added. It has a feature, but no risk, stage or model, so
	// only the feature of the filter counts here. A sum of the two would mix what is known with what is guessed.
	Decisions []store.Intervention // explicit: only a person may do this
	Inferred  []store.Intervention // a program can have done it too
}

// Choices are the values that a filter can have, sorted. An empty one means that some attempts have no value.
// They do not depend on the filter.
type Choices struct {
	Features, Risks, Stages, Models []string
}

// Attempt is an attempt with what the figures take from it.
type Attempt struct {
	store.Attempt
	Feature  string
	Worked   bool           // it was accepted, or its tests failed as they should
	Retry    bool           // the one before it did not work
	Imported bool           // read from the commits, which do not show what it cost or if another one failed before it
	Duration *time.Duration // nil without an end, or if the clock was turned back in between
}

// UsedModel is the name of the model that the tool reported or, if there is none, the one that was asked for. A model has
// only one name then, also if it was asked for as "opus" in one run and not at all in another one.
func (a Attempt) UsedModel() *string { return cmp.Or(a.ReportedModel, a.Model) }

// Outcomes counts the attempts by how they ended.
type Outcomes struct {
	Accepted    int
	ExpectedRed int // the tests failed as they should, which is no failure
	RejectedRed int
	Failed      int
	TimedOut    int
	Cancelled   int
	Unknown     int // still running, or nobody saw the end
}

// FirstPass says how many of the finished tasks needed no second attempt.
//
// A task is finished if its last stage was accepted, or the one of the filter. The loop can accept the session of
// an earlier run without a new attempt, for example after a person corrected it. That task counts as finished too,
// but it did not pass at first. It passed at first if the first attempt of each of its stages worked. Only the
// attempts that the filter lets through count.
//
// The rate is about the tasks of which spl recorded a session. One that only an import shows is left out, because
// Git hides the sessions that failed. One that an import shows in part counts, but never as passed at first, because
// one of those can be missing. This is so for every filter, also for one that leaves out the imported sessions of the
// task. A session without spl that committed nothing leaves no trace at all: if no import shows another one of the
// task, it can count as passed although that session failed.
type FirstPass struct {
	Passed         int
	Finished       int
	PartlyImported int      // those of the finished ones that an import has a session of
	Imported       int      // finished tasks that are left out, because only imported sessions show them
	Rate           *float64 // from 0 to 1, and nil if no task is finished
}

// Durations is about the time from the start of an attempt to its end, however it ended.
type Durations struct {
	Median   *time.Duration // between the two in the middle if their number is even
	P95      *time.Duration // the shortest one that at least 95 % of the attempts did not exceed
	Attempts int            // those with a duration
	Unknown  int            // those without one
}

// Cost is about billionths of a US dollar.
type Cost struct {
	Total     *int64 // nil if no attempt has a cost, or if it is too large for the type
	Reported  Amount
	Estimated Amount
	Attempts  int  // those with a cost
	Unknown   int  // those without one
	Partial   bool // there is a total, and at least one attempt without a cost, so it was more than this

	// PerTask is the total for each finished task without an imported session, rounded half up, and nil without a total
	// or such a task. Nobody knows all costs of a task with one, so it is left out. What spl recorded of its costs is
	// still in the total, as for a task that is not finished.
	PerTask        *int64
	Tasks          int  // those that it is for
	Imported       int  // finished tasks that are left out, because an import has at least one of their sessions
	PerTaskUnknown int  // attempts without a cost, but not the imported ones of the tasks that are left out
	PerTaskPartial bool // there is a total, and at least one such attempt, so it was more than this
}

// Amount is the sum of the costs from one source. It is nil if no attempt has one, or if it is too large.
type Amount struct {
	NanoUSD  *int64
	Attempts int
}

// Read works out the figures from what the database has now.
func Read(ctx context.Context, db *store.Store, filter Filter) (*Metrics, error) {
	found, err := readHistory(ctx, db)
	if err != nil {
		return nil, err
	}
	m := &Metrics{Filter: filter, Choices: found.choices()}
	for _, one := range found.attempts {
		if filter.has(one) {
			m.Attempts = append(m.Attempts, one)
			m.Outcomes.add(one.Outcome)
			if one.Retry {
				m.Retries++
			}
		}
	}
	tasks := tasksOf(m.Attempts, found.finishers(), filter.Stage != nil)
	m.FirstPass = firstPassOf(tasks, found.imported())
	m.Durations = durationsOf(m.Attempts)
	m.Cost = costOf(m.Attempts, tasks, m.FirstPass)
	for _, one := range found.interventions {
		switch {
		case !allows(filter.Feature, &one.Feature):
		case one.Source == store.Explicit:
			m.Decisions = append(m.Decisions, one)
		default:
			m.Inferred = append(m.Inferred, one)
		}
	}
	return m, nil
}

func (f Filter) has(attempt Attempt) bool {
	return allows(f.Feature, &attempt.Feature) && allows(f.Risk, attempt.Risk) &&
		allows(f.Stage, &attempt.Stage) && allows(f.Model, attempt.UsedModel())
}

func allows(wanted, value *string) bool { return wanted == nil || *wanted == textOf(value) }

// textOf is empty for a value that nobody knows.
func textOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
