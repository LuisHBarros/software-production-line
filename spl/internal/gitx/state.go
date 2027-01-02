package gitx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// revParse is the command of Git that finds commits and directories.
const revParse = "rev-parse"

// State is what Git, and the files of the loop in the Git directory, say about a worktree.
type State struct {
	Branch    string   // without refs/heads/, and empty if HEAD is detached
	Head      string   // the SHA
	Changed   []string // tracked files that are not as in the last commit. The loop refuses to start
	Untracked []string // new files that Git does not ignore
	MergeBase string   // of HEAD and the base branch, and empty if they have no history in common
	Commits   []Commit // those that are not in the base branch, the newest first
	Locked    bool     // a loop runs in this worktree, or a session that outlived its loop
	Session   string   // the file about a session that the loop has not accepted, or empty
}

// Commit is a commit and what its trailer Production-Line says.
type Commit struct {
	SHA     string
	Trailer string // as it is in the message, and empty without one

	// The parts of <feature>/<task> <step>. All are empty if the trailer has another form.
	Feature string // the last part of the directory of the feature
	Task    string // T01 or FIX-001
	Step    string // test, build or fix
}

// Read reads the state of the worktree with this root, and changes nothing there. The base is the
// setting Base branch, and the feature is its directory, relative to the root.
func Read(root, base, feature string) (*State, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	r := reader{root: root}
	state := &State{Branch: r.branch()}
	bases := r.bases(base)
	state.Head = r.head()
	state.Changed = r.changed()
	state.Untracked = r.untracked()
	state.MergeBase = r.answer(append([]string{"merge-base", state.Head}, bases...)...)
	state.Commits = r.commits(state.Head, bases)

	directory := r.line(revParse, "--absolute-git-dir")
	state.Locked = r.locked(filepath.Join(directory, "production-line.lock"))
	feature = strings.TrimPrefix(filepath.Clean(feature), root+"/")
	state.Session = r.session(directory, state.Branch, feature)
	if r.err != nil {
		return nil, r.err
	}
	return state, nil
}

// reader asks Git about a worktree, and keeps the first error. After one it asks nothing more.
type reader struct {
	root  string
	env   []string // more variables for Git
	apart bool     // Ctrl+C in the terminal does not end Git
	err   error
}

func (r *reader) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// everyCommand comes before each command. It has the settings that git diff has no option for, or that
// let a command change something in the repository.
var everyCommand = []string{
	// Otherwise git status locks the index to write to it, and a session could not commit.
	"--no-optional-locks",
	// A copy of the index would leave a part of it in the Git directory, and start a hook.
	"-c", "core.splitIndex=false", "-c", "core.hooksPath=" + os.DevNull,
	// Git would not look at the files on the disk that a copy of the index adds.
	"-c", "core.ignoreStat=false",
	// git diff has no lines for a file above this size.
	"-c", "core.bigFileThreshold=512m",
}

// run returns what Git prints. Some commands say with the exit code 1 that there is nothing. For
// the others it is an error.
func (r *reader) run(input string, canSayNo bool, args ...string) string {
	if r.err != nil {
		return ""
	}
	cmd, err := Command(r.root, append(slices.Clone(everyCommand), args...)...)
	if err != nil {
		r.fail(err)
		return ""
	}
	cmd.Env = append(cmd.Environ(), r.env...)
	cmd.Stdin = strings.NewReader(input)
	if r.apart {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	text, err := cmd.Output()
	if err == nil {
		return string(text)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		r.fail(err)
	} else if !canSayNo || exit.ExitCode() != 1 {
		r.fail(fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr))))
	}
	return ""
}

// line is the one line that Git prints.
func (r *reader) line(args ...string) string {
	return strings.TrimSuffix(r.run("", false, args...), "\n")
}

// answer is the same for a command that can say that there is nothing.
func (r *reader) answer(args ...string) string {
	return strings.TrimSuffix(r.run("", true, args...), "\n")
}

// paths are the ones that a command prints with -z.
func (r *reader) paths(args ...string) []string {
	var found []string
	for path := range strings.SplitSeq(r.run("", false, args...), "\x00") {
		if path != "" {
			found = append(found, path)
		}
	}
	return found
}

// branch is the one of HEAD, without refs/heads/, and empty if HEAD is on none.
func (r *reader) branch() string {
	return strings.TrimPrefix(r.answer("symbolic-ref", "-q", "HEAD"), "refs/heads/")
}

func (r *reader) head() string { return r.line(revParse, "--verify", "HEAD") }

// changed has the files that stop the loop: list_changes in scripts/loop/git.sh.
func (r *reader) changed() []string {
	files := r.paths("status", "--porcelain", "-z", noRenames, "--untracked-files=no")
	for i, file := range files {
		files[i] = file[len("XY "):]
	}
	return files
}

// untracked has the new files that Git does not ignore.
func (r *reader) untracked() []string {
	return r.paths("ls-files", "-z", "--others", "--exclude-standard")
}

// bases has the base branch here and in origin, as read_settings in scripts/loop/start.sh.
func (r *reader) bases(base string) []string {
	var found []string
	for _, ref := range []string{"refs/heads/" + base, "refs/remotes/origin/" + base} {
		if r.answer(revParse, "-q", "--verify", ref+"^{commit}") != "" {
			found = append(found, ref)
		}
	}
	if len(found) == 0 {
		r.fail(fmt.Errorf("there is no base branch %s, here or in origin", base))
	}
	return found
}

// commits has also those of merged branches, because each task can have a pull request.
func (r *reader) commits(head string, bases []string) []Commit {
	args := []string{"rev-list", "--topo-order",
		"--format=%x00%(trailers:key=Production-Line,valueonly)%x00", head, "--not"}
	out := r.run("", false, append(args, bases...)...)
	// "commit <SHA>", and then the values of the trailers, between two NUL.
	parts := strings.Split(out, "\x00")
	var found []Commit
	for i := 0; i+1 < len(parts); i += 2 {
		sha := strings.TrimPrefix(strings.TrimSpace(parts[i]), "commit ")
		found = append(found, newCommit(sha, parts[i+1]))
	}
	return found
}

var trailerParts = regexp.MustCompile(`^(.+)/((?:T|FIX-)[0-9]+) (test|build|fix)$`)

// newCommit reads the first line of the trailers, as trailer_of in scripts/loop/tasks.sh.
func newCommit(sha, trailers string) Commit {
	commit := Commit{SHA: sha}
	commit.Trailer, _, _ = strings.Cut(trailers, "\n")
	if parts := trailerParts.FindStringSubmatch(commit.Trailer); parts != nil {
		commit.Feature, commit.Task, commit.Step = parts[1], parts[2], parts[3]
	}
	return commit
}

// locked asks for a lock that others can share, so that two readers do not take each other for a
// loop. It is gone when the file is closed, and a loop that starts waits a second for its own.
func (r *reader) locked(path string) bool {
	if r.err != nil {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			r.fail(err)
		}
		return false
	}
	defer file.Close()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true
	}
	if err != nil {
		r.fail(fmt.Errorf("%s: %w", path, err))
	}
	return false
}

// session is the state file that the loop would go on from: find_session in
// scripts/loop/recovery.sh. It is the one of this branch and feature, or else one of the feature
// whose session left its branch for this one.
func (r *reader) session(directory, branch, feature string) string {
	own := r.sessionFile(directory, branch, feature)
	if r.err != nil {
		return ""
	}
	if len(r.recorded(own)) > 0 {
		return own
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		r.fail(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !isSessionFile(name) {
			continue
		}
		file := filepath.Join(directory, name)
		session := r.recorded(file)
		if session["feature"] == feature && session["ended_on"] == branch {
			return file
		}
	}
	return ""
}

// isSessionFile says if a file of the Git directory has this name because it is a state file.
func isSessionFile(name string) bool {
	return strings.HasPrefix(name, "production-line.") && !strings.HasSuffix(name, ".new")
}

// sessionFile is state_file in scripts/loop/session.sh.
func (r *reader) sessionFile(directory, branch, feature string) string {
	id := r.run(branch+" "+feature+"\n", false, "hash-object", "--stdin")
	return filepath.Join(directory, "production-line."+strings.TrimSpace(id))
}

// recorded has the last value of each key in a state file.
func (r *reader) recorded(path string) map[string]string {
	found := map[string]string{}
	for _, entry := range r.entriesOf(path) {
		found[entry[0]] = entry[1]
	}
	return found
}

// entriesOf has the keys and values in a state file, which ends each one with a NUL. It has none if
// there is no such file, also if the loop has just removed it.
func (r *reader) entriesOf(path string) [][2]string {
	text, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			r.fail(err)
		}
		return nil
	}
	var found [][2]string
	for entry := range strings.SplitSeq(string(text), "\x00") {
		if key, value, ok := strings.Cut(entry, "="); ok {
			found = append(found, [2]string{key, value})
		}
	}
	return found
}
