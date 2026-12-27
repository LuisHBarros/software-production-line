package session

import (
	"sync"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// often is how long an event of an agent waits at most until spl looks for it.
const often = 100 * time.Millisecond

// feed turns what the agents of a session write into its file, and what the loop does, into the events of the session.
type feed struct {
	patience    time.Duration
	session     *Session
	file        *store.PrivateFile // or nil
	loop        bool
	task, stage string // of the session that runs, or that ran last

	mutex sync.Mutex
	lines []heard

	// Those of an agent that nobody has got yet. In a loop all its sessions write to the same file, and a line does not say
	// which one did. The loop says so when it starts one, but spl can read that later than the first lines of its agent.
	held  []agents.Event
	ended bool // the agent of the last session has said its last word

	last    chan struct{} // closed when nothing more comes
	written chan struct{} // closed when everything is an event
}

// heard is an event of the loop.
type heard struct {
	at   time.Time
	line loop.Line
}

// recorded says if spl hears what the loop does.
func newFeed(session *Session, file *store.PrivateFile, recorded bool) *feed {
	f := &feed{session: session, file: file, loop: session.stage == nil, last: make(chan struct{}), written: make(chan struct{})}
	if f.loop {
		f.ended = true // whatever comes is for the first session
	} else {
		f.task, f.stage = session.stage.Task, session.stage.Stage
	}
	return f
}

// hears takes an event of the loop, and never waits.
func (f *feed) hears(at time.Time, line loop.Line) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.lines = append(f.lines, heard{at, line})
}

func (f *feed) run() {
	defer close(f.written)
	ticker := time.NewTicker(often)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			f.passes()
		case <-f.last:
			f.passes()
			f.agents(true)
			return
		}
	}
}

// finish waits until everything that is there is an event.
func (f *feed) finish() {
	close(f.last)
	<-f.written
}

// passes adds what came since the last time.
func (f *feed) passes() {
	// Before the file, because everything that the agent wrote before one of these is in it by then.
	f.mutex.Lock()
	lines := f.lines
	f.lines = nil
	f.mutex.Unlock()
	if f.file != nil {
		for _, text := range f.file.Next() {
			if event, ok := agents.ReadEvent([]byte(text)); ok {
				f.held = append(f.held, event)
			}
		}
	}
	for _, one := range lines {
		f.agents(false)
		if one.line.Kind == loop.Session {
			f.task, f.stage, f.ended = one.line.Task, one.line.Stage, false
		}
		f.session.add(Event{At: one.at, Task: f.task, Stage: f.stage, Loop: &one.line})
	}
	f.agents(false)
}

// agents adds the events of the agent that runs, or all that are there.
func (f *feed) agents(all bool) {
	for len(f.held) > 0 && (all || !f.ended) {
		event := f.held[0]
		f.held = f.held[1:]
		f.ended = f.loop && event.Event == agents.Ended
		f.session.add(Event{At: time.Now(), Task: f.task, Stage: f.stage, Agent: &event})
	}
}
