// Package diffs has the points of a feature that a person compares, and the differences between two
// of them. It changes nothing in the repository.
package diffs

import "errors"

// Point is a version of the project: a commit or the worktree.
type Point struct {
	Kind  Kind
	Label string // for a person. More than one fix commit can have the same
	SHA   string // of the commit, and empty for the worktree
	// Problem says why the point cannot be compared, as "<file>:<line>: <text>" if a file is the reason,
	// and is empty if it can. An example is a review of a commit that is gone.
	Problem string
}

// Kind says what a point is.
type Kind string

// The kinds of points.
const (
	MergeBase Kind = "merge-base" // of HEAD and the base branch
	Reviewed  Kind = "reviewed"   // the commit in REVIEW.md
	Verified  Kind = "verified"   // the commit in VERIFICATION.md
	Fix       Kind = "fix"        // a commit with the trailer of a fix of the feature
	Head      Kind = "head"
	Worktree  Kind = "worktree" // the files as they are now, with those that Git does not track yet
)

// Points has the points of a feature, in the order of the constants above, and of the fix commits the
// oldest first. The root is the one of the worktree, and the feature is its directory, relative to the
// root. Without a review or a verification there is no point for it.
func Points(root, feature string) ([]Point, error) {
	return nil, errors.New("not implemented")
}
