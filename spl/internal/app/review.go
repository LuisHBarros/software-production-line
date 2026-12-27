package app

import (
	"context"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
)

// Review is what the review of a feature found, compared with a later point.
type Review struct {
	File         string // from the root of the project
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
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	if feature, err = inside(root, feature); err != nil {
		return nil, err
	}
	points, err := pointsOf(root, feature)
	if err != nil {
		return nil, err
	}
	named := func(kind diffs.Kind) int {
		return slices.IndexFunc(points, func(p Point) bool { return p.Name == string(kind) })
	}
	reviewed := named(diffs.Reviewed)
	if reviewed < 0 {
		return nil, nil
	}
	if to == nil {
		to = &points[named(diffs.Head)]
	}
	review := &Review{File: feature + "/" + reviewName, Reviewed: points[reviewed], To: *to}
	found, err := diffs.Findings(root, feature, review.Reviewed.asDiffs(), to.asDiffs())
	for _, finding := range found {
		review.Findings = append(review.Findings, Finding{
			ID: finding.ID, Title: finding.Title, Severity: oneLine(finding.Severity.Text),
			Decision: oneLine(finding.Decision.Text), File: oneLine(finding.File.Text),
			Place: Place(finding.Place), Stale: oneLine(finding.Stale),
		})
	}
	return review, err
}

// oneLine is a value that a file can have more than once.
func oneLine(text string) string { return strings.ReplaceAll(text, "\n", ", ") }

// CompareAt is Compare with the lines around a place of the first point, also if they did not change.
func CompareAt(ctx context.Context, directory string, from, to Point, ignoreSpace bool, place Place) ([]File, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	found, err := diffs.CompareAt(root, from.asDiffs(), to.asDiffs(), diffs.Options{IgnoreSpace: ignoreSpace},
		diffs.Place(place))
	return newFiles(found), err
}
