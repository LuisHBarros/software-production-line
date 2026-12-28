package app

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
)

// Turn is a turn of a conversation, from the message on, or a stage that a person follows in the same way.
type Turn struct {
	session *session.Session
	watcher *stageWatcher
	stage   string
	message string
	tells   string // the last commit of the files of its stage, whose decision the agent knows then

	seen    int
	answer  string   // the last thing that the agent said
	printed []string // what the adapter printed, as long as the agent said nothing
}

// Speaker is who says something in a conversation.
type Speaker string

// The speakers. What a tool does is about the agent.
const (
	Person  Speaker = "person" // whoever shows the conversation adds what they wrote
	Agent   Speaker = "agent"
	Tool    Speaker = "tool"
	Problem Speaker = "problem" // spl, about the turn
)

// Said is something that a person sees of a turn. The text can have several lines, and has no secret that spl knows. It is
// not safe for a terminal.
type Said struct {
	By   Speaker
	Text string
}

// Next has what was said since the last call. It waits for that, and is false once the turn is over.
func (t *Turn) Next(ctx context.Context) (said []Said, goesOn bool) {
	events, seen := t.session.Next(ctx, t.seen)
	t.seen = seen
	for _, event := range events {
		said = append(said, t.saidIn(event)...)
	}
	return said, len(events) > 0
}

func (t *Turn) saidIn(event session.Event) []Said {
	switch {
	case event.Agent != nil:
		return t.saidBy(*event.Agent)
	case event.Loop != nil && event.Loop.Kind == loop.Warning:
		return []Said{{Problem, event.Loop.Text}}
	case event.Loop != nil && event.Loop.Kind == loop.Result && event.Loop.Reason != "":
		return []Said{{Problem, event.Loop.Reason}}
	case event.Printed != nil && t.answer == "":
		t.printed = append(t.printed, *event.Printed)
	case event.End != nil:
		return t.ends(*event.End)
	}
	return nil
}

func (t *Turn) saidBy(event agents.Event) []Said {
	switch event.Event {
	case agents.Output:
		t.answer, t.printed = event.Text, nil
		return []Said{{Agent, event.Text}}
	case agents.Waiting:
		if strings.TrimSpace(event.Text) != strings.TrimSpace(t.answer) { // an agent can say its question too
			t.answer = event.Text
			return []Said{{Agent, event.Text}}
		}
	case agents.Tooling:
		if event.State == agents.Started {
			return []Said{{Tool, event.Name}}
		}
	case agents.Ended:
		if event.Cause != agents.None && event.Text != "" {
			return []Said{{Problem, string(event.Cause) + ": " + event.Text}}
		}
	}
	return nil
}

// ends has what is left to say. An adapter without events only prints, and after a failure that can be the reason.
func (t *Turn) ends(end session.End) (said []Said) {
	if text := strings.TrimSpace(strings.Join(t.printed, "\n")); text != "" && t.answer == "" {
		said = append(said, Said{Agent, text})
	}
	if end.Missed != nil {
		said = append(said, Said{Problem, "this turn is not recorded, or not all of it: " + end.Missed.Error()})
	}
	return said
}

// Heard waits for the end of the turn, and says if the agent got to its end. If it did not, nobody knows if it read the
// message.
func (t *Turn) Heard() bool { return t.session.Wait().Code == 0 }

// Failed is why spl does not accept what the agent left, or nil. It waits for the end of the turn.
func (t *Turn) Failed() error { return t.session.Wait().Failed }

// Stop ends all processes of the turn, and returns once they are gone.
func (t *Turn) Stop() error { return t.session.Stop() }

// OnScreen waits until the agent lets go of the terminal. A signal that would end spl ends the agent first.
func (t *Turn) OnScreen() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	over := make(chan struct{})
	defer close(over)
	go func() {
		select {
		case <-signals:
			t.session.Stop()
		case <-over:
		}
	}()
	t.session.Wait()
}
