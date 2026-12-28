package app

import (
	"context"
	"errors"
)

// NextStep is what Continue does next for a feature.
type NextStep struct {
	Status *Status // as it is now
	// Sessions are how the sessions would start that Continue can start now, in their order. There is none if something
	// blocks the next action, and if that is no session of its own.
	Sessions []RoutePreview
	Warnings []string // what a person has to know before that
}

// ErrMoved says that the project is not as it was when the person said yes.
var ErrMoved = errors.New("the project changed since this was shown")

// IsSession says if a session of an agent does this without a conversation: the loop, or a stage beside it.
func (n *Next) IsSession() bool { return false }

// PlanNext looks at the next action for a feature, and starts nothing.
func PlanNext(ctx context.Context, directory, feature string) (*NextStep, error) {
	return nil, errors.ErrUnsupported
}

// Start starts what was planned.
func (s *NextStep) Start(ctx context.Context, spl string) (*Session, error) {
	return nil, errors.ErrUnsupported
}
