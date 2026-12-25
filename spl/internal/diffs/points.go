// Package diffs has the points of a feature that a person compares, and the differences between two
// of them. It changes nothing in the repository.
package diffs

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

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
// root. Without a review or a verification there is no point for it, and without a feature, which is
// then empty, neither for the fixes.
func Points(root, feature string) ([]Point, error) {
	found, err := project.Find(root)
	if err != nil {
		return nil, err
	}
	base, err := found.Setting("Base branch")
	if err != nil {
		return nil, err
	}
	files := &artifacts.Feature{}
	if feature != "" {
		if files, err = readFeature(root, feature, found); err != nil {
			return nil, err
		}
	}
	state, err := gitx.Read(root, base, feature)
	if err != nil {
		return nil, err
	}

	start := Point{Kind: MergeBase, Label: "Merge base", SHA: state.MergeBase}
	if start.SHA == "" {
		start.Problem = "HEAD and the base branch " + base + " have no history in common"
	}
	points := []Point{start}
	repository := gitx.Repository{Root: root}
	if files.Review != nil {
		point, err := named(repository, Reviewed, "Reviewed commit", files.Review.ReviewedCommit)
		if err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	if files.Verification != nil {
		point, err := named(repository, Verified, "Verified commit", files.Verification.VerifiedCommit)
		if err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	fixes, err := fixes(repository, filepath.Base(feature))
	if err != nil {
		return nil, err
	}
	return append(append(points, fixes...),
		Point{Kind: Head, Label: "HEAD", SHA: state.Head},
		Point{Kind: Worktree, Label: "Worktree"}), nil
}

func readFeature(root, feature string, found *project.Project) (*artifacts.Feature, error) {
	learnings, err := found.Setting("Learnings")
	if err != nil {
		return nil, err
	}
	return artifacts.Read(root, feature, learnings)
}

// named is the point of a commit that a file names in the setting with this label.
func named(repository gitx.Repository, kind Kind, label string, commit artifacts.Value) (Point, error) {
	point := Point{Kind: kind, Label: label}
	place := fmt.Sprintf("%s:%d: ", commit.File, commit.Line)
	if commit.Text == "" {
		point.Problem = place + "the " + label + " is missing"
		return point, nil
	}
	var err error
	if point.SHA, err = repository.Full(commit.Text); point.SHA == "" {
		point.Problem = place + "there is no commit " + commit.Text
	}
	return point, err
}

// fixes has the points of the fix commits, the oldest first. The feature is the last part of its
// directory, as in the trailers.
func fixes(repository gitx.Repository, feature string) ([]Point, error) {
	commits, err := repository.Tagged()
	if err != nil {
		return nil, err
	}
	var points []Point
	for _, commit := range slices.Backward(commits) {
		if commit.Feature == feature && commit.Step == "fix" {
			points = append(points, Point{Kind: Fix, Label: commit.Task, SHA: commit.SHA})
		}
	}
	return points, nil
}
