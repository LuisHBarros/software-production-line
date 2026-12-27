package loop

import (
	"fmt"
	"os"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// How the recorder learns from the events of the loop what it does. The output is only logged then.

// often is how long an event waits at most, so that the times are right and the evidence is still the one of its
// verdict.
const often = 100 * time.Millisecond

// listens reads the events as they come, until the run has ended. So the route of a session is known while it runs.
func (r *Recorder) listens() {
	ticker := time.NewTicker(often)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopped:
			return
		case <-ticker.C:
			r.mutex.Lock()
			r.reads()
			if r.findsRoute() {
				r.out.updateAttempt(r.current.row, r.current.attempt)
			}
			r.mutex.Unlock()
		}
	}
}

// decides takes the output if the loop prints before it has written an event. It writes the first one, or that its
// arguments are wrong, before it prints anything.
func (r *Recorder) decides() {
	if r.source != unsure {
		return
	}
	if r.reads(); r.source == unsure {
		r.source = fromOutput
	}
}

// reads hears the events that came since the last time. The first line says if spl knows their version.
func (r *Recorder) reads() {
	if r.events == nil || r.source == fromOutput {
		return
	}
	for _, text := range r.events.next() {
		event, ok := readEvent(text)
		if r.source == unsure {
			if !ok {
				r.source = fromOutput
				return
			}
			r.source = fromEvents
		}
		var line Line
		if ok {
			line, ok = event.line()
		}
		if !ok { // what spl does not know is only kept
			line = Line{Kind: Log, Text: text}
		}
		r.hears(line, event.SHA, time.Now())
	}
}

// hears does what an event says that has this commit.
func (r *Recorder) hears(line Line, commit string, at time.Time) {
	switch line.Kind {
	case Other:
		return
	case Session:
		if r.current != nil {
			r.settles(at)
		}
		r.starts(line, commit, at)
		r.unheard = append(r.unheard, r.current)
	case Red:
		r.takes(line, at)
	case Accepted:
		r.accepts(line, commit, at)
	case Result:
		r.result, r.tip = &line, commit
		return // it is an event once the exit code is known
	case Usage:
		r.usage = line.Text
	}
	r.event(line, at)
}

// turnsTo ends the log of a session at the first line of the next one. A session can print that line too, but
// only the one that comes next counts, and nothing but the logs depends on it.
func (r *Recorder) turnsTo(line Line) {
	r.reads() // the event comes before the line
	if len(r.unheard) > 0 && r.unheard[0].is(line.Task, line.Stage) {
		r.logsFor(r.unheard[0])
		r.unheard = r.unheard[1:]
	}
}

// takes saves a verdict with its evidence, unless the loop judges the tests of an earlier run again.
func (r *Recorder) takes(line Line, at time.Time) {
	if r.current == nil || r.current.task != line.Task {
		return
	}
	verdict := store.RedVerdict{Valid: line.Valid, Reasons: unlessEmpty(line.Reason)}
	if path := r.evidenceOf(line); path != "" {
		text, err := os.ReadFile(path)
		if err != nil && r.unknown == nil {
			r.unknown = fmt.Errorf("the evidence of %s: %w", line.Task, err)
		}
		verdict.Evidence = string(text)
	}
	r.saves(verdict, at)
}

// accepts gives the last session its last commit, and its outcome if that is not already the valid red of stage 2.
func (r *Recorder) accepts(line Line, after string, at time.Time) {
	last := r.current
	if !last.is(line.Task, line.Stage) {
		return
	}
	last.accepted, last.attempt.AfterSHA = true, &after
	if last.ended(store.RedValid) {
		r.out.updateAttempt(last.row, last.attempt)
		return
	}
	r.ends(store.Accepted, at)
}

// contradicts says if the loop ended in another way than its last event says.
func (r *Recorder) contradicts(code int) bool {
	if r.source != fromEvents || r.result == nil {
		return false
	}
	well := r.result.Outcome == store.RunDone || r.result.Outcome == store.RunLimit
	return well != (code == 0)
}

// settles ends the last session: with the result if that is about it. Otherwise nobody checked what it did, unless it
// was accepted.
func (r *Recorder) settles(at time.Time) {
	last := r.current
	switch {
	case r.result != nil && last.is(r.result.Task, r.result.Stage):
		r.fails(at) // also if it was accepted, because a session can write to the file too
	case last.accepted:
	case last.attempt.Outcome == nil:
		last.attempt.Reason = new(noResult)
		r.ends(store.Failed, at)
	default: // the verdict was the last that the loop said
		last.attempt.AfterSHA = r.run.EndSHA
		r.out.updateAttempt(last.row, last.attempt)
	}
}

func unlessEmpty(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
