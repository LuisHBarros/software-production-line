package app

import "context"

// Turn is a turn of a conversation, from the message on.
type Turn struct{}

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
func (t *Turn) Next(ctx context.Context) (said []Said, goesOn bool) { return nil, false }

// Heard waits for the end of the turn, and says if the agent got to its end.
func (t *Turn) Heard() bool { return false }

// Stop ends all processes of the turn, and returns once they are gone.
func (t *Turn) Stop() error { return nil }
