package gitx_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// hook makes a hook of the project.
func hook(t *testing.T, root, name, script string) {
	t.Helper()
	path := filepath.Join(root, ".git", "hooks", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCommitHasOnlyItsFiles(t *testing.T) {
	root := testrepo.New(t, "go")
	const odd = "docs/ünusual (1)*.md"
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	const fits = "docs/ünusual (1)x.md"
	write(t, root, fits, "it fits the pattern\n")
	git(t, root, "add", fits)
	git(t, root, "commit", "-qm", "more")
	git(t, root, "config", "commit.cleanup", "strip")
	write(t, root, fits, "changed\n")
	write(t, root, odd, "new\n")
	write(t, root, "README.md", "changed\n")
	write(t, root, "bill.go", "package bill\n")
	message := "docs: a subject\n\n# a line that Git takes for a comment\n> \"more\"  \n"
	before := git(t, root, "rev-parse", "HEAD")

	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), message, []string{"README.md", odd})

	if err != nil || sha != git(t, root, "rev-parse", "HEAD") || git(t, root, "rev-parse", "HEAD^") != before {
		t.Fatalf("the commit is %q, and %v", sha, err)
	}
	if got := git(t, root, "-c", "core.quotePath=false", "show", "--format=", "--name-only", "HEAD"); got != "README.md\n"+odd {
		t.Errorf("the commit has %q", got)
	}
	if got := git(t, root, "log", "-1", "--format=%B"); got != strings.TrimSpace(message) {
		t.Errorf("the message is %q, want %q", got, message)
	}
	if got := git(t, root, "-c", "core.quotePath=false", "status", "--porcelain"); got != "M bill.go\n M \"docs/ünusual (1)x.md\"" {
		t.Errorf("the other changes are %q", got)
	}
}

// A hook can commit another text than the one that the person has seen.
func TestAHookThatChangesAFile(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "README.md", "changed\n")
	hook(t, root, "pre-commit", "echo mine >README.md; git add README.md; echo changed >README.md")
	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x", []string{"README.md"})
	if err == nil || sha != git(t, root, "rev-parse", "HEAD") || !strings.Contains(err.Error(), "committed another text in "+sha[:10]) {
		t.Errorf("the commit is %q and the error %v", sha, err)
	}
}

// The person still has what they had before.
func TestACommitThatFailsLeavesTheIndex(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "new.md", "new\n")
	write(t, root, "README.md", "staged\n")
	git(t, root, "add", "README.md")
	write(t, root, "README.md", "changed after that\n")
	before, head := git(t, root, "status", "--porcelain"), git(t, root, "rev-parse", "HEAD")
	files := []string{"README.md", "new.md"}
	repository := gitx.Repository{Root: root}

	hook(t, root, "pre-commit", "echo no tabs please; exit 1")
	if _, err := repository.Commit(context.Background(), "docs: x", files); err == nil || !strings.Contains(err.Error(), "no tabs please") {
		t.Errorf("the error is %v, want what the hook says", err)
	}
	if got := git(t, root, "status", "--porcelain"); got != before || git(t, root, "rev-parse", "HEAD") != head {
		t.Errorf("the changes are %q, want %q", got, before)
	}

	hook(t, root, "pre-commit", "sleep 60")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if _, err := repository.Commit(ctx, "docs: x", files); err == nil || time.Since(begin) > 20*time.Second {
		t.Errorf("the error is %v after %s, want one as soon as nobody waits", err, time.Since(begin))
	}
	if got := git(t, root, "status", "--porcelain"); got != before || git(t, root, "rev-parse", "HEAD") != head {
		t.Errorf("the changes are %q then, want %q", got, before)
	}
}

func TestStagedDifferAndLocked(t *testing.T) {
	root := testrepo.New(t, "go")
	repository := gitx.Repository{Root: root}
	differ := func(want bool, files ...string) {
		t.Helper()
		if got, err := repository.Differ(files); err != nil || got != want {
			t.Errorf("%q differ: %t and %v, want %t", files, got, err, want)
		}
	}
	differ(false, "README.md", "bill.go")
	write(t, root, "new*.md", "new\n")
	write(t, root, "README.md", "changed\n")
	differ(true, "bill.go", "README.md")
	differ(true, "new*.md")
	differ(false, "bill.go")
	if staged, err := repository.Staged(); err != nil || len(staged) > 0 {
		t.Errorf("staged are %q and %v, want none", staged, err)
	}
	git(t, root, "add", "new*.md")
	git(t, root, "rm", "-q", "--cached", "bill.go")
	differ(true, "bill.go")
	if staged, err := repository.Staged(); err != nil || strings.Join(staged, " ") != "bill.go new*.md" {
		t.Errorf("staged are %q and %v", staged, err)
	}
	if locked, err := repository.Locked(); err != nil || locked {
		t.Errorf("without a loop it is locked: %t and %v", locked, err)
	}
}
