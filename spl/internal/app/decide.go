package app

import (
	"context"
	"errors"
)

// Question is something that a person decides, with the files that the decision commits, as they are shown for it.
type Question struct {
	What    string // "the plan of tips", for example
	Value   string // the one of now
	Note    string // what the person has to know before, or empty
	Choices []Choice
	Files   []ShownFile // the first one has the decision
}

// Choice is a value that a person can give.
type Choice struct {
	Value       string // PROPOSED asks for changes
	NeedsReason bool
}

// ShownFile is a file as the person sees it.
type ShownFile struct {
	Name string // from the root of the project
	Text string
	Line int // the one with the decision, or 0
}

// Decided is a decision that is in Git.
type Decided struct {
	What string // "approve the plan of tips", for example
	SHA  string
}

// ErrChanged says that a file is not as it was shown, so nothing was decided.
var ErrChanged = errors.New("changed since it was shown")

// MayDecide is an error unless a person can have pressed the key. No setting turns this off.
func MayDecide() error { return nil }

// ReadQuestion reads what a person decides in a file: its Status, or the finding or learning with this ID. The file is
// relative to the root of the project that has the directory.
func ReadQuestion(ctx context.Context, directory, file, of string) (*Question, error) {
	return nil, errors.New("not written yet")
}

// Decide writes the decision and commits the files of the question, if they are still as they were shown.
func (q *Question) Decide(ctx context.Context, value, reason string) (*Decided, error) {
	return nil, errors.New("not written yet")
}
