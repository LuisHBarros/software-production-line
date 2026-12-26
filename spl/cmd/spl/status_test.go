package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const tips = ".production-line/features/tips"

// gitIn runs Git in a project.
func gitIn(t *testing.T, project string, args ...string) {
	t.Helper()
	git(t, append([]string{"-C", project}, args...)...)
}

func write(t *testing.T, project, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(project, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// succeeds returns what spl prints in a project.
func succeeds(t *testing.T, project, program string, args ...string) string {
	t.Helper()
	stdout, stderr, code := runIn(t, project, program, "", args...)
	if code != 0 || stderr != "" {
		t.Fatalf("spl %q: exit code %d, stderr %q, want 0 and nothing", args, code, stderr)
	}
	return stdout
}

func TestStatus(t *testing.T) {
	program := build(t)
	for golden, test := range map[string]struct {
		stack  string
		change func(project string)
		args   []string
	}{
		"go": {stack: "go", args: []string{tips}},
		"go-blockers": {stack: "go", args: []string{tips}, change: func(project string) {
			write(t, project, "go.mod", "module bill\n\ngo 1.23\n")
			write(t, project, "README.md", "# bill\n")
			gitIn(t, project, "commit", "-qam", "chore: a newer Go")
			gitIn(t, project, "switch", "-q", "-C", "main")
			write(t, project, "bill.go", "package bill\n")
			write(t, project, "bill_test.go", "package bill\n")
		}},
		"python": {stack: "python", change: func(project string) {
			gitIn(t, project, "switch", "-q", "-c", "feature/unique-slugs")
		}},
		"python-choice": {stack: "python"},
	} {
		t.Run(golden, func(t *testing.T) {
			project := testrepo.New(t, test.stack)
			if test.change != nil {
				test.change(project)
			}
			for extension, option := range map[string][]string{"txt": nil, "json": {"--json"}} {
				want, err := os.ReadFile(filepath.Join("testdata", golden+"."+extension))
				if err != nil {
					t.Fatal(err)
				}
				args := append(append([]string{"status"}, option...), test.args...)
				if got := succeeds(t, project, program, args...); got != string(want) {
					t.Errorf("spl %q prints\n%s\nwant\n%s", args, got, want)
				}
			}
		})
	}
}

// A name can be longer than a line, or have characters that are wider than one column. One that
// controls the terminal must not get there.
func TestStatusFitsIn80Columns(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	names := []string{
		strings.Repeat("long-name/", 12) + "a.go",
		strings.Repeat("x", 200),
		strings.Repeat("料金", 40),
		"red\x1b[31m.go",
	}
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, project, name, "")
		gitIn(t, project, "add", "--", name)
	}
	out := succeeds(t, project, program, "status", tips)
	for line := range strings.Lines(out) {
		if width := lipgloss.Width(strings.TrimSuffix(line, "\n")); width > 80 {
			t.Errorf("%d columns: %s", width, line)
		}
	}
	joined := strings.Join(strings.Fields(out), "")
	for _, name := range append(names[:3], "red?[31m.go") {
		if !strings.Contains(joined, name) {
			t.Errorf("the output does not have %q:\n%s", name, out)
		}
	}
}

// The end of a word can be what no longer fits.
func TestStatusFitsWithAWordThatEndsAtTheLimit(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	for _, end := range []string{"--", "//", "-/"} {
		name := strings.Repeat("x", 69) + end
		write(t, project, ".production-line/PROJECT.md", "# Project — "+name+"\n\n- Status: PROPOSED\n")
		want := "Project   " + name[:70] + "\n          " + name[70:] + "\n"
		if got := succeeds(t, project, program, "status"); !strings.HasPrefix(got, want) {
			t.Errorf("it prints\n%s\nwant at the start\n%s", got, want)
		}
	}
}

// Otherwise the path that is printed is not the one of the file.
func TestStatusKeepsTheSpacesInAPath(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	for _, name := range []string{"two  spaces.go", "line\nbreak.go"} {
		write(t, project, name, "")
		gitIn(t, project, "add", "--", name)
	}
	out := succeeds(t, project, program, "status", tips)
	for _, want := range []string{"two  spaces.go", "line?break.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output does not have %q:\n%s", want, out)
		}
	}
}

func TestStatusWithNothingToChooseOrToDo(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")

	if err := os.RemoveAll(filepath.Join(project, tips)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, project, "checkout", "-q", "--detach")
	want := "Project   bill\nBranch    none, HEAD is detached\nFeature   none: there is no feature yet\n"
	if got := succeeds(t, project, program, "status"); got != want {
		t.Errorf("without a feature it prints\n%s\nwant\n%s", got, want)
	}

	review := "# Review\n\n## Findings\n\nNone.\n"
	if err := os.MkdirAll(filepath.Join(project, tips), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, project, tips+"/REVIEW.md", review)
	want = "Project   bill\nBranch    none, HEAD is detached\nFeature   " + tips + "\nNext      nothing\n" +
		"          " + tips + "/REVIEW.md: every finding is settled,\n" +
		"          and nothing is left\nBlockers  none\n"
	if got := succeeds(t, project, program, "status", tips); got != want {
		t.Errorf("without anything left it prints\n%s\nwant\n%s", got, want)
	}

	write(t, project, ".production-line/PROJECT.md", "# Project — bill\n\n- Status: PROPOSED\n")
	want = "Project   bill\nBranch    none, HEAD is detached\nFeature   none\nNext      decide\n" +
		"          .production-line/PROJECT.md:3: the Status is PROPOSED, not APPROVED\nBlockers  none\n"
	if got := succeeds(t, project, program, "status"); got != want {
		t.Errorf("before the approval it prints\n%s\nwant\n%s", got, want)
	}
}

func TestStatusReportsAnError(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	stdout, stderr, code := runIn(t, project, program, "", "status", "--json", "typo")
	want := "spl: there is no directory typo (path from the root of the repository)\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("exit code %d, stdout %q, stderr %q, want 1 and %q on stderr", code, stdout, stderr, want)
	}
}

// The option can come before or after the feature, and what looks like another one is no feature.
func TestStatusReadsItsArguments(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	before := succeeds(t, project, program, "status", "--json", tips)
	if after := succeeds(t, project, program, "status", tips, "--json"); after != before {
		t.Errorf("with the option at the end it prints\n%s\nwant\n%s", after, before)
	}
	for _, args := range [][]string{{"status", "--jsn"}, {"status", "-h"}, {"status", tips, tips}, {"status", ""}} {
		stdout, stderr, code := runIn(t, project, program, "", args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "spl status [--json] [feature-dir]") {
			t.Errorf("spl %q: exit code %d, stdout %q, stderr %q, want 2 and the usage on stderr",
				args, code, stdout, stderr)
		}
	}
}
