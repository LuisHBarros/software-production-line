package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// literal lets Git take the characters of a pattern in a path as they are.
const literal = "GIT_LITERAL_PATHSPECS=1"

// noRenames shows a renamed file as one that is gone and one that is new.
const noRenames = "--no-renames"

// Content is a file with the text that a commit gives it.
type Content struct{ Name, Text string }

// Commit commits these files as they are on the disk, and nothing else, and returns the SHA. It runs the hooks of the
// project. If it fails, the index is as before. If a hook put something else into the commit, it returns the SHA and an
// error, because spl rewrites no history.
func (r Repository) Commit(ctx context.Context, message string, contents []Content) (sha string, err error) {
	var files []string
	for _, content := range contents {
		files = append(files, content.Name)
	}
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	git.env = append(git.env, literal)
	before := git.commitOfHEAD()
	known := git.paths(append([]string{"ls-files", "-z", "--"}, files...)...)
	if git.err != nil {
		return "", git.err
	}
	unknown := slices.DeleteFunc(slices.Clone(files), func(file string) bool { return slices.Contains(known, file) })
	if len(unknown) > 0 { // git commit takes only files that the index has
		err = git.write(ctx, "", append([]string{"add", "--"}, exactly(unknown)...)...)
	}
	if err == nil {
		err = git.write(ctx, message, append([]string{"commit", "--quiet", "--cleanup=verbatim", "--file=-", "--only", "--"}, exactly(files)...)...)
	}
	sha = git.commitOfHEAD()
	if sha != before {
		// If something failed after the commit, it is there nevertheless.
		more := git.more(before, sha, files)
		if err != nil && more != nil {
			return "", err // somebody else can have made it
		}
		return sha, more
	}
	if err == nil {
		err = errors.New("git commit made no commit")
	}
	if len(unknown) > 0 {
		undo := append([]string{"rm", "--quiet", "--cached", "--force", "--ignore-unmatch", "--"}, exactly(unknown)...)
		err = errors.Join(err, git.write(context.WithoutCancel(ctx), "", undo...))
	}
	return "", errors.Join(err, git.err)
}

// exactly does what literal does, but only for one command and not for the hooks that it starts.
func exactly(files []string) []string {
	var found []string
	for _, file := range files {
		found = append(found, ":(literal)"+file)
	}
	return found
}

// commitOfHEAD is empty if there is no commit yet.
func (r *reader) commitOfHEAD() string { return r.answer(revParse, "-q", "--verify", "HEAD") }

// more is an error if the commit has something else than these files as they are on the disk.
func (r *reader) more(before, sha string, files []string) error {
	if r.answer(revParse, "-q", "--verify", sha+"^") != before {
		return errors.Join(r.err, fmt.Errorf("%.10s does not follow %.10s, which was the last commit", sha, before))
	}
	others := slices.DeleteFunc(r.paths("diff-tree", "-r", "--root", "--no-commit-id", noRenames, "--name-only", "-z", sha),
		func(file string) bool { return slices.Contains(files, file) })
	if len(others) > 0 {
		return fmt.Errorf("a hook of the project put more into %.10s: %s", sha, strings.Join(others, ", "))
	}
	if r.differ(files) {
		return fmt.Errorf("a hook of the project committed another text in %.10s than the one of the file", sha)
	}
	return r.err
}

// patience is how long a program gets to clean up after nobody waits for it any more.
const patience = 5 * time.Second

// write runs a command that changes the repository. So it has the settings of the person, and not those of everyCommand.
func (r *reader) write(ctx context.Context, input string, args ...string) error {
	found, err := Command(r.root, args...)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, found.Path, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = found.Dir, found.Environ(), strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	// A session of its own: nothing in a hook reads the keys that are for spl, and all of it ends together.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = patience
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], errors.Join(context.Cause(ctx), err), strings.TrimSpace(out.String()))
	}
	return nil
}

// Staged has the files that git commit would take.
func (r Repository) Staged() ([]string, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	return git.paths("diff", "--cached", "--name-only", noRenames, "--ignore-submodules=none", "-z"), git.err
}

// Differ says if one of the files is not as in HEAD, also because it is new.
func (r Repository) Differ(files []string) (bool, error) {
	git, err := r.reader()
	if err != nil {
		return false, err
	}
	git.env = append(git.env, literal)
	return git.differ(files), git.err
}

func (r *reader) differ(files []string) bool {
	return len(r.paths(append([]string{"status", "--porcelain", noRenames, "--untracked-files=all", "--ignored=matching", "-z", "--"},
		files...)...)) > 0
}

// Locked says if a loop runs in the worktree, or a session that outlived its loop.
func (r Repository) Locked() (bool, error) {
	git, err := r.reader()
	if err != nil {
		return false, err
	}
	directory := git.line(revParse, "--absolute-git-dir")
	return git.locked(filepath.Join(directory, "production-line.lock")), git.err
}
