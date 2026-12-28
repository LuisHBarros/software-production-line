package app

import (
	"context"
	"errors"
)

// ConversationStart is what a person says to start a conversation about a feature. It has no arguments for the agent,
// because one of them could go on with another conversation.
type ConversationStart struct {
	Feature string // its directory, or empty if the branch says which one it is
	Agent   string // as after --agent, or empty
	Spl     string // the path of a program that does RunSession, which an adapter starts
}

// Conversation is the one in which a person and an agent work out the requirements and the plan of a feature: stages 0
// and 1.
type Conversation struct{}

// AboutConversation is what a person sees before the first session starts. It does not change.
type AboutConversation struct {
	Feature   string
	Tool      string
	Route     string   // the tool, the model and the effort, with the rule of each
	Fallbacks []string // they are only shown
	Warnings  []string // about the files with the rules
	// Screen says that the agent has no turns, so it gets the whole terminal.
	Screen bool
}

// Standing is where the conversation is.
type Standing struct {
	Stage string // 0-requirements or 1-plan, and empty if the plan is approved
	// What a person decides now, for ReadQuestion. Both are empty as long as something is missing.
	File, Of string
	Missing  string // what is missing before that, or why this stage is next
	// NeedsRequest says that the next message is the feature request.
	NeedsRequest bool
	Request      string // the words of the person that REQUIREMENTS.md has
	// Due says that there is something for the agent to do that it does not know yet: a stage, or a decision. Then the
	// person can go on without a message.
	Due bool
}

// OpenConversation gets a conversation ready with the route that PreviewRoute shows, and starts nothing.
func OpenConversation(ctx context.Context, directory string, start ConversationStart) (*Conversation, error) {
	return nil, errors.ErrUnsupported
}

// About is what the person sees before the first session starts.
func (c *Conversation) About() AboutConversation { return AboutConversation{} }

// Look says where the conversation is now, after its last turn or after a decision.
func (c *Conversation) Look(ctx context.Context) (Standing, error) {
	return Standing{}, errors.ErrUnsupported
}

// Send starts the next turn with what the person wrote.
func (c *Conversation) Send(ctx context.Context, text string) (*Turn, error) {
	return nil, errors.ErrUnsupported
}
