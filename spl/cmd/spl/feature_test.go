package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	projectFile = ".production-line/PROJECT.md"
	billsPlace  = ".production-line/features/split-a-bill"
)

// AC-02, on a protected branch and from the base branch.
func TestFeatureNew(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	changes(t, project, projectFile, "- Base branch: main", "- Base branch: main\n- Protected branches: release/*", "protect")
	gitIn(t, project, "switch", "-q", "-c", "release/1")
	before := git(t, "-C", project, "rev-parse", "HEAD")
	refuses := func(slug, want string) {
		t.Helper()
		got := starts(t, project, program, "feature", "new", slug)
		if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "spl: ") || !strings.Contains(got.stderr, want) {
			t.Errorf("exit code %d, stdout %q, stderr %q, want 1 and %q", got.code, got.stdout, got.stderr, want)
		}
		if _, err := os.Stat(filepath.Join(project, billsPlace)); err == nil {
			t.Error("there is a directory")
		}
		expect(t, "the branches with a bill", git(t, "-C", project, "branch", "--list", "feature/split*"), "")
	}
	refuses("split-a-bill", "release/1 is a protected branch")
	gitIn(t, project, "switch", "-q", "-c", "next")
	write(t, project, "bill.go", "package bill\n")
	refuses("split-a-bill", "uncommitted changes: bill.go")
	gitIn(t, project, "checkout", "--", "bill.go")
	refuses("Split\x1b[31m", "is no name for a feature")

	got := starts(t, project, program, "feature", "new", "split-a-bill")

	expect(t, "the end", got, ended{"made the branch feature/split-a-bill from next, and the directory " + billsPlace + "\n" +
		"Next: write the request. spl asks for it in a terminal\n",
		"spl: warning: it has all commits of next, and does not start from main\n", 0})
	expect(t, "the branch", git(t, "-C", project, "branch", "--show-current"), "feature/split-a-bill")
	expect(t, "HEAD", git(t, "-C", project, "rev-parse", "HEAD"), before)
	if out := succeeds(t, project, program, "status"); !strings.Contains(out, "0-requirements") || !strings.Contains(out, billsPlace) {
		t.Errorf("the status is\n%s", out)
	}
	for _, args := range [][]string{{"feature"}, {"feature", "new"}, {"feature", "new", "--help"}, {"feature", "new", "a", "b"}, {"init", "more"}} {
		if got := starts(t, project, program, args...); got.code != 2 || !strings.Contains(got.stderr, "usage: ") {
			t.Errorf("%q: exit code %d, stderr %q", args, got.code, got.stderr)
		}
	}
}

// A session costs something, so spl asks for a person before one starts, and not after.
func TestInitNeedsAPersonAtATerminal(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	gitIn(t, project, "rm", "-q", projectFile)
	gitIn(t, project, "commit", "-qm", "a new project")
	for want, variable := range map[string]string{"the input is no terminal": "", "PL_STAGE is set": "PL_STAGE"} {
		if variable != "" {
			t.Setenv(variable, "2-test")
		}
		if got := starts(t, project, program, "init"); got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, want) {
			t.Errorf("exit code %d, stdout %q, stderr %q, want %q", got.code, got.stdout, got.stderr, want)
		}
		os.Unsetenv("PL_STAGE")
	}
}
