package gitx_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// noCommit has the form of a SHA.
const noCommit = "0123456789abcdef0123456789abcdef01234567"

func TestExistsAndContains(t *testing.T) {
	root := testrepo.New(t, "go")
	first := git(t, root, "rev-parse", "main~1")
	git(t, root, "switch", "-qc", "other")
	other := commit(t, root, "other")
	git(t, root, "switch", "-q", branch)
	head := commit(t, root, "own")
	git(t, root, "switch", "-q", "--orphan", "alone")
	alone := commit(t, root, "alone")
	git(t, root, "switch", "-q", branch)
	blob := git(t, root, "rev-parse", "HEAD:bill.go")

	repository := gitx.Repository{Root: root}
	for name, test := range map[string]struct {
		commit           string
		exists, contains bool
	}{
		"HEAD":                   {head, true, true},
		"an older commit":        {first, true, true},
		"a short name":           {first[:8], true, true},
		"another branch":         {other, true, false},
		"no history in common":   {alone, true, false},
		"a file":                 {blob, false, false},
		"no commit":              {noCommit, false, false},
		"no name":                {"", false, false},
		"what is not a name":     {"<full SHA>", false, false},
		"what looks like a flag": {"--all", false, false},
	} {
		exists, err := repository.Exists(test.commit)
		if err != nil || exists != test.exists {
			t.Errorf("%s: exists is %t and %v, want %t", name, exists, err, test.exists)
		}
		contains, err := repository.Contains(test.commit)
		if err != nil || contains != test.contains {
			t.Errorf("%s: contains is %t and %v, want %t", name, contains, err, test.contains)
		}
	}
}

func TestFileOfACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	const odd = "ünusual (1)*.txt"
	write(t, root, odd, "one\n\n")
	git(t, root, "add", "-A")
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+noCommit+",sub")
	first := commit(t, root, "one")
	write(t, root, odd, "two")
	git(t, root, "commit", "-qam", "two") // and without the submodule
	write(t, root, odd, "three")

	for name, test := range map[string]struct {
		commit, path, text string
		found              bool
	}{
		"an older commit": {first, odd, "one\n\n", true},
		"HEAD":            {"HEAD", odd, "two", true},
		"before the file": {"main", odd, "", false},
		"another file":    {"HEAD", "none.txt", "", false},
		"a directory":     {"HEAD", ".production-line", "", false},
		// Git, and so the loop, takes a path with dots only if it starts with one.
		"from the root":       {"HEAD", "./.production-line/..//" + odd, "two", true},
		"dots inside":         {"HEAD", ".production-line/../" + odd, "", false},
		"two slashes":         {"HEAD", ".production-line//PROJECT.md", "", false},
		"a submodule":         {first, "sub", "", false},
		"in a submodule":      {first, "sub/x", "", false},
		"a pattern":           {"HEAD", "ünusual*", "", false},
		"no commit":           {noCommit, odd, "", false},
		"outside the project": {"HEAD", filepath.Join(t.TempDir(), "x"), "", false},
	} {
		text, found, err := gitx.Repository{Root: root}.File(test.commit, test.path)
		if err != nil || text != test.text || found != test.found {
			t.Errorf("%s: %q, %t and %v, want %q and %t", name, text, found, err, test.text, test.found)
		}
	}
}

func TestTheLastCommitOfAFile(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a*.txt", "")
	git(t, root, "add", "-A")
	commit(t, root, "one")
	write(t, root, "ab.txt", "")
	git(t, root, "add", "-A")
	second := commit(t, root, "two\n\nWhy: so")
	git(t, root, "rm", "-q", ":(literal)a*.txt") // or it is a pattern for the other one too
	third := commit(t, root, "three")
	write(t, root, "ac.txt", "")
	git(t, root, "add", "ac.txt")
	commit(t, root, "four") // fits the pattern a*.txt, and is not that file
	write(t, root, "new.txt", "")
	for name, test := range map[string]struct {
		files []string
		want  string
	}{
		"one file":            {[]string{"ab.txt"}, second},
		"a file that is gone": {[]string{"a*.txt"}, third},
		"the last one of two": {[]string{"ab.txt", "a*.txt"}, third},
		"a new file":          {[]string{"new.txt"}, ""},
	} {
		last, there, err := gitx.Repository{Root: root}.Last(test.files...)
		if err != nil || last.SHA != test.want || there != (test.want != "") {
			t.Errorf("%s: %+v, %t and %v, want %q", name, last, there, err, test.want)
		}
	}
	if last, _, _ := (gitx.Repository{Root: root}).Last("ab.txt"); strings.TrimSpace(last.Message) != "two\n\nWhy: so" {
		t.Errorf("the message is %q", last.Message)
	}
	if _, _, err := (gitx.Repository{Root: t.TempDir()}).Last("ab.txt"); err == nil {
		t.Error("a directory without Git has a last commit")
	}
}

func TestFilesOfACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	before, err := gitx.Repository{Root: root}.Files("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "a dir/ünusual.txt", "")
	write(t, root, "new.txt", "")
	git(t, root, "add", "a dir")
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+noCommit+",sub")
	commit(t, root, "files")
	for commit, want := range map[string][]string{
		"HEAD~1": before, "HEAD": append([]string{"a dir/ünusual.txt", "sub"}, before...), noCommit: nil,
	} {
		files, err := gitx.Repository{Root: root}.Files(commit)
		slices.Sort(files)
		slices.Sort(want)
		if err != nil || !slices.Equal(files, want) {
			t.Errorf("%s has the files %q (%v), want %q", commit, files, err, want)
		}
	}
	if !slices.Contains(before, ".production-line/PROJECT.md") || len(before) < 5 {
		t.Errorf("the project has only the files %q", before)
	}
}

func TestChangedSinceACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	start := git(t, root, "rev-parse", "HEAD")
	git(t, root, "mv", "README.md", "ünusual.md")
	write(t, root, "tools/a.sh", "")
	write(t, root, "other.txt", "")
	git(t, root, "add", "-A")
	commit(t, root, "changes")
	write(t, root, "bill.go", "package bill\n") // not committed

	for name, test := range map[string]struct {
		since          string
		places, wanted []string
	}{
		"some places": {start, []string{"tools/", "*.md", "bill.go"}, []string{"README.md", "ünusual.md", "tools/a.sh"}},
		"no change":   {start, []string{"go.mod"}, nil},
		"HEAD":        {"HEAD", []string{"*"}, nil},
	} {
		files, err := gitx.Repository{Root: root}.Changed(test.since, test.places)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		expectFiles(t, name, files, test.wanted)
	}
	if _, err := (gitx.Repository{Root: root}).Changed(noCommit, []string{"*"}); err == nil || !strings.Contains(err.Error(), "git diff") {
		t.Errorf("the error for an unknown commit is %v, want the one of git diff", err)
	}
}

func shas(entries []gitx.Entry) []string {
	var found []string
	for _, entry := range entries {
		found = append(found, entry.SHA)
	}
	return found
}

func TestTheCommitsOfTheBranchAndThoseSinceACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	repository := gitx.Repository{Root: root}
	const message = "test: T01\n\nTwo lines\nof text.\n\n" + trailer + "tips/T01 test"
	first := commit(t, root, message)
	git(t, root, "switch", "-qc", "task")
	merged := commit(t, root, "merged")
	git(t, root, "switch", "-q", branch)
	git(t, root, "merge", "-q", "--no-ff", "-m", "merge", "task")
	head := git(t, root, "rev-parse", "HEAD")

	line, err := repository.Line(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{head, first}; !slices.Equal(shas(line), want) {
		t.Fatalf("the branch has %q, want %q", shas(line), want)
	}
	want := gitx.Entry{Message: message + "\n",
		Commit: gitx.Commit{SHA: first, Trailer: "tips/T01 test", Feature: "tips", Task: "T01", Step: "test"}}
	if line[1] != want {
		t.Errorf("the first commit is %+v, want %+v", line[1], want)
	}

	since, err := repository.Since(first)
	if want := []string{head, merged}; err != nil || !slices.Equal(shas(since), want) {
		t.Errorf("since the first commit: %q and %v, want %q", shas(since), err, want)
	}
	since, err = repository.Since("HEAD")
	if err != nil || len(since) != 0 {
		t.Errorf("since HEAD: %q and %v, want nothing", shas(since), err)
	}

	git(t, root, "branch", "-qD", base)
	if _, err := repository.Line(base); err == nil || !strings.Contains(err.Error(), "there is no base branch") {
		t.Errorf("the error without a base branch is %v", err)
	}
}

func TestDirectoryIsTheOneOfTheWorktree(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)
	for _, worktree := range []string{root, other} {
		directory, err := gitx.Repository{Root: worktree}.Directory()
		if err != nil {
			t.Error(err)
		}
		expect(t, "the Git directory", directory, git(t, worktree, "rev-parse", "--absolute-git-dir"))
	}
}

func TestCommonDirectoryIsTheSameInEveryWorktree(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)
	below := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(below, link); err != nil {
		t.Fatal(err)
	}
	want := git(t, root, "rev-parse", "--absolute-git-dir")
	for name, directory := range map[string]string{
		"the first worktree": root, "another one": other, "a directory below": below, "a link to it": link,
	} {
		common, err := gitx.Repository{Root: directory}.CommonDirectory()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		expect(t, name, common, want)
	}

	if _, err := (gitx.Repository{Root: t.TempDir()}).CommonDirectory(); err == nil || !strings.Contains(err.Error(), "git rev-parse") {
		t.Errorf("the error outside a repository is %v, want the one of git rev-parse", err)
	}
}

func TestRecordedReadsTheStateFile(t *testing.T) {
	root := testrepo.New(t, "go")
	file := saved(t, root, branch, feature, "untracked=a", "untracked=b=c\nd", "ended=")
	recorded, err := gitx.Recorded(file)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"feature": feature, "branch": branch, "task": "T01", "stage": "2-test", "untracked": "b=c\nd",
	} {
		expect(t, key, recorded[key], want)
	}
	if _, ok := recorded["ended"]; !ok {
		t.Error("an empty value is lost")
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if recorded, err := gitx.Recorded(file); err != nil || len(recorded) != 0 {
		t.Errorf("without a file: %v and %v, want nothing", recorded, err)
	}
}

func TestRecordedAllHasEveryValueOfAKey(t *testing.T) {
	root := testrepo.New(t, "go")
	file := saved(t, root, branch, feature, "earlier=a", "untracked=earlier=x", "earlier=b=c\nd", "earlier=")
	for key, want := range map[string][]string{
		"earlier": {"a", "b=c\nd", ""}, "task": {"T01"}, "early": nil,
	} {
		if values, err := gitx.RecordedAll(file, key); err != nil || !slices.Equal(values, want) {
			t.Errorf("%s: %q and %v, want %q", key, values, err, want)
		}
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if values, err := gitx.RecordedAll(file, "task"); err != nil || len(values) != 0 {
		t.Errorf("without a file: %q and %v, want nothing", values, err)
	}
}

func TestHeadIsTheBranchAndItsCommit(t *testing.T) {
	root := testrepo.New(t, "go")
	sha := git(t, root, "rev-parse", "HEAD")
	// With a tag of the same name Git shows a longer name of the branch.
	git(t, root, "tag", "feature/x", "main^")
	for _, want := range []string{"feature/x", ""} {
		branch, head, err := gitx.Repository{Root: root}.Head()
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "the branch", branch, want)
		expect(t, "the commit", head, sha)
		git(t, root, "switch", "-q", "--detach")
	}

	empty := t.TempDir()
	git(t, empty, "init", "-q")
	if _, _, err := (gitx.Repository{Root: empty}).Head(); err == nil {
		t.Error("a repository without a commit is no error")
	}
}

func TestSessionFileIsTheOneOfTheLoop(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)
	for _, test := range []struct{ root, branch string }{{root, "feature/x"}, {other, "other"}} {
		file, err := gitx.Repository{Root: test.root}.SessionFile(test.branch, feature)
		if err != nil {
			t.Fatal(err)
		}
		found := loop(t, test.root, `branch=$1 feature=$2; state_file`, test.branch, feature)
		expect(t, "the file", file, strings.TrimSpace(found))
	}
}

// The loop leaves a file for each feature whose session it did not accept. The one of the session that runs fits the
// branch and HEAD, whatever the clock said.
func TestTheRunningSessionIsTheOneThatFitsHead(t *testing.T) {
	root := testrepo.New(t, "go")
	repository := gitx.Repository{Root: root}
	head, before := git(t, root, "rev-parse", "HEAD"), git(t, root, "rev-parse", "HEAD^")
	state := func(name, text string, age time.Duration) {
		write(t, root, ".git/"+name, strings.ReplaceAll(text, " ", "\x00")+"\x00")
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(root, ".git", name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	running := func(want string) {
		t.Helper()
		found, err := repository.RunningSession()
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "the session", found["feature"]+" "+found["task"], want)
	}
	running(" ")
	fits := " branch=feature/x before=" + head
	state("production-line.lock", "", 0)
	state("production-line.1.new", "feature=docs/new task=T09"+fits, 0)
	state("other", "feature=docs/none task=T09"+fits, 0)
	state("production-line.2", "feature=docs/branch task=T09 branch=feature/y before="+head, -time.Hour)
	state("production-line.3", "feature=docs/before task=T09 branch=feature/x before="+before, -time.Hour)
	state("production-line.4", "feature=docs/ended task=T09"+fits+" ended="+head, -time.Hour)
	if err := os.Mkdir(filepath.Join(root, ".git", "production-line.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	running(" ")
	state("production-line.a", "feature=docs/one task=T01"+fits, time.Hour)
	running("docs/one T01")
	state("production-line.b", "feature=docs/two task=T02"+fits, time.Minute)
	running("docs/two T02")
	state("production-line.0", "feature=docs/three task=T03"+fits, 2*time.Hour)
	running("docs/two T02")

	if _, err := (gitx.Repository{Root: t.TempDir()}).RunningSession(); err == nil {
		t.Error("a directory without a repository is no error")
	}
}
