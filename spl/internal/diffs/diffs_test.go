package diffs_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// at is the point of a commit.
func at(sha string) diffs.Point { return diffs.Point{SHA: sha} }

func compare(t *testing.T, root string, from, to diffs.Point, options diffs.Options) []diffs.File {
	t.Helper()
	files, err := diffs.Compare(root, from, to, options)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// text has everything in the files. The lines of a hunk are their old and new number, the sign of
// Git, and the text.
func text(files []diffs.File) string {
	var out strings.Builder
	for _, file := range files {
		fmt.Fprintf(&out, "%s %q %q %s %s", file.Change, file.Old, file.New, file.OldMode, file.NewMode)
		if file.Binary {
			out.WriteString(" binary")
		}
		out.WriteString("\n")
		for _, hunk := range file.Hunks {
			fmt.Fprintf(&out, "@@ %d,%d %d,%d %q\n",
				hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines, hunk.Section)
			for _, line := range hunk.Lines {
				sign := map[diffs.LineKind]string{diffs.Both: " ", diffs.Removed: "-", diffs.Inserted: "+"}[line.Kind]
				fmt.Fprintf(&out, "%d %d %s%q", line.Old, line.New, sign, line.Text)
				if line.NoNewline {
					out.WriteString(" end")
				}
				out.WriteString("\n")
			}
		}
	}
	return out.String()
}

func expectText(t *testing.T, what string, files []diffs.File, want string) {
	t.Helper()
	want = strings.TrimPrefix(want, "\n")
	if got := text(files); got != want {
		t.Errorf("%s:\n%s\nwant\n%s", what, got, want)
	}
}

// sorted has the files of a text in an order that is the same in both directions.
func sorted(text string) string {
	files := regexp.MustCompile(`(?m)^[a-z]`).FindAllStringIndex(text, -1)
	var found []string
	for i, start := range files {
		end := len(text)
		if i+1 < len(files) {
			end = files[i+1][0]
		}
		found = append(found, text[start[0]:end])
	}
	slices.Sort(found)
	return strings.Join(found, "")
}

func expectOpposite(t *testing.T, what string, files []diffs.File, want string) {
	t.Helper()
	if got, want := sorted(text(opposite(files))), sorted(want); got != want {
		t.Errorf("%s, turned around:\n%s\nwant\n%s", what, got, want)
	}
}

// opposite is the same difference in the other direction.
func opposite(files []diffs.File) []diffs.File {
	changes := map[diffs.Change]diffs.Change{
		diffs.Added: diffs.Deleted, diffs.Deleted: diffs.Added,
		diffs.Modified: diffs.Modified, diffs.Renamed: diffs.Renamed,
	}
	var found []diffs.File
	for _, file := range files {
		turned := diffs.File{
			Change: changes[file.Change], Binary: file.Binary,
			Old: file.New, New: file.Old, OldMode: file.NewMode, NewMode: file.OldMode,
		}
		for _, hunk := range file.Hunks {
			turned.Hunks = append(turned.Hunks, diffs.Hunk{
				OldStart: hunk.NewStart, OldLines: hunk.NewLines, NewStart: hunk.OldStart, NewLines: hunk.OldLines,
				Section: hunk.Section, Lines: oppositeLines(hunk.Lines),
			})
		}
		found = append(found, turned)
	}
	return found
}

// oppositeLines has the removed lines before the inserted ones, as Git has them in both directions.
func oppositeLines(lines []diffs.Line) []diffs.Line {
	var found, inserted []diffs.Line
	for _, line := range lines {
		line.Old, line.New = line.New, line.Old
		switch line.Kind {
		case diffs.Removed:
			line.Kind = diffs.Inserted
			inserted = append(inserted, line)
		case diffs.Inserted:
			line.Kind = diffs.Removed
			found = append(found, line)
		default:
			found = append(append(found, inserted...), line)
			inserted = nil
		}
	}
	return append(found, inserted...)
}

// numbered has the lines from 1 to last, with others in place of some.
func numbered(last int, others map[int]string) string {
	var lines strings.Builder
	for i := 1; i <= last; i++ {
		line, ok := others[i]
		if !ok {
			line = fmt.Sprintf("line %d\n", i)
		}
		lines.WriteString(line)
	}
	return lines.String()
}

func remove(t *testing.T, root, path string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, path)); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, root, target, path string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(root, path)); err != nil {
		t.Fatal(err)
	}
}

func chmod(t *testing.T, root, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(filepath.Join(root, path), mode); err != nil {
		t.Fatal(err)
	}
}

// differences are changes to a project, and what has to be found for them.
var differences = map[string]struct {
	before, change func(t *testing.T, root string)
	want           string
}{
	"two hunks with a section": {
		func(t *testing.T, root string) {
			write(t, root, "a.txt", numbered(20, nil))
		},
		func(t *testing.T, root string) {
			write(t, root, "a.txt", numbered(20, map[int]string{2: "", 17: "one\ntwo\n"}))
		}, `
modified "a.txt" "a.txt" 100644 100644
@@ 1,5 1,4 ""
1 1  "line 1"
2 0 -"line 2"
3 2  "line 3"
4 3  "line 4"
5 4  "line 5"
@@ 14,7 13,8 "line 13"
14 13  "line 14"
15 14  "line 15"
16 15  "line 16"
17 0 -"line 17"
0 16 +"one"
0 17 +"two"
18 18  "line 18"
19 19  "line 19"
20 20  "line 20"
`},
	"added and deleted files": {
		func(t *testing.T, root string) {
			write(t, root, "gone.txt", "gone\n")
		},
		func(t *testing.T, root string) {
			remove(t, root, "gone.txt")
			write(t, root, "new/empty.txt", "")
			write(t, root, "new/run.sh", "one\n\n")
			chmod(t, root, "new/run.sh", 0o755)
		}, `
deleted "gone.txt" "" 100644 
@@ 1,1 0,0 ""
1 0 -"gone"
added "" "new/empty.txt"  100644
added "" "new/run.sh"  100755
@@ 0,0 1,2 ""
0 1 +"one"
0 2 +""
`},
	"an empty file that is gone": {
		func(t *testing.T, root string) { write(t, root, "nothing.txt", "") },
		func(t *testing.T, root string) { remove(t, root, "nothing.txt") }, `
deleted "nothing.txt" "" 100644 
`},
	"renamed files": {
		func(t *testing.T, root string) {
			write(t, root, "a same.txt", numbered(8, nil))
			write(t, root, "b.txt", numbered(8, map[int]string{1: "b\n"}))
		},
		func(t *testing.T, root string) {
			git(t, root, "mv", "a same.txt", "moved to.txt")
			git(t, root, "mv", "b.txt", "z\"\t.txt")
			write(t, root, "z\"\t.txt", numbered(8, map[int]string{1: "b\n", 8: "changed\n"}))
			chmod(t, root, "z\"\t.txt", 0o755)
		}, `
renamed "a same.txt" "moved to.txt"  
renamed "b.txt" "z\"\t.txt" 100644 100755
@@ 5,4 5,4 "line 4"
5 5  "line 5"
6 6  "line 6"
7 7  "line 7"
8 0 -"line 8"
0 8 +"changed"
`},
	"binary files": {
		func(t *testing.T, root string) {
			write(t, root, "a b.bin", "\x00one")
			write(t, root, "gone.bin", "\x00two\n")
		},
		func(t *testing.T, root string) {
			write(t, root, "a b.bin", "\x00three")
			remove(t, root, "gone.bin")
			write(t, root, "new.bin", "four\n\x00")
		}, `
modified "a b.bin" "a b.bin" 100644 100644 binary
deleted "gone.bin" "" 100644  binary
added "" "new.bin"  100644 binary
`},
	"the mode of a file": {
		func(t *testing.T, root string) {
			write(t, root, "a b/a b.sh", "one\n")
			write(t, root, "c.sh", "one\n")
			chmod(t, root, "c.sh", 0o755)
		},
		func(t *testing.T, root string) {
			chmod(t, root, "a b/a b.sh", 0o755)
			chmod(t, root, "c.sh", 0o644)
			write(t, root, "c.sh", "two\n")
		}, `
modified "a b/a b.sh" "a b/a b.sh" 100644 100755
modified "c.sh" "c.sh" 100755 100644
@@ 1,1 1,1 ""
1 0 -"one"
0 1 +"two"
`},
	"links": {
		func(t *testing.T, root string) {
			link(t, root, "old", "a")
			write(t, root, "b", "text\n")
		},
		func(t *testing.T, root string) {
			remove(t, root, "a")
			link(t, root, "new", "a")
			remove(t, root, "b")
			link(t, root, "a", "b")
		}, `
modified "a" "a" 120000 120000
@@ 1,1 1,1 ""
1 0 -"old" end
0 1 +"new" end
deleted "b" "" 100644 
@@ 1,1 0,0 ""
1 0 -"text"
added "" "b"  120000
@@ 0,0 1,1 ""
0 1 +"a" end
`},
	"a directory in place of a file": {
		func(t *testing.T, root string) {
			write(t, root, "a", "one\n")
			write(t, root, "b/c", "two\n")
		},
		func(t *testing.T, root string) {
			remove(t, root, "a")
			write(t, root, "a/new", "three\n")
			remove(t, root, "b")
			write(t, root, "b", "four\n")
		}, `
deleted "a" "" 100644 
@@ 1,1 0,0 ""
1 0 -"one"
added "" "a/new"  100644
@@ 0,0 1,1 ""
0 1 +"three"
added "" "b"  100644
@@ 0,0 1,1 ""
0 1 +"four"
deleted "b/c" "" 100644 
@@ 1,1 0,0 ""
1 0 -"two"
`},
	"the end of a file": {
		func(t *testing.T, root string) {
			write(t, root, "a", "one")
			write(t, root, "b", "one\n")
			write(t, root, "c", "one\ntwo")
			write(t, root, "d", "one\r\ntwo\f\n")
		},
		func(t *testing.T, root string) {
			write(t, root, "a", "one\n")
			write(t, root, "b", "one")
			write(t, root, "c", "ONE\ntwo")
			write(t, root, "d", "one\ntwo\f\n")
		}, `
modified "a" "a" 100644 100644
@@ 1,1 1,1 ""
1 0 -"one" end
0 1 +"one"
modified "b" "b" 100644 100644
@@ 1,1 1,1 ""
1 0 -"one"
0 1 +"one" end
modified "c" "c" 100644 100644
@@ 1,2 1,2 ""
1 0 -"one"
0 1 +"ONE"
2 2  "two" end
modified "d" "d" 100644 100644
@@ 1,2 1,2 ""
1 0 -"one\r"
0 1 +"one"
2 2  "two\f"
`},
	"lines that look like those of Git": {
		func(t *testing.T, root string) {
			write(t, root, "a", "-- a/x\ndiff --git a/x b/x\n\\ No newline at end of file\n\n")
		},
		func(t *testing.T, root string) {
			write(t, root, "a", "++ b/x\n@@ -1 +1 @@\n\\ No newline at end of file\n\nBinary files a/x and b/x differ\n")
		}, `
modified "a" "a" 100644 100644
@@ 1,4 1,5 ""
1 0 -"-- a/x"
2 0 -"diff --git a/x b/x"
0 1 +"++ b/x"
0 2 +"@@ -1 +1 @@"
3 3  "\\ No newline at end of file"
4 4  ""
0 5 +"Binary files a/x and b/x differ"
`},
	"a submodule": {
		func(t *testing.T, root string) {
			git(t, root, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", root+"/.git", "sub")
		},
		func(t *testing.T, root string) {
			git(t, filepath.Join(root, "sub"), "checkout", "-q", "origin/main~1")
		}, `
modified "sub" "sub" 160000 160000
@@ 1,1 1,1 ""
1 0 -"Subproject commit <main>"
0 1 +"Subproject commit <main~1>"
`},
}

// Each difference is found between two commits and between a commit and the worktree, in both
// directions.
func TestCompare(t *testing.T) {
	for name, test := range differences {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			for _, revision := range []string{"main", "main~1"} {
				sha := git(t, root, "rev-parse", revision)
				test.want = strings.ReplaceAll(test.want, "<"+revision+">", sha)
			}
			test.before(t, root)
			before := commit(t, root, "before")
			test.change(t, root)

			expectText(t, "to the worktree", compare(t, root, at(before), worktree, diffs.Options{}), test.want)
			back := compare(t, root, worktree, at(before), diffs.Options{})
			expectOpposite(t, "from the worktree", back, test.want)

			after := commit(t, root, "after")
			expectText(t, "to a commit", compare(t, root, at(before), at(after), diffs.Options{}), test.want)
			back = compare(t, root, at(after), at(before), diffs.Options{})
			expectOpposite(t, "from a commit", back, test.want)
		})
	}
}

func TestPathsWithAnyCharacter(t *testing.T) {
	paths := []string{
		"a c/x", "a b", " starts and ends ", `quo"te`, `back\slash`, "tab\tand\nnewline", "\x01\a\b\v\f\r\x7f",
		"ünusual", "not UTF-8 \xff", "neither \xfe\"", "x b/x", "a => b", "(1)*[a]?", "-flag", ":(top)x", "'",
		`\303\274`, "a.txt\r",
	}
	for _, quoted := range []string{"true", "false"} {
		root := testrepo.New(t, "go")
		git(t, root, "config", "core.quotePath", quoted)
		before := git(t, root, "rev-parse", "HEAD")
		for _, path := range paths {
			write(t, root, path, "text\n")
		}
		var found []string
		for _, file := range compare(t, root, at(before), worktree, diffs.Options{}) {
			found = append(found, file.New)
		}
		expectPaths(t, "new files", found, paths)

		middle := commit(t, root, "new")
		for _, path := range paths {
			chmod(t, root, path, 0o755)
		}
		found = nil
		for _, file := range compare(t, root, at(middle), at(commit(t, root, "modes")), diffs.Options{}) {
			if file.Old != file.New || file.Change != diffs.Modified {
				t.Errorf("a new mode is %+v", file)
			}
			found = append(found, file.New)
		}
		expectPaths(t, "new modes", found, paths)
	}
}

func expectPaths(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestIgnoreSpace(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "both.txt", "\tone\ntwo\nthree\n")
	write(t, root, "moved.txt", numbered(8, nil))
	write(t, root, "space.txt", "one\n  two three\n")
	before := commit(t, root, "before")
	write(t, root, "both.txt", "    one\ntwo\n3\n")
	git(t, root, "mv", "moved.txt", "new.txt")
	write(t, root, "new.txt", numbered(8, map[int]string{8: "line  8 \n"}))
	write(t, root, "space.txt", "one\n\ttwo  three \n")
	after := commit(t, root, "after")

	expectText(t, "with the spaces", compare(t, root, at(before), at(after), diffs.Options{}), `
modified "both.txt" "both.txt" 100644 100644
@@ 1,3 1,3 ""
1 0 -"\tone"
0 1 +"    one"
2 2  "two"
3 0 -"three"
0 3 +"3"
renamed "moved.txt" "new.txt" 100644 100644
@@ 5,4 5,4 "line 4"
5 5  "line 5"
6 6  "line 6"
7 7  "line 7"
8 0 -"line 8"
0 8 +"line  8 "
modified "space.txt" "space.txt" 100644 100644
@@ 1,2 1,2 ""
1 1  "one"
2 0 -"  two three"
0 2 +"\ttwo  three "
`)
	// A line that did not change has the text of the new version.
	want := `
modified "both.txt" "both.txt" 100644 100644
@@ 1,3 1,3 ""
1 1  "    one"
2 2  "two"
3 0 -"three"
0 3 +"3"
renamed "moved.txt" "new.txt" 100644 100644
`
	ignore := diffs.Options{IgnoreSpace: true}
	expectText(t, "without the spaces", compare(t, root, at(before), at(after), ignore), want)
	expectText(t, "without the spaces in the worktree", compare(t, root, at(before), worktree, ignore), want)
}

// What a build leaves in a submodule is no change, but a change to a file of it is one.
func TestLocalChangesInASubmodule(t *testing.T) {
	root := testrepo.New(t, "go")
	git(t, root, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", root+"/.git", "sub")
	head := commit(t, root, "before")
	main := git(t, root, "rev-parse", "main")
	write(t, root, "sub/new.txt", "new\n")
	expectText(t, "a new file", compare(t, root, at(head), worktree, diffs.Options{}), "")
	write(t, root, "sub/bill.go", "package bill\n")
	expectText(t, "a changed file", compare(t, root, at(head), worktree, diffs.Options{}), `
modified "sub" "sub"  
@@ 1,1 1,1 ""
1 0 -"Subproject commit `+main+`"
0 1 +"Subproject commit `+main+`-dirty"
`)
}

func TestNoDifference(t *testing.T) {
	root := testrepo.New(t, "go")
	head := at(git(t, root, "rev-parse", "HEAD"))
	for name, two := range map[string][2]diffs.Point{
		"a commit":                {head, head},
		"a commit without change": {head, at(commit(t, root, "empty"))},
		"a clean worktree":        {head, worktree},
	} {
		if files := compare(t, root, two[0], two[1], diffs.Options{}); len(files) != 0 {
			t.Errorf("%s: %s", name, text(files))
		}
	}
	remove(t, root, ".git/index")
	if files := compare(t, root, head, worktree, diffs.Options{}); len(files) != 0 {
		t.Errorf("the same files without an index: %s", text(files))
	}
	write(t, root, "new.txt", "new\n")
	if files := compare(t, root, worktree, worktree, diffs.Options{}); len(files) != 0 {
		t.Errorf("the worktree and itself: %s", text(files))
	}
}

// contents has a hash of every file below a directory.
func contents(t *testing.T, directory string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		found[path] = fmt.Sprintf("%x", sha256.Sum256(content))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The worktree is what is on the disk: staged or not, and also what Git does not track yet.
func TestTheWorktreeHasNewFiles(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, ".gitignore", "*.log\n")
	write(t, root, "moved.txt", numbered(8, nil))
	write(t, root, "staged.txt", "one\n")
	write(t, root, "untracked.txt", "one\n")
	head := commit(t, root, "before")
	remove(t, root, "moved.txt")
	write(t, root, "moved here.txt", numbered(8, nil)) // Git knows neither
	write(t, root, "staged.txt", "two\n")
	write(t, root, "added.txt", "")
	git(t, root, "add", "staged.txt", "added.txt")
	write(t, root, "added.txt", "later\n")
	git(t, root, "rm", "-q", "--cached", "untracked.txt")
	write(t, root, "x.log", "ignored\n")
	git(t, root, "init", "-q", "other project")
	write(t, root, "other project/file.txt", "ignored\n")
	git(t, root, "config", "core.splitIndex", "true")
	write(t, root, ".git/hooks/post-index-change", "#!/bin/sh\necho changed >>.git/hook-ran\n")
	chmod(t, root, ".git/hooks/post-index-change", 0o755)
	before := contents(t, root)

	expectText(t, "the worktree", compare(t, root, at(head), worktree, diffs.Options{}), `
added "" "added.txt"  100644
@@ 0,0 1,1 ""
0 1 +"later"
renamed "moved.txt" "moved here.txt"  
modified "staged.txt" "staged.txt" 100644 100644
@@ 1,1 1,1 ""
1 0 -"one"
0 1 +"two"
`)
	after := contents(t, root)
	for path, content := range after {
		if before[path] != content {
			t.Errorf("Compare changed %s", path)
		}
	}
	if len(after) != len(before) {
		t.Errorf("there are %d files, and there were %d", len(after), len(before))
	}
}

// Git reads a file again if it is as old as the index, because it could have changed after that.
func TestAChangeInTheSameMomentAsTheIndex(t *testing.T) {
	root := testrepo.New(t, "go")
	git(t, root, "config", "core.trustctime", "false")
	file, index := filepath.Join(root, "a.txt"), filepath.Join(root, ".git", "index")
	moment := time.Now().Add(-time.Hour)
	setTime := func(path string) {
		t.Helper()
		if err := os.Chtimes(path, moment, moment); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, "a.txt", "one\n")
	setTime(file)
	head := commit(t, root, "before")
	setTime(index)
	write(t, root, "a.txt", "two\n")
	setTime(file)
	write(t, root, "new.txt", "")

	files := compare(t, root, at(head), worktree, diffs.Options{})
	if len(files) != 2 || files[0].New != "a.txt" {
		t.Errorf("the worktree is\n%s\nwant changes in a.txt and new.txt", text(files))
	}
}

func TestAWorktreeWithConflicts(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a.txt", "one\n")
	write(t, root, "b.txt", "one\n")
	commit(t, root, "start")
	git(t, root, "switch", "-qc", "other")
	write(t, root, "a.txt", "other\n")
	write(t, root, "b.txt", "other\n")
	commit(t, root, "other")
	git(t, root, "switch", "-q", branch)
	write(t, root, "a.txt", "own\n")
	remove(t, root, "b.txt")
	head := commit(t, root, "own")
	merge, err := gitx.Command(root, "merge", "-q", "other")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := merge.CombinedOutput(); err == nil {
		t.Fatalf("the merge has no conflicts: %s", out)
	}
	write(t, root, "new.txt", "new\n")

	expectText(t, "the conflicts", compare(t, root, at(head), worktree, diffs.Options{}), `
modified "a.txt" "a.txt" 100644 100644
@@ 1,1 1,5 ""
0 1 +"<<<<<<< HEAD"
1 2  "own"
0 3 +"======="
0 4 +"other"
0 5 +">>>>>>> other"
added "" "b.txt"  100644
@@ 0,0 1,1 ""
0 1 +"other"
added "" "new.txt"  100644
@@ 0,0 1,1 ""
0 1 +"new"
`)
}

func TestSettingsOfAPersonChangeNothing(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a.txt", numbered(30, map[int]string{5: "\n"}))
	write(t, root, "b.txt", numbered(8, nil))
	write(t, root, "c.txt", "a\nd\nc\nb\nd\nd\nc\n")
	write(t, root, "d.txt", numbered(8, map[int]string{1: "d\n", 2: "d\n"}))
	write(t, root, "f.txt", "start\n\nif q\n\tr\nend\n")
	write(t, root, "g.txt", "the same\n")
	git(t, root, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", root+"/.git", "sub")
	before := commit(t, root, "before")
	write(t, root, "f.txt", "start\n\nif q\n\ts\nend\n\nif q\n\tr\nend\n") // the start of the new block is a guess
	write(t, root, "a.txt", numbered(30, map[int]string{4: "four \n", 5: "\n", 13: "13\n"}))
	remove(t, root, "b.txt")
	write(t, root, "ü.txt", numbered(8, map[int]string{8: "8\n"}))
	write(t, root, "c.txt", "d\nc\na\nc\nd\na\nb\n") // another algorithm has another answer
	remove(t, root, "d.txt")
	write(t, root, "e.txt", numbered(8, map[int]string{1: "d\n", 2: "d\n", 8: "8\n"}))
	git(t, filepath.Join(root, "sub"), "checkout", "-q", "origin/main~1")
	after := commit(t, root, "after")
	write(t, root, "new.txt", "new\n")
	later := time.Now().Add(time.Hour) // the index says that the file could be another one
	if err := os.Chtimes(filepath.Join(root, "g.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	commits := text(compare(t, root, at(before), at(after), diffs.Options{}))
	files := text(compare(t, root, at(before), worktree, diffs.Options{}))
	for _, part := range []string{`renamed "b.txt" "ü.txt"`, `renamed "d.txt" "e.txt"`, "Subproject commit"} {
		if !strings.Contains(commits, part) || !strings.Contains(files, part) {
			t.Fatalf("without settings there is no %s in\n%s\nor\n%s", part, commits, files)
		}
	}

	write(t, root, ".git/info/attributes", "*.txt diff=mine\n")
	write(t, root, "../order", "new.txt\nü.txt\n")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(filepath.Dir(root), "settings"))
	for key, value := range map[string]string{
		"color.ui": "always", "color.diff": "always", "core.pager": "false", "core.quotePath": "false",
		"diff.external": "false", "diff.mine.command": "false", "diff.mine.textconv": "sed s/line/LINE/",
		"diff.context": "0", "diff.interHunkContext": "9", "diff.noprefix": "true",
		"diff.mnemonicPrefix": "true", "diff.srcPrefix": "from here/", "diff.dstPrefix": "",
		"diff.renames": "false", "diff.renameLimit": "1", "diff.algorithm": "patience",
		"diff.orderFile": filepath.Join(filepath.Dir(root), "order"), "diff.relative": "true",
		"diff.suppressBlankEmpty": "true", "diff.wsErrorHighlight": "all", "diff.colorMoved": "zebra",
		"diff.wordRegex": ".", "diff.submodule": "log",
		"diff.indentHeuristic": "false", "diff.autoRefreshIndex": "false", "diff.mine.algorithm": "patience",
		"core.ignoreStat": "true", "core.bigFileThreshold": "1", "core.abbrev": "4", "core.safecrlf": "true",
		"core.checkStat": "minimal", "core.untrackedCache": "true", "core.whitespace": "cr-at-eol",
		"index.version": "4", "index.skipHash": "true", "index.sparse": "true", "feature.manyFiles": "true",
	} {
		git(t, root, "config", "--global", key, value)
	}
	t.Setenv("GIT_EXTERNAL_DIFF", "false")
	t.Setenv("GIT_DIFF_OPTS", "--unified=1")
	for _, ignored := range []string{"none", "all"} { // the second one hides also the kind of output
		git(t, root, "config", "--global", "diff.ignoreSubmodules", ignored)
		expectText(t, "with settings", compare(t, root, at(before), at(after), diffs.Options{}), commits)
		expectText(t, "with settings", compare(t, root, at(before), worktree, diffs.Options{}), files)
	}
}

func TestPointsThatCannotBeCompared(t *testing.T) {
	root := testrepo.New(t, "go")
	head := at(git(t, root, "rev-parse", "HEAD"))
	gone := diffs.Point{Kind: diffs.Reviewed, Label: "Reviewed commit", Problem: "REVIEW.md:5: there is no commit x"}
	for name, test := range map[string]struct {
		from, to diffs.Point
		want     string
	}{
		"from a problem":              {gone, head, gone.Problem},
		"to a problem":                {worktree, gone, gone.Problem},
		"a commit that is gone":       {at(noCommit), head, "there is no commit " + noCommit},
		"the worktree and a gone one": {worktree, at(noCommit), "there is no commit " + noCommit},
		"what looks like a flag":      {head, at("--stat"), "there is no commit --stat"},
		"nothing":                     {head, diffs.Point{}, "there is no commit"},
	} {
		files, err := diffs.Compare(root, test.from, test.to, diffs.Options{})
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %+v and the error %v, want one with %q", name, files, err, test.want)
		}
	}
}
