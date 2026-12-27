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
	git(t, root, "add", fits)
	write(t, root, odd, "new\n")
	write(t, root, "README.md", "changed\n")
	write(t, root, "bill.go", "package bill\n")
	files := []gitx.Content{{Name: "README.md", Text: "changed\n"}, {Name: odd, Text: "new\n"}}
	message := "docs: a subject\n\n# a line that Git takes for a comment\n> \"more\"  \n"
	before := git(t, root, "rev-parse", "HEAD")

	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), message, files)

	if err != nil || sha != git(t, root, "rev-parse", "HEAD") || git(t, root, "rev-parse", "HEAD^") != before {
		t.Fatalf("the commit is %q, and %v", sha, err)
	}
	if got := git(t, root, "-c", "core.quotePath=false", "show", "--format=", "--name-only", "HEAD"); got != "README.md\n"+odd {
		t.Errorf("the commit has %q", got)
	}
	if got := git(t, root, "log", "-1", "--format=%B"); got != strings.TrimSpace(message) {
		t.Errorf("the message is %q, want %q", got, message)
	}
	if got := git(t, root, "-c", "core.quotePath=false", "status", "--porcelain"); got != "M bill.go\nM  \"docs/ünusual (1)x.md\"" {
		t.Errorf("the other changes are %q", got)
	}
}

// The commit has the texts that it gets, whatever is on the disk by then. That stays there, as a change.
func TestCommitTakesNothingFromTheDisk(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "run.sh", "old\n")
	git(t, root, "add", "run.sh")
	git(t, root, "update-index", "--chmod=+x", "run.sh")
	git(t, root, "commit", "-qm", "more")
	write(t, root, "run.sh", "staged\n")
	git(t, root, "add", "run.sh")
	for _, file := range []string{"README.md", "new.md", "run.sh"} {
		write(t, root, file, "nobody saw it\n")
	}
	write(t, root, ".git/info/attributes", "new.md text\n")
	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x",
		[]gitx.Content{{Name: "README.md", Text: "seen\n"}, {Name: "new.md", Text: "new\r\nfile\r\n"}, {Name: "run.sh", Text: "run\n"}})
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"README.md": "seen", "new.md": "new\nfile", "run.sh": "run"} {
		if got := git(t, root, "show", sha+":"+file); got != want {
			t.Errorf("%s has %q in the commit, want %q", file, got, want)
		}
	}
	if got := git(t, root, "ls-tree", sha, "run.sh"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("run.sh is %q", got)
	}
	if got := git(t, root, "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("staged are %q", got)
	}
	if got := git(t, root, "diff", "--name-only", "--", "README.md", "new.md"); got != "README.md\nnew.md" {
		t.Errorf("the later edits are %q", got)
	}
}

// The hooks of the project see what will be committed, and can refuse it or change the message. If they change the
// files, it is not what the person has seen.
func TestTheHooksOfACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	head := git(t, root, "rev-parse", "HEAD")
	commit := func() (string, error) {
		return gitx.Repository{Root: root}.Commit(context.Background(), "docs: x\n", []gitx.Content{{Name: "README.md", Text: "changed\n"}})
	}
	refuses := func(want string) {
		t.Helper()
		if sha, err := commit(); err == nil || !strings.Contains(err.Error(), want) || git(t, root, "rev-parse", "HEAD") != head {
			t.Errorf("the commit is %q and the error %v, want %q", sha, err, want)
		}
		if got := git(t, root, "diff", "--cached", "--name-only"); got != "" {
			t.Errorf("staged are %q", got)
		}
	}
	hook(t, root, "pre-commit", "echo mine >README.md; git add README.md; git checkout -q HEAD -- bill.go")
	refuses("a hook of the project changed what the commit would have: README.md")
	hook(t, root, "pre-commit", "test \"$(git diff --cached --name-only)\" = README.md && test \"$(git show :README.md)\" = changed")
	hook(t, root, "commit-msg", "echo no ticket; exit 1")
	refuses("no ticket")
	hook(t, root, "commit-msg", ": >\"$1\"")
	refuses("no message")
	hook(t, root, "prepare-commit-msg", "test \"$2\" = message && echo 'Ticket: 1' >>\"$1\"")
	hook(t, root, "commit-msg", "grep -q '^Ticket: 1$' \"$1\"")
	hook(t, root, "post-commit", "git log -1 --format=%B >said; exit 1")
	if _, err := commit(); err != nil {
		t.Fatal(err)
	}
	if got := git(t, root, "log", "-1", "--format=%B"); got != "docs: x\nTicket: 1" {
		t.Errorf("the message is %q", got)
	}
	if said, err := os.ReadFile(filepath.Join(root, "said")); err != nil || !strings.HasPrefix(string(said), "docs: x\n") {
		t.Errorf("the last hook found %q and %v", said, err)
	}
}

// Such a commit would end the merge without the other half of it.
func TestNoCommitInTheMiddleOfAnotherOne(t *testing.T) {
	root := testrepo.New(t, "go")
	head := git(t, root, "rev-parse", "HEAD")
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		write(t, root, ".git/"+name, head+"\n")
		_, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x", []gitx.Content{{Name: "README.md", Text: "changed\n"}})
		if err == nil || !strings.Contains(err.Error(), "End it first") || git(t, root, "rev-parse", "HEAD") != head {
			t.Errorf("%s: the error is %v", name, err)
		}
		if err := os.Remove(filepath.Join(root, ".git", name)); err != nil {
			t.Fatal(err)
		}
	}
}

// Git signs the commits of the person if they want that, and spl does too.
func TestASignedCommit(t *testing.T) {
	root := testrepo.New(t, "go")
	program := filepath.Join(t.TempDir(), "gpg")
	if err := os.WriteFile(program, []byte("#!/bin/sh\ncat >&-\necho '[GNUPG:] SIG_CREATED ' >&2\necho signed by a test\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, root, "config", "gpg.program", program)
	for _, signs := range []string{"false", "true"} {
		git(t, root, "config", "commit.gpgSign", signs)
		sha, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x\n", []gitx.Content{{Name: "README.md", Text: signs + "\n"}})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(git(t, root, "cat-file", "commit", sha), "gpgsig signed by a test"); got != (signs == "true") {
			t.Errorf("commit.gpgSign=%s: the commit is signed: %t", signs, got)
		}
	}
}

func TestTheFirstCommit(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "--quiet")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "user.email", "test@example.com")
	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x", []gitx.Content{{Name: "a.md", Text: "a\n"}})
	if err != nil || sha != git(t, root, "rev-parse", "HEAD") || git(t, root, "ls-files") != "a.md" {
		t.Errorf("the commit is %q and the error %v", sha, err)
	}
}

// The commit is there, but the index still has the old text: the next commit would take the new one back.
func TestTheIndexIsLockedAfterTheCommit(t *testing.T) {
	root := testrepo.New(t, "go")
	contents := []gitx.Content{{Name: "README.md", Text: "changed\n"}}
	hook(t, root, "pre-commit", "touch .git/index.lock")
	sha, err := gitx.Repository{Root: root}.Commit(context.Background(), "docs: x", contents)
	if err == nil || sha != git(t, root, "rev-parse", "HEAD") || !strings.Contains(err.Error(), "git reset -- README.md") {
		t.Errorf("the commit is %q and the error %v", sha, err)
	}
	// Many programs lock it for a moment only.
	hook(t, root, "pre-commit", "(sleep 0.3; rm .git/index.lock) >&- 2>&- &")
	contents[0].Text = "changed again\n"
	if sha, err := (gitx.Repository{Root: root}).Commit(context.Background(), "docs: x", contents); err != nil {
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
	files := []gitx.Content{{Name: "README.md", Text: "changed after that\n"}, {Name: "new.md", Text: "new\n"}}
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
