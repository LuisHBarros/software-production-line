package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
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

// Commit commits these files with these texts and nothing else, and returns the SHA. It never reads the files on the
// disk: another text can be there by now, and stays as a change. The hooks of the project run as for git commit, but if
// they change what the commit would have, there is none, and the same is true if somebody else commits in the meantime.
// If there is a SHA and an error too, the commit is there, and the error says what is left to do.
func (r Repository) Commit(ctx context.Context, message string, contents []Content) (sha string, err error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	directory, err := os.MkdirTemp("", "spl-commit-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(directory)
	d := &draft{reader: git, index: "GIT_INDEX_FILE=" + filepath.Join(directory, "index")}
	tree, err := d.tree(ctx, filepath.Join(directory, "index"), contents)
	if err != nil {
		return "", err
	}
	if sha, err = d.commitTree(ctx, tree, message); err != nil {
		return "", err
	}
	if err := errors.Join(ctx.Err(), git.err); err != nil {
		return "", err
	}
	// From here on it only takes a moment, and half of it would be worse than a late end.
	final := context.WithoutCancel(ctx)
	subject, _, _ := strings.Cut(message, "\n")
	_, err = git.write(final, nil, "", "update-ref", "-m", "commit: "+subject, "HEAD", sha, d.before)
	if now := git.commitOfHEAD(); err != nil && now != sha {
		if now != d.before {
			err = fmt.Errorf("somebody else committed in the meantime: %.10s", now)
		}
		return "", err
	}
	err = git.unstage(final, contents)
	// Git ignores what this one says, too.
	_, _ = git.write(ctx, nil, "", hookRun("post-commit")...)
	return sha, err
}

// draft is a commit that nobody sees yet: no branch has it, and the files are in an index of its own.
type draft struct {
	*reader
	index  string // the variable for it
	before string // the last commit, or empty if there is none
}

// tree makes the tree of the last commit with these files in it, and lets a hook look at it.
func (d *draft) tree(ctx context.Context, index string, contents []Content) (string, error) {
	for _, other := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		if d.answer(revParse, "-q", "--verify", other) != "" {
			return "", fmt.Errorf("there is a %s, so another commit is not complete yet. End it first", other)
		}
	}
	d.before = d.commitOfHEAD()
	// With a copy of the index, Git does not have to read all files again for the hooks.
	if original := d.at(d.line(revParse, "--git-path", "index")); d.err == nil {
		d.fail(copyIndex(original, index))
	}
	if d.err != nil {
		return "", d.err
	}
	start := []string{"read-tree", "--reset", d.before}
	if d.before == "" {
		start = []string{"read-tree", "--empty"}
	}
	if _, err := d.make(ctx, "", start...); err != nil {
		return "", err
	}
	d.env = append(d.env, literal, d.index)
	for _, content := range contents {
		if err := d.add(ctx, content); err != nil {
			return "", err
		}
	}
	tree, err := d.make(ctx, "", writeTree)
	if err != nil {
		return "", err
	}
	if d.before != "" && tree == d.line(revParse, d.before+"^{tree}") {
		return "", errors.New("the last commit has these texts already")
	}
	if err := d.hook(ctx, "pre-commit"); err != nil {
		return "", err
	}
	after, err := d.make(ctx, "", writeTree)
	if err == nil && after != tree {
		err = fmt.Errorf("a hook of the project changed what the commit would have: %s. So it is not what you saw",
			strings.Join(d.paths(diffTree, "-r", noRenames, "--name-only", "-z", tree, after), ", "))
	}
	return tree, errors.Join(err, d.err)
}

// add puts a text into the index as git add would do it with a file. A file that is executable stays that.
func (d *draft) add(ctx context.Context, content Content) error {
	blob, err := d.make(ctx, content.Text, "hash-object", "-w", "--stdin", "--path="+content.Name)
	if err != nil {
		return err
	}
	mode := "100644"
	if strings.HasPrefix(d.line("ls-files", "--stage", "--", content.Name), "100755 ") {
		mode = "100755"
	}
	_, err = d.make(ctx, "", "update-index", "--add", "--cacheinfo", mode+","+blob+","+content.Name)
	return err
}

// commitTree makes the commit, with the message that the hooks leave.
func (d *draft) commitTree(ctx context.Context, tree, message string) (string, error) {
	file := d.at(d.line(revParse, "--git-path", "COMMIT_EDITMSG"))
	if d.err != nil {
		return "", d.err
	}
	if err := os.WriteFile(file, []byte(message), 0o644); err != nil {
		return "", err
	}
	if err := d.hook(ctx, "prepare-commit-msg", file, "message"); err != nil {
		return "", err
	}
	if err := d.hook(ctx, "commit-msg", file); err != nil {
		return "", err
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(text)) == "" {
		return "", errors.New("a hook of the project left no message")
	}
	args := []string{"commit-tree", tree, "-F", "-"}
	if d.before != "" {
		args = append(args, "-p", d.before)
	}
	if d.answer("config", "--type=bool", "--get", "commit.gpgSign") == "true" {
		args = append(args, "-S")
	}
	return d.make(ctx, string(text), args...)
}

const writeTree = "write-tree"

// make runs a command that only makes objects or changes the index of the draft, so no hook has to know.
func (d *draft) make(ctx context.Context, input string, args ...string) (string, error) {
	out, err := d.write(ctx, []string{d.index}, input, append(slices.Clone(everyCommand), args...)...)
	return strings.TrimSuffix(out, "\n"), err
}

// hook runs one of the project, if it has it, with what git commit gives it when no editor opens.
func (d *draft) hook(ctx context.Context, name string, args ...string) error {
	_, err := d.write(ctx, []string{d.index, "GIT_EDITOR=:"}, "", hookRun(name, args...)...)
	return err
}

func hookRun(name string, args ...string) []string {
	return append([]string{"hook", "run", "--ignore-missing", name, "--"}, args...)
}

// unstage gives these files in the index the text of the last commit. Other programs, like an editor, lock the index
// for a moment now and then.
func (r *reader) unstage(ctx context.Context, contents []Content) error {
	var names, exactly []string
	for _, content := range contents {
		names = append(names, content.Name)
		exactly = append(exactly, ":(literal)"+content.Name)
	}
	var err error
	for range 10 {
		if _, err = r.write(ctx, nil, "", append([]string{"reset", "--quiet", "--"}, exactly...)...); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("the index still has the old text, so the next commit would take this one back. "+
		"To prevent that, run: git reset -- %s (%w)", strings.Join(names, " "), err)
}

// commitOfHEAD is empty if there is no commit yet.
func (r *reader) commitOfHEAD() string { return r.answer(revParse, "-q", "--verify", "HEAD") }

// at is the path that Git means, which can be relative to the directory.
func (r *reader) at(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(r.root, path)
}

// patience is how long a program gets to clean up after nobody waits for it any more.
const patience = 5 * time.Second

// write runs a command that changes the repository, and returns what it prints. It has the settings of the person, and
// not those of everyCommand.
func (r *reader) write(ctx context.Context, env []string, input string, args ...string) (string, error) {
	found, err := Command(r.root, args...)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, found.Path, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = found.Dir, append(found.Environ(), env...), strings.NewReader(input)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	// A session of its own: nothing in a hook reads the keys that are for spl, and all of it ends together.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = patience
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", named(args), errors.Join(context.Cause(ctx), err), strings.TrimSpace(said.String()))
	}
	return out.String(), nil
}

// named is the command, or the hook, that an error is about.
func named(args []string) string {
	switch args[0] {
	case everyCommand[0]:
		return args[len(everyCommand)]
	case "hook":
		return "hook " + args[slices.Index(args, "--")-1]
	}
	return args[0]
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
	found := git.paths(append([]string{"status", "--porcelain", noRenames, "--untracked-files=all", "--ignored=matching", "-z", "--"},
		files...)...)
	return len(found) > 0, git.err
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
