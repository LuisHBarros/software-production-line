package metrics

import (
	"math"
	"slices"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

func (o *Outcomes) add(outcome *store.AttemptOutcome) {
	count := &o.Unknown
	if outcome != nil {
		switch *outcome {
		case store.Accepted:
			count = &o.Accepted
		case store.RedValid:
			count = &o.ExpectedRed
		case store.RedRejected:
			count = &o.RejectedRed
		case store.Failed:
			count = &o.Failed
		case store.TimedOut:
			count = &o.TimedOut
		case store.Cancelled:
			count = &o.Cancelled
		}
	}
	*count++
}

// task is what the attempts at a task came to.
type task struct {
	finished bool
	recorded bool            // spl saw at least one of the attempts
	first    map[string]bool // for each stage, if its first attempt worked
}

// passed says if no stage needed a second attempt.
func (t *task) passed() bool {
	for _, ok := range t.first {
		if !ok {
			return false
		}
	}
	return true
}

// tasksOf has the tasks of these attempts. With oneStage a task is finished with that stage.
func tasksOf(attempts []Attempt, finishers map[int64]bool, oneStage bool) map[step]*task {
	tasks := map[step]*task{}
	for _, one := range attempts {
		if one.Task == nil {
			continue
		}
		name := taskOf(one)
		if tasks[name] == nil {
			tasks[name] = &task{first: map[string]bool{}}
		}
		this := tasks[name]
		isLast := oneStage || one.Stage == workflow.Build || one.Stage == workflow.FixExecution
		this.finished = this.finished || isLast && finishers[one.ID]
		this.recorded = this.recorded || !one.Imported
		this.first[one.Stage] = this.first[one.Stage] || one.Number == 1 && one.Worked
	}
	return tasks
}

// firstPassOf also gets the tasks with an imported session, whatever the filter lets through.
func firstPassOf(tasks map[step]*task, imported map[step]bool) FirstPass {
	var found FirstPass
	for name, one := range tasks {
		if !one.finished {
			continue
		}
		if !one.recorded {
			found.Imported++
			continue
		}
		found.Finished++
		switch {
		case imported[name]:
			found.PartlyImported++
		case one.passed():
			found.Passed++
		}
	}
	if found.Finished > 0 {
		found.Rate = new(float64(found.Passed) / float64(found.Finished))
	}
	return found
}

func durationsOf(attempts []Attempt) Durations {
	var sorted []time.Duration
	for _, one := range attempts {
		if one.Duration != nil {
			sorted = append(sorted, *one.Duration)
		}
	}
	slices.Sort(sorted)
	number := len(sorted)
	found := Durations{Attempts: number, Unknown: len(attempts) - number}
	if number > 0 {
		low, high := sorted[(number-1)/2], sorted[number/2]
		found.Median = new(low + (high-low)/2)
		found.P95 = new(sorted[(95*number+99)/100-1])
	}
	return found
}

func costOf(attempts []Attempt, tasks map[step]*task, first FirstPass) Cost {
	found := Cost{Tasks: first.Finished - first.PartlyImported, Imported: first.Imported + first.PartlyImported}
	var total, reported, estimated sum
	for _, one := range attempts {
		if one.CostNanoUSD == nil || one.CostSource == nil {
			found.Unknown++
			// A finished task with an imported attempt is left out, so what that cost is not missing.
			if !one.Imported || one.Task == nil || !tasks[taskOf(one)].finished {
				found.PerTaskUnknown++
			}
			continue
		}
		total.add(*one.CostNanoUSD)
		if *one.CostSource == store.Reported {
			reported.add(*one.CostNanoUSD)
		} else {
			estimated.add(*one.CostNanoUSD)
		}
	}
	found.Total, found.Attempts = total.value(), total.count
	found.Reported = Amount{NanoUSD: reported.value(), Attempts: reported.count}
	found.Estimated = Amount{NanoUSD: estimated.value(), Attempts: estimated.count}
	if found.Total != nil {
		found.Partial, found.PerTaskPartial = found.Unknown > 0, found.PerTaskUnknown > 0
		if found.Tasks > 0 {
			found.PerTask = new(divide(*found.Total, int64(found.Tasks)))
		}
	}
	return found
}

// divide rounds half up, without a number that is larger than the ones it gets.
func divide(total, by int64) int64 {
	whole, rest := total/by, total%by
	if rest >= by-rest {
		whole++
	}
	return whole
}

// sum adds costs, which are never negative.
type sum struct {
	nano    int64
	count   int
	tooMuch bool
}

func (s *sum) add(cost int64) {
	s.count++
	if s.tooMuch = s.tooMuch || cost > math.MaxInt64-s.nano; !s.tooMuch {
		s.nano += cost
	}
}

// value is nil if there was nothing to add, or too much.
func (s *sum) value() *int64 {
	if s.count == 0 || s.tooMuch {
		return nil
	}
	return &s.nano
}
