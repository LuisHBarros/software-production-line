// Package testrepo makes throwaway repositories for the tests of spl.
package testrepo

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

// New copies the fixture of a stack into a Git repository that ends with the test, and returns
// its directory. As in the shell tests, the project is committed on main, @COMMIT@ in its
// artifacts is the first commit, and the branch is feature/x.
//
// Until the test ends, the settings of Git and of a session of the loop are gone from the
// environment, and a stub that fails comes before every real agent. So the test cannot be parallel.
func New(t testing.TB, stack string) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..", "..")
	fixture := filepath.Join(root, "tests", "fixtures", stack, "project")
	if _, err := os.Stat(fixture); err != nil {
		t.Fatalf("no fixture for the stack %s: %v", stack, err)
	}
	cleanEnvironment(t)
	stubAgents(t, filepath.Join(root, "adapters"))

	directory := filepath.Join(t.TempDir(), "project")
	if err := os.CopyFS(directory, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	git(t, directory, "init", "-q", "-b", "main")
	git(t, directory, "config", "user.name", "test")
	git(t, directory, "config", "user.email", "test@example.com")
	git(t, directory, "config", "maintenance.auto", "false") // after a commit it can go on in the background, with files of its own
	git(t, directory, "add", "-A")
	git(t, directory, "commit", "-qm", "start")
	nameCommit(t, directory, git(t, directory, "rev-parse", "HEAD"))
	git(t, directory, "commit", "-qam", "docs: name the commit")
	git(t, directory, "switch", "-qc", "feature/x")
	return directory
}

// cleanEnvironment does what tests/helpers.sh does when it is loaded.
func cleanEnvironment(t testing.TB) {
	t.Helper()
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		for _, prefix := range []string{"GIT_", "PL_", "PRODUCTION_LINE_"} {
			if strings.HasPrefix(name, prefix) {
				t.Setenv(name, value) // restores it after the test
				os.Unsetenv(name)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
}

// stubAgents puts a stub of every agent first in PATH. An adapter has the name of its agent.
func stubAgents(t testing.TB, adapters string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(adapters, "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no adapters in %s: %v", adapters, err)
	}
	stubs := t.TempDir()
	stub := []byte("#!/bin/sh\necho \"the tests have no real $0\" >&2\nexit 99\n")
	for _, file := range files {
		agent := strings.TrimSuffix(filepath.Base(file), ".sh")
		if err := os.WriteFile(filepath.Join(stubs, agent), stub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// nameCommit replaces @COMMIT@ in the Markdown files.
func nameCommit(t testing.TB, directory, commit string) {
	t.Helper()
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, bytes.ReplaceAll(text, []byte("@COMMIT@"), []byte(commit)), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func git(t testing.TB, directory string, args ...string) string {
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
