package session

import (
	"fmt"
	"sync"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// often is how long an event of an agent waits at most until spl looks for it.
const often = 100 * time.Millisecond

// patience is how long an event of an agent waits for the loop to say that its session has started. It is much longer
// than spl needs to hear that.
const patience = 5 * time.Second

// feed turns what the agents of a session write into its file, and what the loop does, into the events of the session.
type feed struct {
	session  *Session
	file     *store.PrivateFile // or nil
	loop     bool
	recorded bool // spl hears what the loop does
	patience time.Duration
	name     // of the session that runs, or that ran last

	mutex sync.Mutex
	lines []heard
	size  int   // of the lines that the loop printed among them
	gap   int   // how many of those are left out since there were too many
	live  *live // for what a loop prints, without its secrets. Nil until it does

	// Those of an agent that nobody has got yet. In a loop all its sessions write to the same file. The loop says when it
	// starts one, but spl can read that later than the first lines of its agent.
	held  []said
	known map[name]bool // the sessions that the loop has started
	ended bool          // the agent of the last one has said its last word

	last    chan struct{} // closed when nothing more comes
	written chan struct{} // closed when everything is an event
}

// name is what tells the sessions of a loop apart. It is empty if an adapter does not say it.
type name struct{ task, stage string }

// said is an event of an agent, and when spl has read it.
type said struct {
	at    time.Time
	event agents.Event
}

// heard is an event of the loop, or a line that it printed.
type heard struct {
	at      time.Time
	line    *loop.Line
	printed *string
	gap     bool // the line says that others are left out
}

// aboutALine is what a line that waits takes without its text.
const aboutALine = 100

// tooFast is in place of the lines that a loop prints from then on, until its next session.
const tooFast = "[the lines from here on are left out, because they came faster than spl could read them]"

// newFeed makes the feed of a session. Recorded says if spl hears what a loop does.
func newFeed(session *Session, file *store.PrivateFile, recorded bool) *feed {
	f := &feed{session: session, file: file, loop: session.stage == nil, recorded: recorded, patience: patience,
		known: map[name]bool{}, last: make(chan struct{}), written: make(chan struct{})}
	if f.loop {
		f.ended = true // whatever comes is for the first session
	} else {
		f.name = name{session.stage.Task, session.stage.Stage}
	}
	return f
}

// hears takes an event of the loop, and never waits.
func (f *feed) hears(at time.Time, line loop.Line) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if line.Kind == loop.Session {
		f.goesOn()
	}
	f.lines = append(f.lines, heard{at: at, line: &line})
}

// goesOn ends a gap. The caller has the mutex.
func (f *feed) goesOn() {
	if f.gap > 0 {
		text := fmt.Sprintf("[%d lines are left out]", f.gap)
		f.lines, f.gap = append(f.lines, heard{printed: &text}), 0
	}
}

// prints takes a line that the loop, or something that it runs, printed. It never waits either, because the loop would
// wait too. If too many of them wait, it takes no more until the next session: something that never stops printing would
// fill the memory, and after a gap nobody could tell the rest of a private key.
func (f *feed) prints(line string) {
	if len(line) > longestLine {
		line = leftOut(len(line))
	}
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.size += len(line) + aboutALine; f.gap > 0 || f.size > most {
		if f.gap++; f.gap == 1 {
			f.lines = append(f.lines, heard{gap: true})
		}
		return
	}
	f.lines = append(f.lines, heard{printed: &line})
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
			if f.live != nil {
				f.live.to.Close()
			}
			f.agents(true)
			return
		}
	}
}

// finish waits until everything that is there is an event.
func (f *feed) finish() {
	f.mutex.Lock()
	f.goesOn()
	f.mutex.Unlock()
	close(f.last)
	<-f.written
}

// passes adds what came since the last time.
func (f *feed) passes() {
	// Before the file, because everything that the agent wrote before one of these is in it by then.
	f.mutex.Lock()
	lines := f.lines
	f.lines, f.size = nil, 0
	f.mutex.Unlock()
	f.reads()
	if len(lines) == 0 {
		f.flush() // so that a person sees the last lines too
	}
	for _, one := range lines {
		f.agents(false)
		if one.gap {
			f.breaks()
			continue
		}
		if one.printed != nil {
			f.shows(*one.printed)
			continue
		}
		if one.line.Kind == loop.Session {
			f.flush() // what was held back is of the session before
			f.name, f.ended = name{one.line.Task, one.line.Stage}, false
			f.known[f.name] = true
		}
		f.session.add(Event{At: one.at, Task: f.task, Stage: f.stage, Loop: one.line})
	}
	f.agents(false)
}

// reads takes the events of the agents from their file.
func (f *feed) reads() {
	if f.file == nil {
		return
	}
	now := time.Now()
	for _, text := range f.file.Next() {
		if event, ok := agents.ReadEvent([]byte(text)); ok {
			f.held = append(f.held, said{now, event})
		}
	}
}

// agents adds the events of agents whose session has started, or all that are there.
func (f *feed) agents(all bool) {
	for len(f.held) > 0 && (all || f.canGo(f.held[0])) {
		event := f.held[0].event
		f.held = f.held[1:]
		of := f.of(event)
		if of == f.name {
			f.ended = f.loop && event.Event == agents.Ended
		} else if !f.recorded {
			f.name = of // nobody else says that it has started
		}
		f.session.add(Event{At: time.Now(), Task: of.task, Stage: of.stage, Agent: &event})
	}
}

// of is the session of an event. One that does not say it is about the last one.
func (f *feed) of(event agents.Event) name {
	if f.loop && event.Stage != "" {
		return name{event.Task, event.Stage}
	}
	return f.name
}

// canGo says if the loop has started the session of an event, as far as spl can know that.
func (f *feed) canGo(one said) bool {
	of := f.of(one.event)
	switch {
	case !f.loop || !f.recorded || time.Since(one.at) >= f.patience:
		return true
	case of == f.name:
		return !f.ended
	}
	return f.known[of]
}

// shows adds a line that a loop printed. The writer can hold it back, because a secret can go over more than one.
func (f *feed) shows(line string) {
	if f.live == nil {
		f.live = &live{to: f.session.secrets.NewWriter(&printed{session: f.session, of: &f.name})}
	}
	f.live.Write([]byte(line + "\n"))
}

// breaks says that lines are missing. What comes after them has nothing to do with what came before.
func (f *feed) breaks() {
	if f.live != nil {
		f.live.to.Close()
		f.live = nil
	}
	f.shows(tooFast)
}

// flush adds the lines that the writer holds back.
func (f *feed) flush() {
	if f.live != nil {
		f.live.to.Flush()
	}
}
