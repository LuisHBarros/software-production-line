package testrepo_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const root = "../../.."

func git(t *testing.T, directory string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = directory
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// files has the path and the permission to execute of every file below directory, without .git.
func files(t *testing.T, directory string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(directory, path)
		found = append(found, fmt.Sprintf("%s %t", name, info.Mode()&0o100 != 0))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// contents joins the files with these names, each followed by a NUL.
func contents(t *testing.T, directory, names string) string {
	t.Helper()
	var all strings.Builder
	for name := range strings.SplitSeq(strings.TrimSuffix(names, "\x00"), "\x00") {
		text, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(text)
	}
	return all.String()
}

func TestNewCopiesAFixtureIntoARepository(t *testing.T) {
	for stack, project := range map[string]string{
		"go":         ".production-line/PROJECT.md",
		"python":     "docs/PROJECT.md",
		"typescript": ".production-line/PROJECT.md",
	} {
		t.Run(stack, func(t *testing.T) {
			directory := testrepo.New(t, stack)

			want := files(t, filepath.Join(root, "tests", "fixtures", stack, "project"))
			if got := files(t, directory); !slices.Equal(got, want) {
				t.Errorf("files %q, want %q", got, want)
			}
			if top := git(t, directory, "rev-parse", "--show-prefix"); top != "" {
				t.Errorf("%s is not the root of a repository, but %s in one", directory, top)
			}
			if branch := git(t, directory, "branch", "--show-current"); branch != "feature/x" {
				t.Errorf("on the branch %q, want feature/x", branch)
			}
			if changes := git(t, directory, "status", "--porcelain"); changes != "" {
				t.Errorf("uncommitted changes:\n%s", changes)
			}

			// The placeholder for the commit that the artifacts describe is filled in.
			text, err := os.ReadFile(filepath.Join(directory, project))
			if err != nil {
				t.Fatal(err)
			}
			start := git(t, directory, "rev-parse", "main^")
			if !strings.Contains(string(text), "- Discovered at: "+start+"\n") {
				t.Errorf("%s does not name the first commit, %s", project, start)
			}
			names := git(t, directory, "ls-files", "-z")
			if strings.Contains(contents(t, directory, names), "@COMMIT@") {
				t.Error("a file still has @COMMIT@")
			}
		})
	}
}

// Every adapter has the name of its agent.
func TestNewPutsAFailingStubOfEveryAgentFirst(t *testing.T) {
	adapters, err := filepath.Glob(filepath.Join(root, "adapters", "*.sh"))
	if err != nil || len(adapters) == 0 {
		t.Fatalf("no adapters: %v", err)
	}
	// Real agents, as far as the test can tell, that must not be found.
	real := t.TempDir()
	for _, adapter := range adapters {
		agent := strings.TrimSuffix(filepath.Base(adapter), ".sh")
		if err := os.WriteFile(filepath.Join(real, agent), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", real+string(os.PathListSeparator)+os.Getenv("PATH"))

	testrepo.New(t, "go")

	for _, adapter := range adapters {
		agent := strings.TrimSuffix(filepath.Base(adapter), ".sh")
		out, err := exec.Command(agent).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 99 {
			t.Errorf("%s: %v, want exit status 99", agent, err)
		}
		if !strings.Contains(string(out), "the tests have no real") {
			t.Errorf("%s printed %q", agent, out)
		}
	}
}

// The tests may run inside a session of the loop, or in a hook of Git.
func TestNewIgnoresTheEnvironmentOfASession(t *testing.T) {
	names := []string{"GIT_DIR", "GIT_INDEX_FILE", "PL_TASK", "PRODUCTION_LINE_DIR"}
	for _, name := range names {
		t.Setenv(name, filepath.Join(t.TempDir(), "missing"))
	}

	directory := testrepo.New(t, "go")

	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			t.Errorf("%s is still set to %s", name, value)
		}
	}
	if branch := git(t, directory, "branch", "--show-current"); branch != "feature/x" {
		t.Errorf("on the branch %q, want feature/x", branch)
	}
}

// recorder takes the place of a test that is expected to fail.
type recorder struct {
	testing.TB
	message string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatal(args ...any) {
	r.message = fmt.Sprint(args...)
	runtime.Goexit()
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Fatal(fmt.Sprintf(format, args...))
}

func TestNewNamesAnUnknownStack(t *testing.T) {
	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		testrepo.New(r, "cobol")
	}()
	<-done
	if !strings.Contains(r.message, "cobol") {
		t.Errorf("the message %q does not name the stack", r.message)
	}
}
