package gitx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Snapshot is what a session can change in a worktree, as it was at one moment.
type Snapshot struct {
	Branch string // as in State
	Head   string // the SHA

	names    []string        // the files that it has in any case
	files    map[string]file // each one that is not as in HEAD, by its path from the root
	settings string          // everything that changes how Git behaves here
	branches []string        // their last commits, also of those that Git knows from elsewhere
	moves    int             // how often HEAD moved, as far as Git remembers it
}

// file is what is known about a file. Two that are the same did not change.
type file struct {
	entry   string // what Git says about it in the index and in HEAD, and empty if it is as there, or ignored
	content string // see reader.content
}

const hidden = "hidden" // the entry of a file that Git does not look at

// Snapshot looks at the worktree, and changes nothing there. It also has the files with these names, from the root, if
// Git ignores them.
func (r Repository) Snapshot(names ...string) (*Snapshot, error) {
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	s := &Snapshot{Branch: git.branch(), Head: git.head(), names: names, files: map[string]file{}, settings: git.settings(),
		branches: strings.Fields(git.run("", false, "for-each-ref", "--format=%(objectname)", "refs/heads", "refs/remotes")),
		moves:    git.moves()}
	for _, name := range names {
		s.files[name] = file{content: git.content(name)}
	}
	for _, entry := range git.paths("status", "--porcelain=v2", "-z", noRenames, "--untracked-files=all") {
		fields := strings.SplitN(entry, " ", fieldsOf[entry[0]])
		name := fields[len(fields)-1]
		s.files[name] = file{strings.TrimSuffix(entry, name), git.content(name)}
	}
	// Git does not say if one of those changes: they are marked as unchanged, or not checked out.
	for _, entry := range git.paths("ls-files", "-v", "-z") {
		if mark, name := entry[0], entry[2:]; mark >= 'a' && mark <= 'z' || mark == 'S' {
			s.files[name] = file{hidden, git.content(name)}
		}
	}
	return s, git.err
}

// fieldsOf says how many fields an entry of git status has, by its first character. The last one is the path.
var fieldsOf = map[byte]int{'1': 9, 'u': 11, '?': 2}

// content is what a file has on the disk, or empty if there is none. Of a directory it is only that there is one: that is
// another repository.
func (r *reader) content(name string) string {
	path := filepath.Join(r.root, name)
	info, err := os.Lstat(path)
	switch {
	case r.err != nil || errors.Is(err, fs.ErrNotExist):
		return ""
	case err != nil:
		r.fail(err)
		return ""
	case info.Mode()&fs.ModeSymlink != 0:
		to, err := os.Readlink(path)
		if err != nil {
			r.fail(err)
		}
		return "link to " + to
	case !info.Mode().IsRegular():
		return info.Mode().Type().String()
	}
	text, err := os.Open(path)
	if errors.Is(err, fs.ErrPermission) {
		return info.Mode().Perm().String()
	}
	if err != nil {
		r.fail(err)
		return ""
	}
	defer text.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, text); err != nil {
		r.fail(err)
	}
	return info.Mode().Perm().String() + " " + hex.EncodeToString(hash.Sum(nil))
}

// settings is git_settings in scripts/loop/git.sh: a hash of the configuration, the excludes and the hooks. The hooks
// that Git tracks are files like any other.
func (r *reader) settings() string {
	hash := sha256.New()
	io.WriteString(hash, r.run("", false, "config", "--list", "-z"))
	excludes := r.placeOf("info/exclude")
	hooks := r.hooks()
	if r.err != nil {
		return ""
	}
	fmt.Fprintf(hash, "%q\n", r.inside(excludes))
	io.WriteString(hash, r.hooksIn(hooks))
	return hex.EncodeToString(hash.Sum(nil))
}

// hooksIn has the hooks in a directory that Git does not track.
func (r *reader) hooksIn(hooks string) string {
	tracked := map[string]bool{}
	if name, err := filepath.Rel(r.root, hooks); err == nil && filepath.IsLocal(name) {
		for _, file := range r.paths("ls-files", "-z", "--", ":(literal)"+name) {
			tracked[filepath.Join(r.root, file)] = true
		}
	}
	directory, err := filepath.EvalSymlinks(hooks)
	if err != nil {
		return "" // there is no such directory, or nobody can open it
	}
	var found strings.Builder
	err = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if path = filepath.Join(hooks, strings.TrimPrefix(path, directory)); !tracked[path] {
			fmt.Fprintf(&found, "%q %q\n", path, r.inside(path))
		}
		return nil
	})
	if err != nil {
		r.fail(err)
	}
	return found.String()
}

// inside is what a file has, with where a link leads to, because Git runs a hook behind one.
func (r *reader) inside(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	text, err := os.ReadFile(path)
	if err != nil {
		r.fail(err)
	}
	return info.Mode().Perm().String() + " " + string(text)
}

// hooks is their directory, with the settings of the person, because core.hooksPath can name another one.
func (r *reader) hooks() string {
	path, err := r.write(context.Background(), nil, "", revParse, gitPath, "hooks")
	if err != nil {
		r.fail(err)
	}
	return r.at(strings.TrimSuffix(path, "\n"))
}

// Changes are what is not as it was in a snapshot.
type Changes struct {
	Commits   []string // the SHA of those that are new, the oldest first
	Made      []string // the ones that no branch had before, also if HEAD has left them, the oldest first
	Committed []string // the files that differ between the last commit of then and the one of now
	Loose     []string // the files with another change that is not in a commit. Both lists are sorted
	Earlier   []string // the committed files with a change that was there before: it is not of the session
	Head      string   // the last commit now
	Branch    bool     // HEAD is on another one
	Rewritten bool     // a commit is gone, and then nobody can say which ones are new
	Settings  bool     // Git can behave in another way
}

// Files are all files that are not as they were.
func (c *Changes) Files() []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(c.Committed, c.Loose))))
}

// ChangesSince compares the worktree with a snapshot of it.
func (r Repository) ChangesSince(before *Snapshot) (*Changes, error) {
	now, err := r.Snapshot(before.names...)
	if err != nil {
		return nil, err
	}
	git, err := r.reader()
	if err != nil {
		return nil, err
	}
	found := &Changes{Head: now.Head, Made: git.made(before, now), Branch: now.Branch != before.Branch, Settings: now.settings != before.settings}
	if now.Head != before.Head {
		found.Committed = git.paths("diff", "--name-only", noRenames, "-z", before.Head, now.Head, "--")
		found.Rewritten = git.answer("merge-base", before.Head, now.Head) != before.Head
	}
	if now.Head != before.Head && !found.Rewritten {
		found.Commits = strings.Fields(git.run("", false, revList, "--reverse", "--topo-order", before.Head+".."+now.Head))
	}
	found.Earlier = slices.DeleteFunc(slices.Clone(found.Committed), func(name string) bool {
		entry := before.files[name].entry
		return entry == "" || entry == hidden
	})
	for name, file := range now.files {
		// A file that is as in the last commit changed only with the commits.
		if file != before.files[name] && (file.entry != "" || !slices.Contains(found.Committed, name)) {
			found.Loose = append(found.Loose, name)
		}
	}
	for name := range before.files {
		if _, known := now.files[name]; !known && !slices.Contains(found.Committed, name) {
			found.Loose = append(found.Loose, name) // it is as in the last commit again
		}
	}
	slices.Sort(found.Loose)
	return found, git.err
}

// moves says how often HEAD moved. It is 0 if Git does not write that down.
func (r *reader) moves() int {
	count, err := strconv.Atoi(r.line(revList, "--walk-reflogs", "--count", "HEAD"))
	if err != nil {
		r.fail(err)
	}
	return count
}

// made has the commits that are new since a snapshot, from every place where HEAD was since then.
func (r *reader) made(before, now *Snapshot) []string {
	places := []string{now.Head}
	if since := now.moves - before.moves; since > 0 {
		places = append(places, strings.Fields(r.run("", false, revList, "--walk-reflogs", "--max-count="+strconv.Itoa(since), "HEAD"))...)
	}
	var input strings.Builder
	for _, one := range places {
		input.WriteString(one + "\n")
	}
	for _, one := range append([]string{before.Head}, before.branches...) {
		input.WriteString("^" + one + "\n")
	}
	return strings.Fields(r.run(input.String(), false, revList, "--reverse", "--topo-order", "--stdin"))
}

// IsCopy says if the last commit is one of these that Git has put on another commit, as a rebase and a cherry-pick do. It
// has the same author, time and message then. With other files on the same commit as before it is a new version of a person.
func (r Repository) IsCopy(commits []string) (bool, error) {
	git, err := r.reader()
	if err != nil || len(commits) == 0 {
		return false, err
	}
	all := git.written(append([]string{"HEAD"}, commits...))
	if git.err != nil {
		return false, git.err
	}
	return slices.ContainsFunc(all[1:], func(one written) bool {
		return one.by == all[0].by && one.message == all[0].message && (one.parents != all[0].parents || one.tree == all[0].tree)
	}), nil
}

// written is what a commit has of its author, and where it stands.
type written struct{ tree, parents, by, message string }

// written has it of these commits, without those that Git has removed.
func (r *reader) written(commits []string) (found []written) {
	out := r.run(strings.Join(commits, "\n")+"\n", false, catFile, "--batch")
	for out != "" {
		var about string
		about, out, _ = strings.Cut(out, "\n")
		if strings.HasSuffix(about, " missing") {
			continue
		}
		// "<commit> commit <size>" and the text, each with a line break after it.
		length, err := strconv.Atoi(about[strings.LastIndex(about, " ")+1:])
		if err != nil || length >= len(out) {
			r.fail(errors.New("git cat-file: " + about))
			return nil
		}
		var one written
		var head string
		head, one.message, _ = strings.Cut(out[:length], "\n\n")
		for line := range strings.Lines(head) {
			switch name, value, _ := strings.Cut(line, " "); name {
			case "tree":
				one.tree = value
			case "parent":
				one.parents += value
			case "author":
				one.by = value
			}
		}
		found, out = append(found, one), out[length+1:]
	}
	return found
}
