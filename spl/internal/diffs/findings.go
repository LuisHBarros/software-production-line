package diffs

import "github.com/LuisHBarros/software-production-line/spl/internal/artifacts"

// Place is a line of a file in the reviewed commit.
type Place struct {
	Path string // from the root
	Line int    // 0 if the finding names only the file
}

// Finding is a finding of a review, and what became of its place.
type Finding struct {
	artifacts.Finding
	// Place is what CompareAt can show: the first one that the finding names and that is still there. Its
	// path is empty if there is none.
	Place Place
	// Stale says why the finding may no longer be right: a file that it names changed after the review,
	// or its line cannot be found. It is empty if neither is so.
	Stale string
}

// Findings has the findings in the REVIEW.md of a feature, compared with a later point. The first point
// is the reviewed commit. If that has a problem, every finding is stale.
func Findings(root, feature string, reviewed, to Point) ([]Finding, error) { return nil, nil }

// Line is the number that a line of the old version has in the new one, and 0 if it changed or is gone.
func (f File) Line(old int) int { return 0 }

// CompareAt is Compare with the lines around a place of the first point, also if they are the same in
// both, or if the whole file is.
func CompareAt(root string, from, to Point, options Options, place Place) ([]File, error) {
	return nil, nil
}
