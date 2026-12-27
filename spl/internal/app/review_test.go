package app_test

import (
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

const review = tips + "/REVIEW.md"

func TestReadReview(t *testing.T) {
	project := newRepo(t)
	project.write(review, "# Review\n\n- Reviewed commit: "+project.output("rev-parse", "main")+`

### R-001 — Split loses cents

- Severity: P1
- Decision: APPROVED
- File: bill.go:8

### R-002 — Twice

- Decision: PENDING
- Decision: REJECTED
- File: gone.go:1
- File: also-gone.go
`)
	project.write("bill.go", "// new\npackage bill\n")
	head := project.commit("fix: less")
	reviewed := app.Point{Name: "reviewed", Label: "Reviewed commit", SHA: project.output("rev-parse", "main")}
	got, err := app.ReadReview(t.Context(), project.root, tips, nil)
	expect(t, got, &app.Review{
		File: tips + "/REVIEW.md",

		Reviewed: reviewed, To: app.Point{Name: "head", Label: "HEAD", SHA: head},
		Findings: []app.Finding{
			{ID: "R-001", Title: "Split loses cents", Severity: "P1", Decision: "APPROVED", File: "bill.go:8",
				Place: app.Place{Path: "bill.go", Line: 8}, Stale: "bill.go changed, and line 8 is gone or different"},
			{ID: "R-002", Title: "Twice", Decision: "PENDING, REJECTED", File: "gone.go:1, also-gone.go",
				Stale: "the reviewed commit has no file gone.go"},
		},
	}, err)

	got, err = app.ReadReview(t.Context(), project.root, tips, &reviewed)
	if err != nil || got == nil || got.To != reviewed || got.Findings[0].Stale != "" {
		t.Errorf("compared with the reviewed commit the review is %+v, %v", got, err)
	}
}

// Before a review there are no findings, and that is no error.
func TestReadReviewWithoutOne(t *testing.T) {
	project := newRepo(t)
	if got, err := app.ReadReview(t.Context(), project.root, tips, nil); got == nil || err != nil {
		t.Errorf("the review of the fixture is %+v, %v", got, err)
	}
	project.remove(review)
	if got, err := app.ReadReview(t.Context(), project.root, tips, nil); got != nil || err != nil {
		t.Errorf("without a file the review is %+v, %v", got, err)
	}
}

func TestReadReviewOfAFeatureThatIsNotThere(t *testing.T) {
	project := newRepo(t)
	if _, err := app.ReadReview(t.Context(), project.root, "typo", nil); err == nil ||
		!strings.Contains(err.Error(), "there is no directory typo") {
		t.Errorf("the error is %v", err)
	}
}

func TestCompareAt(t *testing.T) {
	project := newRepo(t)
	head := app.Point{Name: "head", SHA: project.output("rev-parse", "HEAD")}
	files, err := app.CompareAt(t.Context(), project.root, head, app.Point{Name: "worktree"}, false,
		app.Place{Path: "bill.go", Line: 8})
	if err != nil || len(files) != 1 || len(files[0].Hunks) != 1 {
		t.Fatalf("the files are %+v, %v", files, err)
	}
	if got := files[0].Heading(); got != "unchanged bill.go" {
		t.Errorf("the title is %q", got)
	}
	want := app.Line{Sign: " ", Old: 8, New: 8, Text: "        parts[i] = total / people"}
	if got := files[0].Hunks[0].Lines[7]; got != want {
		t.Errorf("line 8 is %+v, want %+v", got, want)
	}
}
