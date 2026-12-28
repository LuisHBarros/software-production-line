package gitx

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Past is a commit with what tells where it comes from.
type Past struct {
	Commit
	Parents   []string
	Author    string    // the address
	Authored  time.Time // it stays when the commit is written again, for example by a rebase
	Committed time.Time
	Subject   string
	Message   string // all of it
}

// Version is a file as a commit left it.
type Version struct {
	Path string
	Text string
	// Before has the file as it was in each parent, also if it had another name there. It is empty where
	// there was no such file.
	Before []string
}

const (
	diffTree  = "diff-tree"
	fromInput = "--stdin" // the commits
	catFile   = "cat-file"
	revList   = "rev-list"
)

// fullSHA is what Git calls an object. Anything else could be an option.
var fullSHA = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// Past has the commits that one of the tips has and the base branch has not, each one before its parents. A
// tip that is no commit any more is left out.
func (r Repository) Past(base string, tips []string) ([]Past, error) {
	git, err := r.background()
	if err != nil {
		return nil, err
	}
	var input strings.Builder
	for _, tip := range tips {
		if fullSHA.MatchString(tip) {
			input.WriteString(tip + "\n")
		}
	}
	for _, ref := range git.bases(base) {
		input.WriteString("^" + ref + "\n")
	}
	const fields = 9
	out := git.run(input.String(), false, "rev-list", "--topo-order", "--ignore-missing", fromInput,
		"--format=%x00%(trailers:key=Production-Line,valueonly)%x00%P%x00%ae%x00%at%x00%ct%x00%s%x00%B%x00")
	// "commit <SHA>", and the values of the format, with a NUL after each.
	parts := strings.Split(out, "\x00")
	var found []Past
	for ; len(parts) >= fields-1; parts = parts[fields-1:] {
		sha := strings.TrimPrefix(strings.TrimSpace(parts[0]), "commit ")
		found = append(found, Past{Commit: newCommit(sha, parts[1]), Parents: strings.Fields(parts[2]),
			Author: parts[3], Authored: seconds(parts[4]), Committed: seconds(parts[5]), Subject: parts[6], Message: parts[7]})
	}
	return found, git.err
}

// seconds is a time as Git prints it. A commit can have one that makes no sense.
func seconds(text string) time.Time {
	at, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(at, 0).UTC()
}

// Versions has the files that the commits changed, by the SHA of the commit: those at these paths, or below them,
// that also count. Of a merge it has only those that are as in none of its parents.
func (r Repository) Versions(commits, paths []string, counts func(path string) bool) (map[string][]Version, error) {
	git, err := r.background()
	if err != nil {
		return nil, err
	}
	git.env = append(git.env, literal)
	local := slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return !filepath.IsLocal(path) })
	if len(commits) == 0 || len(local) == 0 {
		return nil, nil
	}
	changes := git.changes(commits, local, counts)
	texts := git.texts(changes)
	found := map[string][]Version{}
	for _, one := range changes {
		version := Version{Path: one.path, Text: texts[one.object]}
		for _, before := range one.before {
			version.Before = append(version.Before, texts[before])
		}
		found[one.commit] = append(found[one.commit], version)
	}
	return found, git.err
}

// Texts has a file as each of these commits has it, by the SHA of the commit. Those without the file are left out.
func (r Repository) Texts(commits []string, path string) (map[string]string, error) {
	git, err := r.background()
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	var input strings.Builder
	for _, one := range commits {
		input.WriteString(one + ":" + path + "\n")
	}
	// A line for each commit: "<object> blob <size>", or what else is there.
	lines := strings.Split(git.run(input.String(), false, catFile, "--batch-check"), "\n")
	var files []change
	for i, one := range commits {
		if git.err == nil && i < len(lines) {
			if object, _, ok := strings.Cut(lines[i], " blob "); ok && fullSHA.MatchString(object) {
				files = append(files, change{commit: one, object: object})
			}
		}
	}
	texts := git.texts(files)
	found := map[string]string{}
	for _, one := range files {
		found[one.commit] = texts[one.object]
	}
	return found, git.err
}

// Missing has those of these commits that Git has removed, as it does after a while with what no branch has.
func (r Repository) Missing(commits []string) (map[string]bool, error) {
	git, err := r.background()
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	found := map[string]bool{}
	for line := range strings.Lines(git.run(strings.Join(commits, "\n")+"\n", false, catFile, "--batch-check")) {
		if commit, ok := strings.CutSuffix(strings.TrimSpace(line), " missing"); ok {
			found[commit] = true
		}
	}
	return found, git.err
}

// Patches has an ID for what each commit changes, by its SHA. It stays the same if only the message or the
// line numbers are not the same any more, as in rest_of_session in scripts/loop/recovery.sh. A
// merge and an empty commit have none.
func (r Repository) Patches(commits []string) (map[string]string, error) {
	git, err := r.background()
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	patches := git.run(strings.Join(commits, "\n")+"\n", false, diffTree, fromInput, "-r", "-p", "--root")
	found := map[string]string{}
	for line := range strings.Lines(git.run(patches, false, "patch-id", "--stable")) {
		if id, commit, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			found[commit] = id
		}
	}
	return found, git.err
}

// background asks Git while a loop runs. Ctrl+C is for the loop, and must not end these programs.
func (r Repository) background() (*reader, error) {
	git, err := r.reader()
	git.apart = true
	return git, err
}

// change is a file that a commit changed. The objects are empty where there is no such file.
type change struct {
	commit, path string
	object       string
	before       []string // in each parent
}

// changes has what diff-tree says about the files, without those that a commit deletes.
func (r *reader) changes(commits, paths []string, counts func(path string) bool) []change {
	// Of a merge -c has one line with every parent.
	args := append([]string{diffTree, fromInput, "--root", "-r", "-c", "--raw", "--no-abbrev", "-z", "--"}, paths...)
	parts := strings.Split(r.run(strings.Join(commits, "\n")+"\n", false, args...), "\x00")
	var found []change
	commit := ""
	for i := 0; i+1 < len(parts); i++ {
		if !strings.HasPrefix(parts[i], ":") {
			commit = parts[i]
			continue
		}
		i++
		if one := newChange(commit, parts[i-1], parts[i]); one.object != "" && counts(one.path) {
			found = append(found, one)
		}
	}
	for _, one := range found {
		for parent, object := range one.before {
			if object == "" {
				one.before[parent] = r.moved(one, parent)
			}
		}
	}
	return found
}

// newChange reads a line of diff-tree: a colon for each parent, the modes of the parents and of the commit,
// their objects, and a letter.
func newChange(commit, line, path string) change {
	about := strings.TrimLeft(line, ":")
	parents, fields := len(line)-len(about), strings.Fields(about)
	objects := make([]string, parents+1)
	for i, mode := range fields[:parents+1] {
		if strings.HasPrefix(mode, "100") { // no link and no submodule
			objects[i] = fields[parents+1+i]
		}
	}
	return change{commit: commit, path: path, object: objects[parents], before: objects[:parents]}
}

// moved is the object that a new file was in a parent under another name, or empty.
func (r *reader) moved(one change, parent int) string {
	from := one.commit + "^" + strconv.Itoa(parent+1)
	if r.sha(from) == "" {
		return "" // the first commit
	}
	parts := strings.Split(r.run("", false, diffTree, "-r", "-M", "--diff-filter=R", "--raw", "--no-abbrev", "-z",
		from, one.commit), "\x00")
	for i := 0; i+2 < len(parts); i += 3 { // ":<modes> <objects> R<percent>", the old path and the new one
		if parts[i+2] == one.path {
			return strings.Fields(parts[i])[2]
		}
	}
	return ""
}

// texts has the text of every object that the changes name.
func (r *reader) texts(changes []change) map[string]string {
	found := map[string]string{}
	var input strings.Builder
	for _, one := range changes {
		for _, object := range append([]string{one.object}, one.before...) {
			if _, there := found[object]; object != "" && !there {
				found[object] = ""
				input.WriteString(object + "\n")
			}
		}
	}
	if len(found) == 0 {
		return found
	}
	// "<object> blob <size>" and the text, each with a line break after it.
	out := r.run(input.String(), false, catFile, "--batch")
	for out != "" {
		var about string
		about, out, _ = strings.Cut(out, "\n")
		object, size, _ := strings.Cut(about, " blob ")
		length, err := strconv.Atoi(size)
		if err != nil || length >= len(out) {
			r.fail(errors.New("git cat-file: " + about)) // the object is missing
			break
		}
		found[object], out = out[:length], out[length+1:]
	}
	return found
}
