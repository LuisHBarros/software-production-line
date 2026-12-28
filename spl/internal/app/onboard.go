package app

import (
	"context"
	"errors"
)

// Onboarding is how far a project is before its first feature.
type Onboarding struct {
	File    string
	Decided bool
}

// ReadOnboarding looks at the project that has this directory.
func ReadOnboarding(ctx context.Context, directory string) (Onboarding, error) {
	return Onboarding{}, nil
}

// StartDiscovery starts the session that writes PROJECT.md.
func StartDiscovery(ctx context.Context, directory, spl string) (*Turn, error) {
	return nil, errors.New("not written yet")
}

// Setting is a line of PROJECT.md. The value is empty if it is missing.
type Setting struct{ Name, Value string }
