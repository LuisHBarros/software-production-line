package diffs_test

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// reviewText is a REVIEW.md with a finding for each of these places.
func reviewText(commit string, places ...string) string {
	text := "# Review\n\n- Reviewed commit: " + commit + "\n\n## Findings\n"
	for i, place := range places {
		text += fmt.Sprintf("\n### R-%03d — Something is wrong\n\n- Severity: P2\n- Decision: PENDING\n", i+1)
		if place != "" {
			text += "- File: " + place + "\n"
		}
	}
	return text
}

// findings compares the review with this kind of point.
func findings(t *testing.T, root string, to diffs.Kind) []diffs.Finding {
	t.Helper()
	all := points(t, root)
	found, err := diffs.Findings(root, feature, point(t, all, diffs.Reviewed), point(t, all, to))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// reviewed is the Go fixture with a review of files that change after it.
func reviewed(t *testing.T, places ...string) string {
	t.Helper()
	root := testrepo.New(t, "go")
	for _, name := range []string{"same.txt", "above.txt", "below.txt", "moved.txt", "mode.sh", "retyped.txt",
		"with space.txt", "spaces.txt", "a (new) dir/a.txt"} {
		write(t, root, name, numbered(40, nil))
	}
	write(t, root, "gone.txt", strings.Repeat("another text, or Git finds a new name for it\n", 9))
	write(t, root, "logo.png", "\x89PNG\x00\n")
	at := commit(t, root, "feat: files")
	write(t, root, review, reviewText(at, places...))
	commit(t, root, "docs: review")

	write(t, root, "above.txt", numbered(40, map[int]string{2: "", 5: "new\nnew\nnew\nline 5\n", 30: "other\n"}))
	write(t, root, "below.txt", numbered(40, map[int]string{39: "other\n"}))
	write(t, root, "with space.txt", numbered(40, map[int]string{1: "other\n"}))
	write(t, root, "spaces.txt", numbered(40, map[int]string{20: "line  20\n"}))
	git(t, root, "mv", "moved.txt", "new.txt")
	write(t, root, "new.txt", numbered(40, map[int]string{1: "first\nline 1\n"}))
	write(t, root, "logo.png", "\x89PNG\x00\x00\n")
	chmod(t, root, "mode.sh", 0o755)
	remove(t, root, "gone.txt")
	remove(t, root, "retyped.txt")
	link(t, root, "same.txt", "retyped.txt")
	commit(t, root, "fix: files")
	return root
}

func TestFindings(t *testing.T) {
	tests := []struct {
		file  string
		place diffs.Place
		stale string
	}{
		{"same.txt:8", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:40", diffs.Place{Path: "same.txt", Line: 40}, ""},
		{"same.txt", diffs.Place{Path: "same.txt"}, ""},
		{"above.txt:20", diffs.Place{Path: "above.txt", Line: 20}, "above.txt changed, and line 20 is now line 22"},
		{"above.txt:35", diffs.Place{Path: "above.txt", Line: 35}, "above.txt changed, and line 35 is now line 37"},
		{"above.txt:5", diffs.Place{Path: "above.txt", Line: 5}, "above.txt changed, and line 5 is now line 7"},
		{"above.txt:1", diffs.Place{Path: "above.txt", Line: 1}, "above.txt changed, but line 1 is the same"},
		{"above.txt:2", diffs.Place{Path: "above.txt", Line: 2}, "above.txt changed, and line 2 is gone or different"},
		{"above.txt:30", diffs.Place{Path: "above.txt", Line: 30}, "above.txt changed, and line 30 is gone or different"},
		{"above.txt", diffs.Place{Path: "above.txt"}, "above.txt changed"},
		{"below.txt:8", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, but line 8 is the same"},
		{"spaces.txt:20", diffs.Place{Path: "spaces.txt", Line: 20}, "spaces.txt changed, and line 20 is gone or different"},
		{"mode.sh:8", diffs.Place{Path: "mode.sh", Line: 8}, "mode.sh changed, but line 8 is the same"},
		{"moved.txt:8", diffs.Place{Path: "moved.txt", Line: 8}, "moved.txt is now new.txt, and line 8 is now line 9"},
		{"retyped.txt:8", diffs.Place{Path: "retyped.txt", Line: 8}, "retyped.txt changed, and line 8 is gone or different"},
		{"logo.png:1", diffs.Place{Path: "logo.png", Line: 1}, "logo.png changed, and line 1 is gone or different"},

		// Without a place that can be shown.
		{"gone.txt:8", diffs.Place{}, "gone.txt is gone"},
		{"never.txt:8", diffs.Place{}, "the reviewed commit has no file never.txt"},
		{"new.txt:8", diffs.Place{}, "the reviewed commit has no file new.txt"},
		{"../same.txt:8", diffs.Place{}, "the reviewed commit has no file ../same.txt"},
		{"the design", diffs.Place{}, "the reviewed commit has no file the design"},
		{"same.txt:41", diffs.Place{}, "same.txt has only 40 lines in the reviewed commit"},
		{"same.txt:99999999999999999999", diffs.Place{}, "same.txt has only 40 lines in the reviewed commit"},
		{"", diffs.Place{}, "the finding names no file"},

		// The ways to write a place.
		{"`same.txt:8`", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"./same.txt:8-12", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"with space.txt:8", diffs.Place{Path: "with space.txt", Line: 8}, "with space.txt changed, but line 8 is the same"},
		{"with space.txt", diffs.Place{Path: "with space.txt"}, "with space.txt changed"},
		{"same.txt, `one` and `two`", diffs.Place{Path: "same.txt"}, ""},
		{"PLAN.md, Requirements", diffs.Place{Path: feature + "/PLAN.md"}, ""},
		{"PLAN.md section Requirements", diffs.Place{Path: feature + "/PLAN.md"}, ""},
		{"PLAN.md:3", diffs.Place{Path: feature + "/PLAN.md", Line: 3}, ""},
		{"same.txt:8:14, seen at 12:30", diffs.Place{Path: "same.txt", Line: 8}, ""},
		// Numbers and names in a comment are no files.
		{"same.txt:8:14-9:2", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 (Split:12)", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 (12:30)", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 (was:7)", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 [R-001:3]", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 (line 9.1:3)", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 https://x.y/z.js:80", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8 vs. origin/main:4", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"a (new) dir/a.txt:8", diffs.Place{Path: "a (new) dir/a.txt", Line: 8}, ""},

		// All lines of a range count, and the first one is shown.
		{"same.txt:8-12", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"above.txt:28-32", diffs.Place{Path: "above.txt", Line: 28}, "above.txt changed, and lines 28 to 32 are different"},
		{"above.txt:4-6", diffs.Place{Path: "above.txt", Line: 4}, "above.txt changed, and lines 4 to 6 are different"},
		{"above.txt:20–22", diffs.Place{Path: "above.txt", Line: 20}, "above.txt changed, and lines 20 to 22 are now lines 22 to 24"},
		{"below.txt:8-12", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, but lines 8 to 12 are the same"},
		{"below.txt:8-8", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, but line 8 is the same"},
		{"below.txt:12-8", diffs.Place{Path: "below.txt", Line: 12}, "below.txt changed, but line 12 is the same"},
		{"below.txt:38-99", diffs.Place{Path: "below.txt", Line: 38}, "below.txt changed, and lines 38 to 40 are different"},

		// More than one: the first that is there is shown, and each can make the finding stale.
		{"same.txt:8, same.txt:9", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"same.txt:8, below.txt:9", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed, but line 9 is the same"},
		{"gone.txt:8, below.txt:9", diffs.Place{Path: "below.txt", Line: 9}, "gone.txt is gone"},
		{"same.txt:1 and above.txt:5", diffs.Place{Path: "same.txt", Line: 1}, "above.txt changed, and line 5 is now line 7"},
		{"same.txt:8; below.txt:9", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed, but line 9 is the same"},
		{"same.txt:8;below.txt:9", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed, but line 9 is the same"},
		{"same.txt:8 (called from below.txt:9).", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed, but line 9 is the same"},
		{"same.txt:8 (also below.txt).", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed"},
		{"same.txt and below.txt", diffs.Place{Path: "same.txt"}, "below.txt changed"},
		{"same.txt and below.txt:9", diffs.Place{Path: "same.txt"}, "below.txt changed, but line 9 is the same"},
		{"same.txt:8 and never.txt:9", diffs.Place{Path: "same.txt", Line: 8}, "the reviewed commit has no file never.txt"},
		{"the lines in below.txt:9", diffs.Place{Path: "below.txt", Line: 9}, "below.txt changed, but line 9 is the same"},
		{"same.txt:1 and with space.txt:1", diffs.Place{Path: "same.txt", Line: 1}, "with space.txt changed, and line 1 is gone or different"},

		// A number after a comma is a line of the file before it.
		{"same.txt:8,30", diffs.Place{Path: "same.txt", Line: 8}, ""},
		{"below.txt:8,39", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, and line 39 is gone or different"},
		{"below.txt:8, 38-40", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, and lines 38 to 40 are different"},
		{"below.txt:8,9,38-40 at 27f86e0", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, and lines 38 to 40 are different"},
		{"below.txt:8, 39 (the end); same.txt:2", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, and line 39 is gone or different"},
		{"same.txt:8,99", diffs.Place{Path: "same.txt", Line: 8}, "same.txt has only 40 lines in the reviewed commit"},
		{"same.txt:8, 99 callers", diffs.Place{Path: "same.txt", Line: 8}, ""},

		// The reason is the one that says most: a line that is gone, then one that moved.
		{"below.txt:8, below.txt:39", diffs.Place{Path: "below.txt", Line: 8}, "below.txt changed, and line 39 is gone or different"},
		{"below.txt:8, above.txt:20", diffs.Place{Path: "below.txt", Line: 8}, "above.txt changed, and line 20 is now line 22"},
		{"above.txt:20, above.txt:30", diffs.Place{Path: "above.txt", Line: 20}, "above.txt changed, and line 30 is gone or different"},
		{"below.txt, gone.txt", diffs.Place{Path: "below.txt"}, "gone.txt is gone"},
		{"same.txt:8\n- File: below.txt:9", diffs.Place{Path: "same.txt", Line: 8}, "below.txt changed, but line 9 is the same"},
	}
	var places []string
	for _, test := range tests {
		places = append(places, test.file)
	}
	found := findings(t, reviewed(t, places...), diffs.Head)
	if len(found) != len(tests) {
		t.Fatalf("%d findings, want %d", len(found), len(tests))
	}
	for i, test := range tests {
		if found[i].Place != test.place || found[i].Stale != test.stale {
			t.Errorf("%q is at %+v, stale %q\nwant %+v, stale %q", test.file, found[i].Place, found[i].Stale, test.place, test.stale)
		}
	}
	if first := found[0]; first.ID != "R-001" || first.Severity.Text != "P2" || first.Decision.Text != "PENDING" {
		t.Errorf("the first finding is %+v", first)
	}
}

// What makes a finding stale depends on the point that it is compared with.
func TestFindingsOfAnotherPoint(t *testing.T) {
	root := reviewed(t, "same.txt:8")
	write(t, root, "same.txt", numbered(40, map[int]string{1: ""}))
	for kind, want := range map[diffs.Kind]string{
		diffs.Reviewed: "", diffs.Head: "",
		diffs.Worktree: "same.txt changed, and line 8 is now line 7",
	} {
		found := findings(t, root, kind)
		if len(found) != 1 || found[0].Stale != want {
			t.Errorf("compared with %s the findings are %+v, want stale %q", kind, found, want)
		}
	}
}

func TestFindingsOfACommitThatIsGone(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, review, reviewText(noCommit, "bill.go:8"))
	found := findings(t, root, diffs.Head)
	if len(found) != 1 || found[0].Place != (diffs.Place{}) || found[0].Stale != "there is no reviewed commit to compare with" {
		t.Errorf("the findings are %+v", found)
	}
}

// Git knows only the commit of a submodule, and this repository does not have it.
func TestAFindingThatNamesASubmodule(t *testing.T) {
	root := testrepo.New(t, "go")
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+noCommit+",sub")
	git(t, root, "commit", "-qm", "chore: a submodule")
	write(t, root, review, reviewText("HEAD", "sub", "sub:3", "bill.go:8"))
	found := findings(t, root, diffs.Head)
	var stale []string
	for _, finding := range found {
		stale = append(stale, finding.Stale)
	}
	const missing = "the reviewed commit has no file sub"
	if want := []string{missing, missing, ""}; !slices.Equal(stale, want) {
		t.Errorf("the findings are stale because of %q, want %q", stale, want)
	}
}

func TestFindingsOfAPointWithAProblem(t *testing.T) {
	root := testrepo.New(t, "go")
	_, err := diffs.Findings(root, feature, point(t, points(t, root), diffs.Reviewed), diffs.Point{Problem: "it is gone"})
	if err == nil || err.Error() != "it is gone" {
		t.Errorf("the error is %v", err)
	}
}

func at8(name string) diffs.Place { return diffs.Place{Path: name, Line: 8} }

// CompareAt adds only what the diff does not have.
func TestCompareAt(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a.txt", numbered(60, nil))
	write(t, root, "b.txt", numbered(60, nil))
	write(t, root, "c.txt", "one\r\ntwo")
	write(t, root, "empty.txt", "")
	write(t, root, "logo.png", "\x89PNG\x00\n")
	from := at(commit(t, root, "feat: files"))
	write(t, root, "b.txt", numbered(60, map[int]string{10: "", 40: "other\nother\n"}))
	to := at(commit(t, root, "fix: b"))
	changes := compare(t, root, from, to, diffs.Options{})

	hunks := func(files []diffs.File) string {
		var found []string
		for _, file := range files {
			found = append(found, fmt.Sprintf("%s %s", file.Change, file.Old))
			for _, h := range file.Hunks {
				found = append(found, fmt.Sprintf("%d,%d %d,%d", h.OldStart, h.OldLines, h.NewStart, h.NewLines))
			}
		}
		return strings.Join(found, " | ")
	}
	const inTheDiff = "modified b.txt | 7,7 7,6 | 37,7 36,8"
	for name, test := range map[string]struct {
		place diffs.Place
		want  string
	}{
		"in a hunk":                 {diffs.Place{Path: "b.txt", Line: 12}, inTheDiff},
		"a line that is gone":       {diffs.Place{Path: "b.txt", Line: 10}, inTheDiff},
		"a changed file":            {diffs.Place{Path: "b.txt"}, inTheDiff},
		"a file that is not there":  {at8("never.txt"), inTheDiff},
		"before the first hunk":     {diffs.Place{Path: "b.txt", Line: 6}, "modified b.txt | 1,6 1,6 | 7,7 7,6 | 37,7 36,8"},
		"between two hunks":         {diffs.Place{Path: "b.txt", Line: 25}, "modified b.txt | 7,7 7,6 | 15,21 14,21 | 37,7 36,8"},
		"close to the hunk above":   {diffs.Place{Path: "b.txt", Line: 14}, "modified b.txt | 7,7 7,6 | 14,11 13,11 | 37,7 36,8"},
		"close to the hunk below":   {diffs.Place{Path: "b.txt", Line: 36}, "modified b.txt | 7,7 7,6 | 26,11 25,11 | 37,7 36,8"},
		"after the last hunk":       {diffs.Place{Path: "b.txt", Line: 60}, "modified b.txt | 7,7 7,6 | 37,7 36,8 | 50,11 50,11"},
		"a file before the others":  {diffs.Place{Path: "a.txt", Line: 30}, "unchanged a.txt | 20,21 20,21 | " + inTheDiff},
		"the start of a file":       {diffs.Place{Path: "a.txt", Line: 1}, "unchanged a.txt | 1,11 1,11 | " + inTheDiff},
		"an unchanged file":         {diffs.Place{Path: "a.txt"}, "unchanged a.txt | 1,11 1,11 | " + inTheDiff},
		"a file after the others":   {diffs.Place{Path: "c.txt", Line: 2}, inTheDiff + " | unchanged c.txt | 1,2 1,2"},
		"after the end of the file": {at8("c.txt"), inTheDiff + " | unchanged c.txt"},
		"a file without a line":     {diffs.Place{Path: "empty.txt"}, inTheDiff + " | unchanged empty.txt"},
		"a binary file":             {diffs.Place{Path: "logo.png", Line: 1}, inTheDiff + " | unchanged logo.png"},
	} {
		t.Run(name, func(t *testing.T) {
			files, err := diffs.CompareAt(root, from, to, diffs.Options{}, test.place)
			if err != nil {
				t.Fatal(err)
			}
			if got := hunks(files); got != test.want {
				t.Errorf("the files are\n%s\nwant\n%s", got, test.want)
			}
			if test.want == inTheDiff {
				expectText(t, "the files", files, text(changes))
			}
		})
	}

	files, err := diffs.CompareAt(root, to, to, diffs.Options{}, diffs.Place{Path: "c.txt", Line: 2})
	if err != nil {
		t.Fatal(err)
	}
	expectText(t, "an unchanged file", files, `
unchanged "c.txt" "c.txt"  
@@ 1,2 1,2 ""
1 1  "one\r"
2 2  "two" end
`)
	if files, err = diffs.CompareAt(root, to, to, diffs.Options{}, at8("logo.png")); err != nil || len(files) != 1 || !files[0].Binary {
		t.Errorf("the picture is %+v, %v", files, err)
	}
}

// A line that differs only in its spaces is still the same line if they are ignored.
func TestCompareAtWithoutSpaces(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a.txt", numbered(40, nil))
	from := at(commit(t, root, "feat: a file"))
	write(t, root, "a.txt", numbered(40, map[int]string{1: "new\nline 1\n", 20: "line  20\n"}))
	files, err := diffs.CompareAt(root, from, diffs.Point{Kind: diffs.Worktree}, diffs.Options{IgnoreSpace: true},
		diffs.Place{Path: "a.txt", Line: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || len(files[0].Hunks) != 2 || files[0].Line(20) != 21 {
		t.Errorf("the files are\n%s", text(files))
	}
}

func TestCompareAtSaysWhyNot(t *testing.T) {
	root := testrepo.New(t, "go")
	if _, err := diffs.CompareAt(root, diffs.Point{Problem: "it is gone"}, at("HEAD"), diffs.Options{}, at8("bill.go")); err == nil ||
		err.Error() != "it is gone" {
		t.Errorf("the error is %v", err)
	}
}

// Whatever changes in a file, a line goes to one with the same text, in the same order, and the hunk that
// CompareAt adds has the numbers of both versions.
func TestALineKeepsItsText(t *testing.T) {
	root := testrepo.New(t, "go")
	random := rand.New(rand.NewPCG(10, 4))
	var before []string
	for i := range 80 {
		before = append(before, fmt.Sprintf("line %d", i%30)) // some are there more than once
	}
	write(t, root, "a.txt", strings.Join(before, "\n")+"\n")
	from := at(commit(t, root, "feat: a file"))
	for range 25 {
		after := changed(before, random)
		write(t, root, "a.txt", strings.Join(after, "\n")+"\n")
		place := diffs.Place{Path: "a.txt", Line: 1 + random.IntN(len(before))}
		files, err := diffs.CompareAt(root, from, diffs.Point{Kind: diffs.Worktree}, diffs.Options{}, place)
		if err != nil || len(files) != 1 {
			t.Fatalf("%d files differ, want 1: %v", len(files), err)
		}
		if problem := cmp.Or(wrongHunks(files[0], before, after, place.Line), wrongLines(files[0], before, after)); problem != "" {
			t.Fatalf("%s:\n%s", problem, text(files))
		}
	}
}

// changed has a few lines more or less in random places.
func changed(lines []string, random *rand.Rand) []string {
	lines = slices.Clone(lines)
	for range 1 + random.IntN(5) {
		place := random.IntN(len(lines))
		if random.IntN(2) == 0 {
			lines = slices.Delete(lines, place, min(place+1+random.IntN(4), len(lines)))
		} else {
			lines = slices.Insert(lines, place, "new", "line 7")
		}
	}
	return lines
}

// wrongHunks says which line of the hunks is not the one of both versions, or that one is missing.
func wrongHunks(file diffs.File, before, after []string, wanted int) string {
	shown := false
	for _, hunk := range file.Hunks {
		for _, line := range hunk.Lines {
			shown = shown || line.Old == wanted
			if !hasText(before, line.Old, line.Text) || !hasText(after, line.New, line.Text) {
				return fmt.Sprintf("%+v is not the line of both versions", line)
			}
		}
	}
	if !shown {
		return fmt.Sprintf("line %d is not there", wanted)
	}
	return ""
}

// hasText says if a line has this text. A version that does not have the line has the number 0 for it.
func hasText(lines []string, number int, text string) bool {
	return number == 0 || lines[number-1] == text
}

func wrongLines(file diffs.File, before, after []string) string {
	last := 0
	for i, text := range before {
		line := file.Line(i + 1)
		if line == 0 {
			continue
		}
		if line <= last || !hasText(after, line, text) {
			return fmt.Sprintf("line %d goes to line %d", i+1, line)
		}
		last = line
	}
	return ""
}
