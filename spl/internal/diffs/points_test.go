package diffs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	branch   = "feature/x" // the one of testrepo.New
	feature  = ".production-line/features/tips"
	review   = feature + "/REVIEW.md"
	verified = feature + "/VERIFICATION.md"
	noCommit = "0123456789abcdef0123456789abcdef01234567"
)

// git runs Git in a directory and returns what it prints.
func git(t *testing.T, directory string, args ...string) string {
	t.Helper()
	cmd, err := gitx.Command(directory, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write makes a file with its directories.
func write(t *testing.T, root, path, text string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commit commits everything, also without changes, and returns the SHA.
func commit(t *testing.T, root, message string) string {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", message)
	return git(t, root, "rev-parse", "HEAD")
}

// tagged is a commit with a trailer.
func tagged(t *testing.T, root, trailer string) string {
	t.Helper()
	return commit(t, root, "work\n\nProduction-Line: "+trailer)
}

func points(t *testing.T, root string) []diffs.Point {
	t.Helper()
	found, err := diffs.Points(root, feature)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func expectPoints(t *testing.T, got, want []diffs.Point) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the points are\n%+v\nwant\n%+v", got, want)
	}
}

// point is the one of this kind.
func point(t *testing.T, all []diffs.Point, kind diffs.Kind) diffs.Point {
	t.Helper()
	for _, point := range all {
		if point.Kind == kind {
			return point
		}
	}
	t.Fatalf("there is no point %s in %+v", kind, all)
	return diffs.Point{}
}

var worktree = diffs.Point{Kind: diffs.Worktree, Label: "Worktree"}

func TestPointsOfAFeature(t *testing.T) {
	root := testrepo.New(t, "go")
	base := git(t, root, "rev-parse", "main")
	reviewed := git(t, root, "rev-parse", "main~1") // the fixture names it
	tagged(t, root, "tips/T01 build")
	tagged(t, root, "tips/FIX-001 test")
	first := tagged(t, root, "tips/FIX-001 fix")
	tagged(t, root, "other/FIX-001 fix")
	git(t, root, "switch", "-qc", "task")
	merged := tagged(t, root, "tips/FIX-002 fix")
	git(t, root, "switch", "-q", branch)
	git(t, root, "merge", "-q", "--no-ff", "-m", "merge", "task")
	again := tagged(t, root, "tips/FIX-001 fix")
	write(t, root, verified, "# Verification\n\n- Verified commit: `"+again+"`\n")
	commit(t, root, "Production-Line: tips/FIX-003 fix\n\nThis is only in the text.")
	write(t, root, "bill.go", "package bill\n")

	want := []diffs.Point{
		{Kind: diffs.MergeBase, Label: "Merge base", SHA: base},
		{Kind: diffs.Reviewed, Label: "Reviewed commit", SHA: reviewed},
		{Kind: diffs.Verified, Label: "Verified commit", SHA: again},
		{Kind: diffs.Fix, Label: "FIX-001", SHA: first},
		{Kind: diffs.Fix, Label: "FIX-002", SHA: merged},
		{Kind: diffs.Fix, Label: "FIX-001", SHA: again},
		{Kind: diffs.Head, Label: "HEAD", SHA: git(t, root, "rev-parse", "HEAD")},
		worktree,
	}
	expectPoints(t, points(t, root), want)

	// An absolute path is the same feature, and the settings of Git for a search change nothing.
	git(t, root, "config", "grep.patternType", "perl")
	git(t, root, "config", "log.showSignature", "true")
	found, err := diffs.Points(root, filepath.Join(root, feature))
	if err != nil {
		t.Fatal(err)
	}
	expectPoints(t, found, want)
}

func TestFixesStayPointsOnTheBaseBranch(t *testing.T) {
	root := testrepo.New(t, "go")
	fix := commit(t, root, "work\n\nproduction-line: tips/FIX-001 fix") // the case does not matter to Git
	git(t, root, "switch", "-q", "main")
	git(t, root, "merge", "-q", "--no-ff", "-m", "merge", branch)

	found := points(t, root)

	want := diffs.Point{Kind: diffs.Fix, Label: "FIX-001", SHA: fix}
	if got := point(t, found, diffs.Fix); got != want {
		t.Errorf("the fix is %+v, want %+v", got, want)
	}
	if base, head := point(t, found, diffs.MergeBase), point(t, found, diffs.Head); base.SHA != head.SHA {
		t.Errorf("the merge base is %s, want HEAD, %s", base.SHA, head.SHA)
	}
}

// The clock of another computer can be wrong, so the dates do not say which commit is older.
func TestAFixComesAfterTheOnesBelowIt(t *testing.T) {
	root := testrepo.New(t, "go")
	first := tagged(t, root, "tips/FIX-001 fix")
	git(t, root, "switch", "-qc", "task")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T00:00:00Z")
	second := tagged(t, root, "tips/FIX-002 fix")
	os.Unsetenv("GIT_COMMITTER_DATE")
	git(t, root, "switch", "-q", branch)
	commit(t, root, "something else")
	git(t, root, "merge", "-q", "--no-ff", "-m", "merge", "task")

	var found []string
	for _, point := range points(t, root) {
		if point.Kind == diffs.Fix {
			found = append(found, point.SHA)
		}
	}
	if want := []string{first, second}; !slices.Equal(found, want) {
		t.Errorf("the fixes are %q, want %q", found, want)
	}
}

func TestPointsWithoutAReview(t *testing.T) {
	root := testrepo.New(t, "go")
	git(t, root, "rm", "-q", review)
	head := commit(t, root, "no review")
	expectPoints(t, points(t, root), []diffs.Point{
		{Kind: diffs.MergeBase, Label: "Merge base", SHA: git(t, root, "rev-parse", "main")},
		{Kind: diffs.Head, Label: "HEAD", SHA: head},
		worktree,
	})
}

// What is beside PROJECT.md is not a review of nothing.
func TestPointsWithoutAFeature(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "REVIEW.md", "- Reviewed commit: "+noCommit+"\n")
	head := tagged(t, root, "tips/FIX-001 fix")
	found, err := diffs.Points(root, "")
	if err != nil {
		t.Fatal(err)
	}
	expectPoints(t, found, []diffs.Point{
		{Kind: diffs.MergeBase, Label: "Merge base", SHA: git(t, root, "rev-parse", "main")},
		{Kind: diffs.Head, Label: "HEAD", SHA: head},
		worktree,
	})
}

// A short SHA of a commit is enough, and the point has the full one.
func TestAPointHasTheFullSHA(t *testing.T) {
	root := testrepo.New(t, "go")
	head := git(t, root, "rev-parse", "HEAD")
	write(t, root, review, "- Reviewed commit: "+head[:8]+"\n")
	if got := point(t, points(t, root), diffs.Reviewed); got.SHA != head || got.Problem != "" {
		t.Errorf("the reviewed commit is %+v, want %s", got, head)
	}
}

func TestAPointThatCannotBeCompared(t *testing.T) {
	root := testrepo.New(t, "go")
	blob := git(t, root, "rev-parse", "HEAD:bill.go")
	for text, problem := range map[string]string{
		"# Review\n\n- Reviewed commit: " + noCommit: review + ":3: there is no commit " + noCommit,
		"- Reviewed commit: <full SHA>":              review + ":1: the Reviewed commit is missing",
		"- Reviewed commit: --all":                   review + ":1: there is no commit --all",
		"- Reviewed commit: " + blob:                 review + ":1: there is no commit " + blob,
		"# Review":                                   review + ":1: the Reviewed commit is missing",
	} {
		write(t, root, review, text+"\n")
		want := diffs.Point{Kind: diffs.Reviewed, Label: "Reviewed commit", Problem: problem}
		if got := point(t, points(t, root), diffs.Reviewed); got != want {
			t.Errorf("%q: the point is %+v, want %+v", text, got, want)
		}
	}

	write(t, root, verified, "- Verified commit: "+noCommit+"\n")
	want := diffs.Point{Kind: diffs.Verified, Label: "Verified commit",
		Problem: verified + ":1: there is no commit " + noCommit}
	if got := point(t, points(t, root), diffs.Verified); got != want {
		t.Errorf("the verified commit is %+v, want %+v", got, want)
	}

	commit(t, root, "the review")
	git(t, root, "switch", "-q", "--orphan", "alone")
	git(t, root, "checkout", "-q", "main", "--", ".")
	commit(t, root, "no history in common")
	want = diffs.Point{Kind: diffs.MergeBase, Label: "Merge base",
		Problem: "HEAD and the base branch main have no history in common"}
	if got := point(t, points(t, root), diffs.MergeBase); got != want {
		t.Errorf("the merge base is %+v, want %+v", got, want)
	}
}

func TestPointsNeedAProjectAndAFeature(t *testing.T) {
	root := testrepo.New(t, "go")
	for text, change := range map[string]func(){
		"there is no directory " + feature: func() { git(t, root, "rm", "-rq", feature) },
		"there is no base branch none": func() {
			git(t, root, "reset", "-q", "--hard")
			file := filepath.Join(root, ".production-line/PROJECT.md")
			project, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, ".production-line/PROJECT.md",
				strings.Replace(string(project), "Base branch: main", "Base branch: none", 1))
		},
		"PROJECT.md": func() {
			git(t, root, "reset", "-q", "--hard")
			git(t, root, "rm", "-q", ".production-line/PROJECT.md")
		},
	} {
		change()
		if found, err := diffs.Points(root, feature); err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("the points are %+v and the error is %v, want one with %q", found, err, text)
		}
		git(t, root, "reset", "-q", "--hard")
	}
}
