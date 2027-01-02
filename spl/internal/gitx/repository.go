package gitx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Repository answers questions about the commits of a worktree, and changes nothing there.
type Repository struct {
	Root string // of the worktree
}

// Entry is a commit with its message.
type Entry struct {
	Commit
	Message string
}

func (r Repository) reader() (*reader, error) {
	root, err := filepath.Abs(r.Root)
	return &reader{root: root}, err
}

// sha is the full SHA of a commit, or empty if there is none with this name.
func (r *reader) sha(commit string) string {
	return r.answer(revParse, "-q", "--verify", "--end-of-options", commit+"^{commit}")
}

// Exists says if there is a commit with this name.
func (r Repository) Exists(commit string) (bool, error) {
	git, err := r.reader()
	if err != nil {
		return false, err
	}
	sha := git.sha(commit)
	return sha != "", git.err
}

// Contains says if HEAD is this commit or has it in its history.
func (r Repository) Contains(commit string) (bool, error) {
	git, err := r.reader()
	if err != nil {
		return false, err
	}
	sha := git.sha(commit)
	if sha == "" {
		return false, git.err
	}
	return git.answer("merge-base", "HEAD", sha) == sha, git.err
}

// File is the text of a file in a commit, and false if the commit does not have it.
func (r Repository) File(commit, path string) (string, bool, error) {
	git, err := r.reader()
	if err != nil {
		return "", false, err
	}
	// Git takes <commit>:./<path> in any form, and other paths only as they are in the tree.
	if rest, ok := strings.CutPrefix(path, "./"); ok {
		path = filepath.Clean(rest)
	}
	sha := git.sha(commit)
	if sha == "" || !filepath.IsLocal(path) {
		return "", false, git.err
	}
	git.env = append(git.env, literal)
	// The object of a submodule is not in this repository, so Git can only say here what it is.
	entry, _, _ := strings.Cut(git.run("", false, "ls-tree", "--full-tree", "-z", sha, "--", path), "\x00")
	about, name, _ := strings.Cut(entry, "\t") // "<mode> <type> <object>", and the path
	fields := strings.Fields(about)
	if len(fields) != 3 || fields[1] != "blob" || name != path {
		return "", false, git.err
	}
	text := git.run("", false, "cat-file", "blob", fields[2])
	return text, git.err == nil, git.err
}

// AsCommitted says if a file is the one of the last commit: a regular file at that path with the same content, or none in
// both. Git status would not say it, for example for a file behind a link or with a mark in the index.
func (r Repository) AsCommitted(path string) (bool, error) {
	committed, inHead, err := r.File("HEAD", path)
	if err != nil {
		return false, err
	}
	file := filepath.Join(r.Root, path)
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return !inHead, nil
	}
	if err != nil || !inHead || !info.Mode().IsRegular() {
		return false, err
	}
	text, err := os.ReadFile(file)
	if err != nil || string(text) == committed {
		return err == nil, err
	}
	// Git can write a file in another way than it has it, for example with other line ends.
	git, err := r.reader()
	if err != nil {
		return false, err
	}
	return git.line("hash-object", "--path="+path, "--", path) == git.line(revParse, "HEAD:"+path), git.err
}

// Files has the paths in a commit, also those of submodules, and none if there is no such commit.
func (r Repository) Files(commit string) ([]string, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	sha := git.sha(commit)
	if sha == "" {
		return nil, git.err
	}
	return git.paths("ls-tree", "-r", "--full-tree", "--name-only", "-z", sha), git.err
}

// Changed has the files that differ between a commit and HEAD. The places are pathspecs.
func (r Repository) Changed(since string, places []string) ([]string, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	files := git.paths(append([]string{"diff", "--name-only", noRenames, "-z", since, "HEAD", "--"}, places...)...)
	return files, git.err
}

// Since has the commits that HEAD has and this commit does not, the newest first. With places, which
// are pathspecs, it has only those that change something there.
func (r Repository) Since(commit string, places ...string) ([]Entry, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	// Otherwise Git leaves out a branch whose changes are gone after its merge.
	args := append([]string{"--full-history", "HEAD", "--not", commit, "--"}, places...)
	return git.entries(args...), git.err
}

// Last is the last commit of HEAD that changed one of these files, and false if there is none.
func (r Repository) Last(files ...string) (Entry, bool, error) {
	git, err := r.reader()
	if err != nil {
		return Entry{}, false, err
	}
	args := []string{"--max-count=1", "HEAD", "--"}
	for _, file := range files {
		args = append(args, ":(literal)"+file)
	}
	found := git.entries(args...)
	if len(found) == 0 {
		return Entry{}, false, git.err
	}
	return found[0], true, git.err
}

// Line has the commits of the branch itself since the base branch, the newest first. The loop looks
// for an interrupted task only there, and so not in the commits of a branch that was merged.
func (r Repository) Line(base string) ([]Entry, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	return git.entries(append([]string{"--first-parent", "HEAD", "--not"}, git.bases(base)...)...), git.err
}

// entries has the commits that rev-list prints for these arguments.
func (r *reader) entries(args ...string) []Entry {
	out := r.run("", false, append([]string{"rev-list",
		"--format=%x00%(trailers:key=Production-Line,valueonly)%x00%B%x00"}, args...)...)
	// "commit <SHA>", the values of the trailers and the message, with a NUL after each.
	parts := strings.Split(out, "\x00")
	var found []Entry
	for i := 0; i+2 < len(parts); i += 3 {
		sha := strings.TrimPrefix(strings.TrimSpace(parts[i]), "commit ")
		found = append(found, Entry{Commit: newCommit(sha, parts[i+1]), Message: parts[i+2]})
	}
	return found
}

// Directory is the Git directory of the worktree, where the loop keeps its files.
func (r Repository) Directory() (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	return git.line(revParse, "--absolute-git-dir"), git.err
}

// CommonDirectory is the Git directory that all worktrees of the repository share.
func (r Repository) CommonDirectory() (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	directory := git.line(revParse, "--git-common-dir")
	if git.err != nil || filepath.IsAbs(directory) {
		return directory, git.err
	}
	// It is relative to the real place of the worktree, also if the root is a link to it.
	root, err := filepath.EvalSymlinks(git.root)
	return filepath.Join(root, directory), err
}

// Head is the branch, which is empty if HEAD is on none, and the SHA of its commit.
func (r Repository) Head() (branch, sha string, err error) {
	git, err := r.reader()
	if err != nil {
		return "", "", err
	}
	branch = git.branch()
	sha = git.head()
	return branch, sha, git.err
}

// SessionFile is where the loop keeps what it knows about a session of this feature that it has not
// accepted: state_file in scripts/loop/session.sh.
func (r Repository) SessionFile(branch, feature string) (string, error) {
	git, err := r.reader()
	if err != nil {
		return "", err
	}
	file := git.sessionFile(git.line(revParse, "--absolute-git-dir"), branch, feature)
	return file, git.err
}

// SessionFiles are the files of the loop in this worktree, each about a session that it has not accepted.
func (r Repository) SessionFiles() ([]string, error) {
	directory, err := r.Directory()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	var files []string
	for _, entry := range entries {
		if isSessionFile(entry.Name()) {
			files = append(files, filepath.Join(directory, entry.Name()))
		}
	}
	return files, err
}

// RunningSession has the values of the state file for the session that a loop has just started in this worktree, before
// it commits anything, and none if there is no such file. A loop that was killed can leave files for other features:
// they count only if they fit the branch and HEAD, and of those the one that was written last.
func (r Repository) RunningSession() (map[string]string, error) {
	branch, head, err := r.Head()
	if err != nil {
		return nil, err
	}
	files, err := r.SessionFiles()
	if err != nil {
		return nil, err
	}
	git := &reader{}
	var last time.Time
	var found map[string]string
	for _, file := range files {
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(last) {
			continue // the loop can have removed it
		}
		session := git.recorded(file)
		if session["feature"] != "" && session["branch"] == branch && session["before"] == head && session["ended"] == "" {
			last, found = info.ModTime(), session
		}
	}
	return found, git.err
}

// Recorded has the values of the state file of a loop, like "task" and "stage". It has none if there
// is no such file. Of a key that is there more than once it has the last value.
func Recorded(file string) (map[string]string, error) {
	r := &reader{}
	return r.recorded(file), r.err
}

// RecordedAll has every value of one key in the state file of a loop, in the order of the file, like
// the commits of "earlier".
func RecordedAll(file, key string) ([]string, error) {
	r := &reader{}
	var values []string
	for _, entry := range r.entriesOf(file) {
		if entry[0] == key {
			values = append(values, entry[1])
		}
	}
	return values, r.err
}
