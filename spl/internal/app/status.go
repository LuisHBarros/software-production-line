package app

import (
	"context"
	"errors"
)

// Status is where a project stands. Its JSON is what spl status --json prints.
type Status struct {
	Project string `json:"project"` // the name in the title of PROJECT.md, or the one of the directory
	Branch  string `json:"branch"`  // empty if HEAD is on no branch
	Feature string `json:"feature"` // its directory, relative to the root, or empty if there is none
	Next    *Next  `json:"next"`    // nil if a person has to choose the feature first
	// Features are the directories to choose from. It is empty if Next is there.
	Features []string `json:"features"`
}

// Next is what comes next for the feature. See workflow.NextAction.
type Next struct {
	Stage    string    `json:"stage"` // "2-test" or "decide", for example, and empty if nothing is left
	Task     string    `json:"task"`  // T03 or FIX-001, and empty if the stage has no task
	Reason   string    `json:"reason"`
	Blockers []Blocker `json:"blockers"`
}

// Blocker is something that stops the next action.
type Blocker struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// ReadStatus reads the status of the project that has this directory. The feature is its directory:
// absolute, or relative to the root of the project, as for ralph.sh. If it is empty, the branch says
// which one it is.
func ReadStatus(ctx context.Context, directory, feature string) (*Status, error) {
	return nil, errors.New("not implemented")
}
