package loop

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

const (
	// again is how long the writer waits after an error, before it tries the same once more.
	again = time.Second
	// patience is how long it may still write after the loop has ended: a little longer than the
	// store waits for another program, so that the error says what the problem is.
	patience = 12 * time.Second
	// enough is how long the look at the commits before the run may still take after the loop has ended.
	enough = 3 * time.Second
)

// writer writes a run to the database in its own time, so that the loop never waits for it. It is the
// only code that writes what a loop says to the database, and it takes the secrets out: from the arguments,
// the last line, the reasons, the evidence and the texts of the events. It does that in its own time too.
//
// What cannot be written waits and is tried again until the loop has ended, because another program can
// have locked the database for a while.
type writer struct {
	root    string
	secrets *redact.Secrets
	reports *usageFile
	run     int64 // the ID of the run. Only the steps use it, one after the other
	logs    []*sessionLog

	mutex   sync.Mutex
	waiting []step
	looking chan error    // gets the end of the look at the commits before the run. Nil without one, or after it
	missed  error         // why that did not work
	more    chan struct{} // has a value if something new may be waiting
	ended   chan struct{} // closed when nothing more comes
	result  chan error
	stop    context.CancelFunc
	stopped <-chan struct{}
}

// step is one change of the database.
type step func(ctx context.Context, db *store.Store) error

// row is an attempt in the database. Only the steps use it.
type row struct {
	id     int64
	number int
}

func newWriter(root string, secrets *redact.Secrets, reports *usageFile) *writer {
	ctx, stop := context.WithCancel(context.Background())
	w := &writer{root: root, secrets: secrets, reports: reports, more: make(chan struct{}, 1), ended: make(chan struct{}),
		result: make(chan error, 1), stop: stop, stopped: ctx.Done()}
	go func() { w.result <- w.write(ctx) }()
	return w
}

// finish waits until everything is written, but not for long. The error says why something is not.
func (w *writer) finish() error {
	close(w.ended)
	w.endLog()
	defer time.AfterFunc(patience, w.stop).Stop()
	defer w.stop()
	problem := <-w.result
	for _, log := range w.logs {
		if err := log.finish(w.stopped); problem == nil {
			problem = err
		}
	}
	return problem
}

// looks waits for the look at the commits, but not for long, because the next run does the same. It is false if
// there is nothing to wait for.
func (w *writer) looks() bool {
	if w.looking == nil {
		return false
	}
	err := errors.New("Git took too long to list the commits")
	select {
	case err = <-w.looking:
	case <-w.stopped:
	case <-time.After(enough):
	}
	if err != nil {
		w.missed = fmt.Errorf("what was done before it: %w", err)
	}
	w.looking = nil
	return true
}

// log starts to write the log of a session, and ends the one before it.
func (w *writer) log(file *os.File) *sessionLog {
	w.endLog()
	log := newLog(file, w.secrets)
	w.logs = append(w.logs, log)
	return log
}

func (w *writer) endLog() {
	if last := len(w.logs) - 1; last >= 0 {
		w.logs[last].end()
	}
}

// hide takes the secrets out of values, if they are known. It leaves alone what they point to, because the
// recorder still reads it.
func (w *writer) hide(values ...**string) {
	for _, value := range values {
		if *value != nil {
			*value = new(w.secrets.Text(**value))
		}
	}
}

func (w *writer) addRun(run store.Run, args []string) {
	w.add(func(ctx context.Context, db *store.Store) error {
		run := w.hideRun(run, args)
		err := db.AddRun(ctx, &run)
		w.run = run.ID
		return err
	})
}

func (w *writer) updateRun(run store.Run, args []string) {
	w.add(func(ctx context.Context, db *store.Store) error {
		run := w.hideRun(run, args)
		run.ID = w.run
		return db.UpdateRun(ctx, run)
	})
}

func (w *writer) hideRun(run store.Run, args []string) store.Run {
	run.Args = asJSON(w.secrets.Args(args))
	w.hide(&run.Adapter, &run.ResultLine)
	return run
}

func (w *writer) startAttempt(attempt store.Attempt) *row {
	started := &row{}
	w.add(func(ctx context.Context, db *store.Store) error {
		attempt := w.hideAttempt(attempt)
		attempt.RunID = w.run
		err := db.StartAttempt(ctx, &attempt)
		started.id, started.number = attempt.ID, attempt.Number
		return err
	})
	return started
}

// updateAttempt also adds the tokens and the cost. The adapter has written them by then, because an attempt gets
// its outcome after its session.
func (w *writer) updateAttempt(started *row, attempt store.Attempt) {
	w.add(func(ctx context.Context, db *store.Store) error {
		attempt := attempt
		w.reports.fill(&attempt)
		attempt = w.hideAttempt(attempt)
		attempt.ID, attempt.RunID, attempt.Number = started.id, w.run, started.number
		return db.UpdateAttempt(ctx, attempt)
	})
}

func (w *writer) hideAttempt(attempt store.Attempt) store.Attempt {
	w.hide(&attempt.Tool, &attempt.Model, &attempt.Effort, &attempt.RouteRule, &attempt.Reason,
		&attempt.ReportedTool, &attempt.ReportedModel, &attempt.ReportedEffort)
	return attempt
}

func (w *writer) setVerdict(started *row, verdict store.RedVerdict) {
	w.add(func(ctx context.Context, db *store.Store) error {
		verdict := verdict
		verdict.AttemptID, verdict.Evidence = started.id, w.secrets.Text(verdict.Evidence)
		w.hide(&verdict.Reasons)
		return db.SetRedVerdict(ctx, verdict)
	})
}

// addEvent adds an event of an attempt, or of none if that is nil.
func (w *writer) addEvent(started *row, at time.Time, kind Kind, text string) {
	w.add(func(ctx context.Context, db *store.Store) error {
		event := store.Event{RunID: w.run, At: at, Kind: string(kind), Text: w.secrets.Text(text)}
		if started != nil {
			event.AttemptID = &started.id
		}
		return db.AddEvent(ctx, &event)
	})
}

// addEarlier records that the run is a restart, if it is one. Then it looks for what persons did in the
// commits before it, unless look is nil. That can take long, so the writer goes on in the meantime.
func (w *writer) addEarlier(run store.Run, terminal bool, look func(earlier) ([]store.Intervention, error)) {
	looked := make(chan error, 1)
	w.looking = looked
	w.add(func(ctx context.Context, db *store.Store) error {
		run := run
		run.ID = w.run
		runs, err := db.Runs(ctx)
		var known []store.Intervention
		if err == nil {
			known, err = db.Interventions(ctx)
		}
		if err != nil {
			looked <- err // what cannot be read must not keep the run from being written
			return nil
		}
		if failed := restartOf(run, runs); failed != nil {
			if err := w.intervene(ctx, db, restart(run, *failed, terminal)); err != nil {
				return err
			}
		}
		if look == nil {
			looked <- nil
			return nil
		}
		go func() {
			found, err := look(earlier{run: run, runs: runs, known: known})
			if len(found) > 0 {
				w.add(func(ctx context.Context, db *store.Store) error { return w.intervene(ctx, db, found...) })
			}
			looked <- err
		}()
		return nil
	})
}

func (w *writer) addCancel(run store.Run, terminal bool) {
	w.add(func(ctx context.Context, db *store.Store) error {
		run := run
		run.ID = w.run
		return w.intervene(ctx, db, cancel(run, terminal))
	})
}

func (w *writer) intervene(ctx context.Context, db *store.Store, all ...store.Intervention) error {
	_, err := intervene(ctx, db, w.secrets, all)
	return err
}

// intervene adds those that the database does not have, without their secrets, and returns them.
func intervene(ctx context.Context, db *store.Store, secrets *redact.Secrets, all []store.Intervention) (added []store.Intervention, err error) {
	for i := range all {
		all[i].Evidence = secrets.Text(all[i].Evidence)
	}
	err = db.ChooseInterventions(ctx, func(known []store.Intervention) []store.Intervention {
		added = onlyNew(known, all)
		return added
	})
	return added, err
}

// asJSON keeps where each argument begins and ends.
func asJSON(args []string) *string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(append([]string{}, args...)); err != nil {
		return nil // no list of texts gets here
	}
	return new(string(bytes.TrimSuffix(out.Bytes(), []byte("\n"))))
}

func (w *writer) add(next step) {
	w.mutex.Lock()
	w.waiting = append(w.waiting, next)
	w.mutex.Unlock()
	select {
	case w.more <- struct{}{}:
	default:
	}
}

// next is the first step that waits, and nil if there is none. The answer says if nothing more comes.
func (w *writer) next() (next step, ended bool) {
	// Before the look at what waits, because the last step comes before the end.
	select {
	case <-w.ended:
		ended = true
	default:
	}
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if len(w.waiting) > 0 {
		next = w.waiting[0]
	}
	return next, ended
}

func (w *writer) done() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.waiting = w.waiting[1:]
}

func (w *writer) write(ctx context.Context) error {
	var db *store.Store
	var file os.FileInfo // of the database, as it was opened
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	var problem error // the last one that is more than the end of the context
	for {
		next, ended := w.next()
		switch {
		case next == nil && ended && w.looks():
			continue // what it found waits now
		case next == nil && ended:
			return cmp.Or(stillThere(db, file), w.missed)
		case next == nil:
			select {
			case <-w.more:
			case <-w.ended:
			}
			continue
		}
		err := w.try(ctx, &db, next)
		if file == nil && db != nil {
			file, _ = os.Stat(db.Path())
		}
		if err == nil {
			w.done()
			continue
		}
		if ctx.Err() == nil || problem == nil {
			problem = err
		}
		if ended {
			return problem
		}
		select {
		case <-time.After(again):
		case <-w.ended:
		}
	}
}

// try opens the database if it is not open yet.
func (w *writer) try(ctx context.Context, db **store.Store, next step) error {
	if *db == nil {
		opened, err := store.Open(ctx, w.root)
		if err != nil {
			return err
		}
		*db = opened
	}
	if err := next(ctx, *db); err != nil {
		return fmt.Errorf("the database %s: %w", (*db).Path(), err)
	}
	return nil
}

// stillThere is an error if the file is not the one that was written, because somebody deleted it. SQLite
// does not notice that.
func stillThere(db *store.Store, file os.FileInfo) error {
	if db == nil {
		return nil
	}
	if now, err := os.Stat(db.Path()); err != nil || !os.SameFile(file, now) {
		return fmt.Errorf("the database %s was deleted in the meantime", db.Path())
	}
	return nil
}
