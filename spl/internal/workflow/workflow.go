// Package workflow works out what comes next for a feature, and what stops it. It decides from Git
// and the files of the project alone, and changes nothing.
package workflow

import (
	"context"
	"errors"
)

// The stages that Next answers with, apart from the ones that have a number in the README.
const (
	Discovery = "project-discovery" // the skill that writes PROJECT.md
	Decide    = "decide"            // a person has to approve or decide something
	Nothing   = ""                  // nothing is left
)

// The numbered stages.
const (
	Requirements  = "0-requirements"
	Plan          = "1-plan"
	Test          = "2-test"
	Build         = "3-build"
	Review        = "4-review"
	FixPlanning   = "5-fix-planning"
	FixExecution  = "6-fix-execution"
	Verification  = "7-verification"
	Learn         = "8-learn"
	ApplyLearning = "9-apply-learnings"
)

// Service answers for one worktree.
type Service struct {
	Root string // the root of the worktree
}

// NextAction is what comes next.
type NextAction struct {
	Stage    string    // one of the constants above
	Task     string    // T03 or FIX-001, and empty if the stage has no task
	Reason   string    // why this is next: "<file>:<line>: <text>", without the line if the file is missing
	Blockers []Blocker // what stops it, in the order in which the loop would find it
}

// Blocker is something that stops the next action, and only that one. A changed file, for example,
// stops the loop, but not a review.
type Blocker struct {
	Kind   BlockerKind
	Reason string // like the one of NextAction
}

// BlockerKind says what has to change before the next action.
type BlockerKind string

// The kinds of blockers.
const (
	Locked      BlockerKind = "locked"      // a loop is running
	Detached    BlockerKind = "detached"    // HEAD is on no branch
	Uncommitted BlockerKind = "uncommitted" // an artifact is not in Git
	Protected   BlockerKind = "protected"   // the base branch or a protected one
	Changed     BlockerKind = "changed"     // tracked files have changes
	Sources     BlockerKind = "sources"     // PROJECT.md describes an older project
	Stopped     BlockerKind = "stopped"     // the loop waits for a person
	Dependency  BlockerKind = "dependency"  // the task needs another one that is open
	Finding     BlockerKind = "finding"     // the fix is for a finding that is not approved
)

// Next is the next action for a feature. The feature is its directory, relative to the root.
//
// It runs no check and no test, so it cannot tell that the loop will stop because one fails.
// Without an approved PROJECT.md it looks for no blockers, because its settings name the branches.
func (s *Service) Next(ctx context.Context, feature string) (NextAction, error) {
	return NextAction{}, errors.New("not implemented")
}
