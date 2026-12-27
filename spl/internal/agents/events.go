package agents

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

// EventsVariable is the file that an adapter wants the events of a session in. Without it nobody asks.
const EventsVariable = "PL_SESSION_FILE"

// Event is a line of that file in JSON: something that a session does, the same for every tool. A field that has
// nothing to say is not in the line.
type Event struct {
	Version int    `json:"v"` // set by whoever writes the line
	Event   string `json:"event"`
	Task    string `json:"task,omitzero"` // of the session. All sessions of a loop write to one file
	Stage   string `json:"stage,omitzero"`
	Session string `json:"session,omitzero"` // the ID that the tool gave it, to go on with it
	Model   string `json:"model,omitzero"`   // as the tool reports it
	Name    string `json:"name,omitzero"`    // of a tool of the agent, as the agent calls it
	State   string `json:"state,omitzero"`
	// The tokens are nil if nobody knows them.
	TokensIn  *int64 `json:"tokens_in,omitzero"`
	TokensOut *int64 `json:"tokens_out,omitzero"`
	Cause     Cause  `json:"cause,omitzero"`
	Text      string `json:"text,omitzero"`
}

// ReadEvent reads a line of that file. It is false if spl does not know the event, or if the line is none: after a full
// disk one can be cut. A cause that spl does not know is Unknown.
func ReadEvent(line []byte) (event Event, ok bool) {
	if json.Unmarshal(line, &event) != nil || event.Version != 1 {
		return Event{}, false
	}
	switch event.Event {
	case Started, Output, Tooling, Waiting, Used:
		return event, true
	case Ended:
		if !slices.Contains(causes, event.Cause) {
			event.Cause = Unknown
		}
		return event, true
	}
	return Event{}, false
}

// The events, and the states of a tool.
const (
	Started = "started" // also a state
	Output  = "output"
	Tooling = "tool"
	Waiting = "waiting"
	Used    = "usage"
	Ended   = "ended" // also a state
)

// listener turns what an agent prints for programs into events. It only listens: format decides what a person sees.
type listener interface {
	// hear takes a line with an object in JSON. It is false if the line is not one of this format.
	hear(line []byte) (events []Event, ok bool)
	// ending is what the agent has said about the end so far.
	ending() outcome
}

// outcome is how a session ended as the agent says it.
type outcome struct {
	finished bool   // the agent said that it is done, after everything else
	question string // that nobody has answered
	cause    Cause  // of a failure, or empty if the agent spoke of none
	text     string // about the failure
}

// listeners has the one of each agent.
var listeners = map[string]func() listener{
	"claude": func() listener { return &claudeEvents{running: map[string]string{}} },
	"codex":  func() listener { return &codexEvents{running: map[string]bool{}} },
}

// closing are the last events of a session.
func closing(how result, said outcome, usage Usage) []Event {
	var events []Event
	cause := how.cause(said)
	if said.question != "" && cause == None {
		events = append(events, Event{Event: Waiting, Text: said.question})
	}
	if usage.TokensIn != nil || usage.TokensOut != nil {
		events = append(events, Event{Event: Used, TokensIn: usage.TokensIn, TokensOut: usage.TokensOut})
	}
	text := said.text
	if how.problem != nil {
		text = how.problem.Error()
	}
	return append(events, Event{Event: Ended, Cause: cause, Text: text})
}

// cause is why the session ended. A signal comes first, because nothing may go on by itself after it.
func (r result) cause(said outcome) Cause {
	well := r.Code == 0 && said.cause == ""
	switch {
	case well && !r.stopped:
		return None
	case r.stopped || r.bySignal():
		return Cancelled
	case said.cause != "":
		return said.cause
	}
	return Unknown
}

// bySignal says if the exit code is the one of a signal that asks a program to end. An agent can also catch the
// signal and end with that code itself. SIGKILL is not one of them: the system uses it too.
func (r result) bySignal() bool {
	switch syscall.Signal(r.Code - 128) {
	case syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM:
		return true
	}
	return false
}

// late is how long a signal can need to reach spl after the agent has ended of it. Ctrl+C goes to both.
const late = 100 * time.Millisecond

// cancelled says if spl got a signal that asks it to end, before the agent finished its work. Only the events ask.
func (r *recorder) cancelled(how End, stopped <-chan struct{}) bool {
	if r == nil || how.Code == 0 && r.ending().finished {
		return false
	}
	select {
	case <-stopped:
		return true
	case <-time.After(late):
		return false
	}
}

// longestText is how much of a text an event has.
const longestText = 1 << 20

// recorder writes the events of a session. A nil recorder is for nobody.
type recorder struct {
	listener
	task, stage string // of the session, for every line
	file        *os.File
	cut         bool        // the last line in the file has no end
	problem     func(error) // is told once, and then nothing is written any more
}

// record opens the file for the events, if somebody wants them. It is nil if there is no place for them.
func (s Session) record() *recorder {
	if s.Events == "" {
		return nil
	}
	problem := func(err error) {
		// The file can be gone if the loop was killed, and then nobody wants the events.
		if !errors.Is(err, os.ErrNotExist) {
			s.say("warning: the events of this session are not complete: %v", err)
		}
	}
	file, err := os.OpenFile(s.Events, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		problem(err)
		return nil
	}
	return &recorder{listener: listeners[s.Tool](), task: s.Task, stage: s.Stage, file: file, cut: isCut(file), problem: problem}
}

// isCut says if the last line of a file has no end, for example because the disk was full. What is no file, such as
// a pipe, has none.
func isCut(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false
	}
	reader, err := os.Open(file.Name())
	if err != nil {
		return false
	}
	defer reader.Close()
	last := make([]byte, 1)
	_, err = reader.ReadAt(last, info.Size()-1)
	return err == nil && last[0] != '\n'
}

// add writes a line for each event in one step, so that a reader never sees a part of one.
func (r *recorder) add(events ...Event) {
	for _, event := range events {
		if r == nil || r.file == nil {
			return
		}
		event.Version, event.Task, event.Stage = 1, r.task, r.stage
		if len(event.Text) > longestText {
			event.Text = strings.ToValidUTF8(event.Text[:longestText], "") // without a part of a character
		}
		line, err := json.Marshal(event, jsontext.AllowInvalidUTF8(true))
		if err == nil {
			if r.cut {
				line = append([]byte{'\n'}, line...)
			}
			_, err = r.file.Write(append(line, '\n'))
			r.cut = false
		}
		if err != nil {
			r.close()
			r.problem(err)
		}
	}
}

// says adds what the agent said, without the end of the line.
func (r *recorder) says(text string) {
	if text = strings.TrimRight(text, "\r\n"); text != "" {
		r.add(Event{Event: Output, Text: text})
	}
}

// object adds what a line with an object in JSON says.
func (r *recorder) object(line []byte) {
	if r == nil {
		return
	}
	if events, ok := r.hear(line); ok {
		r.add(events...)
	} else if line[len(line)-1] == '\n' || jsontext.Value(line).IsValid() {
		r.says(string(line)) // and not a line that the agent could not finish
	}
}

func (r *recorder) close() {
	if r != nil && r.file != nil {
		r.file.Close()
		r.file = nil
	}
}
