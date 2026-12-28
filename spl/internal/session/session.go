// Package session starts, shows, answers and stops the sessions of spl: a stage, a turn of a conversation, or the loop
// with all of its sessions. The command line and the terminal interface use the same ones, and only one runs in a
// worktree at a time.
package session

import (
	"context"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

// Event is something that happens in a session. It has one of the last five fields. Everybody who listens gets the
// same ones, without the secrets that redact finds, and must not change what they point to.
type Event struct {
	At time.Time
	// The session of an agent that it is about, or that it follows. Both are empty in a loop before the first one, and
	// the task also in a stage that has none.
	Task, Stage string

	Agent *agents.Event // what the agent does
	Loop  *loop.Line    // what the loop does, if spl can record it, and what spl says in its place about a stage
	// A line that the adapter of a stage or a turn printed, which says again what the agent said. In a loop that nobody
	// sees otherwise, it is any line of its output, also of the checks and of the loop itself.
	Printed *string
	Missed  int  // how many earlier events are gone, because the listener came too late for them
	End     *End // always the last event
}

// End is how a session ended. By then all its processes are gone, unless Problem names some. That is so if somebody
// killed only the loop: its session goes on, and Stop ends it.
type End struct {
	Code    int   // of the adapter or the loop, as a shell shows it
	Stopped bool  // Stop was called before it ended
	Missed  error // why something is not in the database
	Problem error // what of the session is still there

	// Only of a stage.
	TimedOut bool  // it took longer than its Timeout, and was stopped
	Failed   error // why its watcher does not accept it. The exit code alone does not say it
}

// Session is a stage, a turn of a conversation or a loop, from its start on.
type Session struct {
	stage   *Stage // nil for a loop
	secrets *redact.Secrets
	ask     func()       // asks its processes to end
	clean   func() error // ends what a loop that was killed left behind. It is nil for a stage
	watcher Watcher
	asked   sync.Once
	stopped atomic.Bool
	late    atomic.Bool
	gone    chan struct{} // closed after the last event

	mutex   sync.Mutex
	changed chan struct{} // closed when there is a new event, and then there is another one
	events  []Event
	missing int // how many events before those are gone
	size    int // of the events
	id      string
	end     *End // nil while it runs
}

func newSession(stage *Stage, secrets *redact.Secrets) *Session {
	return &Session{stage: stage, secrets: secrets, watcher: nobody{}, gone: make(chan struct{}), changed: make(chan struct{})}
}

// Next has the events after the first ones, which the listener has seen already, and how many there are with them. It
// waits until there is one, and has none after the last one or once the context ends.
//
// A session keeps its events, so a listener can come at any time and see it from the start. One that goes away or takes
// long stops nothing.
func (s *Session) Next(ctx context.Context, seen int) (events []Event, now int) {
	for {
		s.mutex.Lock()
		all := s.missing + len(s.events)
		if seen < s.missing {
			events = append(events, Event{At: s.events[0].At, Missed: s.missing - max(seen, 0)})
		}
		if seen < all {
			events = append(events, s.events[max(seen-s.missing, 0):]...)
		}
		changed := s.changed
		s.mutex.Unlock()
		if len(events) > 0 {
			return events, all
		}
		select {
		case <-s.gone:
			return nil, seen
		case <-ctx.Done():
			return nil, seen
		case <-changed:
		}
	}
}

// ID is the one that the tool gave the session, to go on with the conversation. It is empty until the tool says it.
func (s *Session) ID() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.id
}

// IsLoop says if it is the loop, and not a stage or a turn.
func (s *Session) IsLoop() bool { return s.stage == nil }

// over says if everybody can have the last event, and another session can start.
func (s *Session) over() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.end != nil
}

// Wait waits until the session has ended.
func (s *Session) Wait() End {
	<-s.gone
	return *s.end
}

// Stop asks all processes of the session to end, kills those that take too long, and returns once they are gone. It is
// an error if one is still there. After the end of the session it does nothing, but for what a loop left that somebody
// else killed.
func (s *Session) Stop() error {
	s.asks(&s.stopped)
	problem := s.Wait().Problem
	if problem != nil && s.clean != nil {
		return s.clean()
	}
	return problem
}

// asks asks the processes to end, for the first reason that there is.
func (s *Session) asks(reason *atomic.Bool) {
	s.asked.Do(func() {
		reason.Store(true)
		s.ask()
	})
}

const (
	// most is how much the events of a session may take. Hours of work need much less.
	most = 64 << 20
	// aboutAnEvent is what one takes without its texts.
	aboutAnEvent = 300
)

func (e Event) size() int {
	size := aboutAnEvent
	if e.Agent != nil {
		size += len(e.Agent.Text) + len(e.Agent.Name) + len(e.Agent.State) + len(e.Agent.Session) + len(e.Agent.Model)
	}
	if e.Loop != nil {
		size += len(e.Loop.Text) + len(e.Loop.Reason)
	}
	if e.Printed != nil {
		size += len(*e.Printed)
	}
	return size
}

// add gives everybody an event.
func (s *Session) add(event Event) {
	id := ""
	if event.Agent != nil {
		id = event.Agent.Session
	}
	event = s.withoutSecrets(event)
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if event.Loop == nil && event.End == nil {
		s.watcher.Hears(event)
	}
	if id != "" {
		s.id = id
	}
	if event.End != nil {
		s.end = event.End
	}
	s.events = append(s.events, event)
	s.size += event.size()
	for s.size > most && len(s.events) > 1 {
		s.size -= s.events[0].size()
		s.events[0] = Event{} // its texts can go now
		s.events = s.events[1:]
		s.missing++
	}
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Session) withoutSecrets(event Event) Event {
	if event.Agent != nil {
		agent := *event.Agent
		cause := string(agent.Cause)
		for _, text := range []*string{&agent.Task, &agent.Stage, &agent.Session, &agent.Model, &agent.Name, &agent.State, &cause, &agent.Text} {
			*text = s.secrets.Text(*text)
		}
		agent.Cause = agents.Cause(cause)
		event.Agent = &agent
		event.Task, event.Stage = s.secrets.Text(event.Task), s.secrets.Text(event.Stage) // in a loop they can be the agent's
	}
	if event.Loop != nil {
		line := *event.Loop
		line.Text, line.Reason, line.Evidence = s.secrets.Text(line.Text), s.secrets.Text(line.Reason), s.secrets.Text(line.Evidence)
		event.Loop = &line
	}
	return event
}

// ends adds the last event, after those of the feed.
func (s *Session) ends(after *feed, end End) {
	s.add(Event{At: time.Now(), Task: after.task, Stage: after.stage, End: &end})
	close(s.gone)
}

// codeOf is an exit code as a shell shows it.
func codeOf(state syscall.WaitStatus) int {
	if state.Signaled() {
		return 128 + int(state.Signal())
	}
	return state.ExitStatus()
}
