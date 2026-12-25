package app

import "context"

// Review is what the review of a feature found, compared with a later point.
type Review struct {
	Reviewed, To Point
	Findings     []Finding
}

// Finding is a finding of a review. See diffs.Finding.
type Finding struct {
	ID, Title string
	// As REVIEW.md has them, and empty if it does not.
	Severity, Decision, File string

	Place Place  // where CompareAt shows it. The path is empty if it cannot
	Stale string // why it may no longer be right, and empty if nothing says so
}

// Place is a line of a file in the reviewed commit. The line is 0 if the finding names only the file.
type Place struct {
	Path string
	Line int
}

// ReadReview has the findings of a feature, and compares them with a point, or with HEAD if that is nil.
// The feature is its directory, relative to the root. It returns nil if there is no review.
func ReadReview(ctx context.Context, directory, feature string, to *Point) (*Review, error) {
	return nil, nil
}

// CompareAt is Compare with the lines around a place of the first point, also if they did not change.
func CompareAt(ctx context.Context, directory string, from, to Point, ignoreSpace bool, place Place) ([]File, error) {
	return nil, nil
}
