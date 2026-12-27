package gitx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Full is the full SHA of a commit, and empty if there is none with this name.
func (r Repository) Full(commit string) (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	sha := git.sha(commit)
	return sha, git.err
}

// Tagged has the commits in the history of HEAD that have the trailer Production-Line, the newest
// first. Those of a branch stay there when it is merged.
func (r Repository) Tagged() ([]Entry, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	var found []Entry
	// The name of a trailer can be in capitals or not. To look for the text first is much faster.
	for _, entry := range git.entries("--topo-order", "--regexp-ignore-case", "--fixed-strings",
		"--grep=production-line", "HEAD") {
		if entry.Trailer != "" {
			found = append(found, entry)
		}
	}
	return found, git.err
}

// diffCommand is git diff as it is without the settings of a person, which can change what it prints
// or run another program.
var diffCommand = []string{"diff", "--patch", "--no-color", "--no-ext-diff", "--no-textconv",
	"--src-prefix=a/", "--dst-prefix=b/", "--unified=3", "--inter-hunk-context=0",
	"--find-renames", "-l1000", "--diff-algorithm=default", "--indent-heuristic", "-O/dev/null",
	"--submodule=short", "--ignore-submodules=untracked"}

// Diff is what git diff prints for two commits. The flags are more options for it.
func (r Repository) Diff(from, to string, flags ...string) (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	text := git.diff(flags, git.commit(from), git.commit(to))
	return text, git.err
}

// DiffWorktree is what git diff prints for a commit and the worktree. Unlike for git diff alone, the
// files that Git does not track yet are new files, unless it ignores them.
func (r Repository) DiffWorktree(commit string, flags ...string) (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	sha := git.commit(commit)
	if untracked := git.paths("ls-files", "-z", "--others", "--exclude-standard"); len(untracked) > 0 {
		directory, err := os.MkdirTemp("", "spl-index-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(directory)
		git.track(untracked, filepath.Join(directory, "index"))
	}
	text := git.diff(flags, sha)
	return text, git.err
}

// DiffTexts is what git diff prints for two texts of a file: the one of a commit, and the one that the next commit gives
// it. Git can change that one first, for example its line ends. The names in the output are not the one of the file.
func (r Repository) DiffTexts(name, before, after string) (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	// Git compares objects. These two are in a directory of their own, so the repository stays as it is.
	directory, err := os.MkdirTemp("", "spl-objects-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(directory)
	objects := git.placeOf("objects")
	git.env = append(git.env, "GIT_OBJECT_DIRECTORY="+directory, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+strconv.Quote(objects))
	object := func(text, how string) string {
		return strings.TrimSuffix(git.run(text, false, "hash-object", "-w", "--stdin", how), "\n")
	}
	text := git.diff([]string{"--text"}, object(before, "--no-filters"), object(after, "--path="+name))
	return text, git.err
}

// commit is the full SHA of a commit that has to exist.
func (r *reader) commit(name string) string {
	sha := r.sha(name)
	if sha == "" {
		r.fail(fmt.Errorf("there is no commit %s", name))
	}
	return sha
}

func (r *reader) diff(flags []string, commits ...string) string {
	r.env = append(r.env, "GIT_DIFF_OPTS=") // more options from a person
	args := append(append(append([]string{}, diffCommand...), flags...), commits...)
	return r.run("", false, append(args, "--")...)
}

// track lets the next commands use a copy of the index that has these files too, because git diff
// finds only files in the index. The index of the worktree stays as it is.
func (r *reader) track(files []string, index string) {
	if original := r.placeOf("index"); r.err == nil {
		r.fail(copyIndex(original, index))
	}
	// An entry of an empty file. Git sees that the one on the disk is another one, and reads that. It
	// leaves out a path that ends in a slash, which is another repository.
	empty := r.line("hash-object", "--stdin")
	var entries strings.Builder
	for _, file := range files {
		fmt.Fprintf(&entries, "100644 %s\t%s\x00", empty, file)
	}
	r.env = append(r.env, "GIT_INDEX_FILE="+index)
	r.run(entries.String(), false, "update-index", "-z", "--index-info")
}

// copyIndex keeps the time, because Git reads a file again if it is not older than the index. A
// repository without tracked files can have no index.
func copyIndex(from, to string) error {
	info, err := os.Stat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.WriteFile(to, content, 0o600); err != nil {
		return err
	}
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}
