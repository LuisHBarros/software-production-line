package metrics

import (
	"context"
	"maps"
	"slices"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// history is what the database has, before the filter.
type history struct {
	attempts      []Attempt
	runs          map[int64]store.Run
	interventions []store.Intervention
}

func readHistory(ctx context.Context, db *store.Store) (*history, error) {
	attempts, err := db.AllAttempts(ctx)
	if err != nil {
		return nil, err
	}
	retries, err := db.Retries(ctx)
	if err != nil {
		return nil, err
	}
	interventions, err := db.Interventions(ctx)
	if err != nil {
		return nil, err
	}
	// After the attempts, because a loop can add a run and its first attempt in the meantime.
	runs, err := db.Runs(ctx)
	if err != nil {
		return nil, err
	}
	h := &history{runs: map[int64]store.Run{}, interventions: interventions}
	for _, run := range runs {
		h.runs[run.ID] = run
	}
	retried := map[int64]bool{}
	for _, one := range retries {
		retried[one.ID] = true
	}
	for _, one := range attempts {
		run := h.runs[one.RunID]
		attempt := Attempt{Attempt: one, Feature: run.Feature, Worked: worked(one.Outcome), Retry: retried[one.ID],
			Imported: run.Kind == store.Import}
		if one.EndedAt != nil && !one.EndedAt.Before(one.StartedAt) {
			attempt.Duration = new(one.EndedAt.Sub(one.StartedAt))
		}
		h.attempts = append(h.attempts, attempt)
	}
	return h, nil
}

func worked(outcome *store.AttemptOutcome) bool {
	return outcome != nil && (*outcome == store.Accepted || *outcome == store.RedValid)
}

func (h *history) choices() Choices {
	features, risks, stages, models := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, one := range h.attempts {
		features[one.Feature], risks[textOf(one.Risk)] = true, true
		stages[one.Stage], models[textOf(one.UsedModel())] = true, true
	}
	for _, one := range h.interventions {
		features[one.Feature] = true
	}
	sorted := func(values map[string]bool) []string { return slices.Sorted(maps.Keys(values)) }
	return Choices{Features: sorted(features), Risks: sorted(risks), Stages: sorted(stages), Models: sorted(models)}
}

// step is a stage of a task.
type step struct{ feature, task, stage string }

// imported has the tasks that an import has a session of.
func (h *history) imported() map[step]bool {
	found := map[step]bool{}
	for _, one := range h.attempts {
		if one.Imported && one.Task != nil {
			found[taskOf(one)] = true
		}
	}
	return found
}

// taskOf is the task of an attempt that has one, without a stage.
func taskOf(one Attempt) step { return step{feature: one.Feature, task: *one.Task} }

// finishers has the attempts that finished a stage of a task, by their ID: those that worked or, if none did, the
// last one, if a later run went on without another session.
func (h *history) finishers() map[int64]bool {
	found := map[int64]bool{}
	after := newLater(h.runs)
	last := map[step]lastOne{}
	settled := map[step]bool{}
	for _, one := range slices.Backward(h.attempts) {
		if one.Task == nil {
			continue
		}
		this, run := step{one.Feature, *one.Task, one.Stage}, h.runs[one.RunID]
		if one.Worked {
			found[one.ID], settled[this] = true, true
		}
		if known, ok := last[this]; !ok || known.isReplacedBy(run) {
			ending := lastOne{imported: run.Kind == store.Import}
			if after.wentOn(run, this) {
				ending.id = one.ID
			}
			last[this] = ending
		}
		after.addSession(run, this)
	}
	for this, one := range last {
		if one.id != 0 && !settled[this] {
			found[one.id] = true
		}
	}
	return found
}

// lastOne is the last attempt at a stage of a task.
type lastOne struct {
	id       int64 // 0 if it did not finish the stage
	imported bool
}

// isReplacedBy says if an earlier attempt, of this run, counts instead. An import adds sessions that can be older than
// those that the database had, so one that spl saw comes first.
func (l lastOne) isReplacedBy(run store.Run) bool { return l.imported && run.Kind != store.Import }

// later is what the loop did after an attempt, in each place.
//
// The loop starts a session only for the first open task of TASKS.md, after it has accepted what the runs before it
// left. So a session for another task, or no open task, says that the task was finished. This is wrong only while a
// person has put a new task before one that failed, or has opened an earlier one again.
type later map[place]*progress

// place is where a run can go on with what another one left: in the same worktree, or on the same branch
// somewhere else.
type place struct{ feature, worktree, branch string }

type progress struct {
	tasks map[string]bool // those with a session
	built map[string]bool // those with a session for the code, which comes after the one for the tests
	done  int64           // the last run that found no open task
}

func placesOf(run store.Run) []place {
	places := []place{{feature: run.Feature, worktree: run.Worktree}}
	if run.Branch != "" {
		places = append(places, place{feature: run.Feature, branch: run.Branch})
	}
	return places
}

// at has the progress in the places of a run of the loop. Another run does not take the tasks in their order.
func (l later) at(run store.Run) []*progress {
	if run.Kind != store.Loop {
		return nil
	}
	var found []*progress
	for _, where := range placesOf(run) {
		if l[where] == nil {
			l[where] = &progress{tasks: map[string]bool{}, built: map[string]bool{}}
		}
		found = append(found, l[where])
	}
	return found
}

func newLater(runs map[int64]store.Run) later {
	l := later{}
	for _, run := range runs {
		l.addRun(run)
	}
	return l
}

func (l later) addRun(run store.Run) {
	if run.Outcome == nil || *run.Outcome != store.RunDone {
		return
	}
	for _, here := range l.at(run) {
		here.done = max(here.done, run.ID)
	}
}

func (l later) addSession(run store.Run, session step) {
	for _, here := range l.at(run) {
		here.tasks[session.task] = true
		if session.stage == workflow.Build {
			here.built[session.task] = true
		}
	}
}

// wentOn says if the loop went on after the last session for a stage of a task, from what was added so far.
func (l later) wentOn(run store.Run, session step) bool {
	for _, where := range placesOf(run) {
		here := l[where]
		if here == nil {
			continue
		}
		others := len(here.tasks)
		if here.tasks[session.task] {
			others--
		}
		if others > 0 || here.done > run.ID || here.built[session.task] {
			return true
		}
	}
	return false
}
