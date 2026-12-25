package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// changed is the Go fixture on the branch of its feature, with changes of every kind in a fix.
func changed(t *testing.T) string {
	t.Helper()
	project := testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "go.mod", "module example.com/bill\n\ngo 1.23")
	write(t, project, "dos.txt", "one\r\n\ttwo \x1b[31m\r\n")
	write(t, project, "logo.png", "\x89PNG\x00")
	gitIn(t, project, "mv", "bill.go", "split.go")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "fix\n\nProduction-Line: tips/FIX-001 fix")
	return project
}

func TestDiff(t *testing.T) {
	program := build(t)
	project := changed(t)
	want, err := os.ReadFile(filepath.Join("testdata", "diff.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, points := range [][]string{{"merge-base", "FIX-001"}, {"main", "HEAD"}} {
		if got := succeeds(t, project, program, append([]string{"diff"}, points...)...); got != string(want) {
			t.Errorf("spl diff %q prints\n%s\nwant\n%s", points, got, want)
		}
	}
}

func TestDiffWithTheWorktree(t *testing.T) {
	program := build(t)
	project := changed(t)
	if got := succeeds(t, project, program, "diff", "head", "worktree"); got != "Nothing differs between HEAD and Worktree\n" {
		t.Errorf("without changes it prints\n%s", got)
	}
	write(t, project, "new.go", "package bill\n")
	if got := succeeds(t, project, program, "diff", "head", "worktree"); got != "added new.go\n@@ -0,0 +1 @@\n+package bill\n" {
		t.Errorf("with a new file it prints\n%s", got)
	}
}

func TestDiffReportsAnError(t *testing.T) {
	program := build(t)
	stdout, stderr, code := runIn(t, changed(t), program, "", "diff", "head", "typo")
	want := "spl: there is no point or commit typo. The points are merge-base, reviewed, FIX-001, head, worktree\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("exit code %d, stdout %q, stderr %q, want 1 and %q on stderr", code, stdout, stderr, want)
	}
}

func TestDiffNeedsTwoPoints(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	for _, args := range [][]string{{"diff"}, {"diff", "head"}, {"diff", "head", ""}, {"diff", "head", "head", "head"}} {
		stdout, stderr, code := runIn(t, project, program, "", args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "spl diff <from> <to>") {
			t.Errorf("spl %q: exit code %d, stdout %q, stderr %q, want 2 and the usage on stderr",
				args, code, stdout, stderr)
		}
	}
}
