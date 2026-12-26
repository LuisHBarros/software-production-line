package gitx_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func TestPastHasTheCommitsOfEveryTipThatAreNotInTheBase(t *testing.T) {
	root := testrepo.New(t, "go")
	base := git(t, root, "rev-parse", "main")
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-01T10:00:00+0200")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-02T10:00:00Z")
	first := commit(t, root, "first\nline\n\nProduction-Line: tips/T01 test")
	git(t, root, "switch", "-qc", "side")
	side := commit(t, root, "side")
	git(t, root, "switch", "-q", branch)
	second := commit(t, root, "second")
	git(t, root, "merge", "-qm", "merge", "side")
	merge := git(t, root, "rev-parse", "HEAD")
	git(t, root, "reset", "-q", "--hard", first)

	found, err := gitx.Repository{Root: root}.Past("main", []string{first, noCommit, "", "--all", base, merge})
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]int{}
	for i, one := range found {
		places[one.SHA] = i
	}
	if len(found) != 4 || len(places) != 4 || places[merge] != 0 || places[first] != 3 {
		t.Fatalf("it has %+v", found)
	}
	expect(t, "the parents of the merge", strings.Join(found[0].Parents, " "), second+" "+side)
	last := found[3]
	expect(t, "the first commit", strings.Join([]string{last.Task, last.Step, last.Subject, last.Author, strings.Join(last.Parents, " "),
		last.Authored.String(), last.Committed.String(), last.Message}, "\n"),
		"T01\ntest\nfirst line\ntest@example.com\n"+base+"\n2026-12-01 08:00:00 +0000 UTC\n2026-12-02 10:00:00 +0000 UTC\nfirst\nline\n\nProduction-Line: tips/T01 test\n")
}

func TestVersionsHasTheFilesThatACommitChanged(t *testing.T) {
	root := testrepo.New(t, "go")
	start := git(t, root, "rev-parse", "HEAD")
	const old, now, odd = "docs/old.md", "docs/new.md", "docs/*.md"
	paths := []string{old, now, odd, "/etc/passwd", "../x"}
	text := func(last string) string { return strings.Repeat("a line\n", 20) + last + "\n\n" }
	commits := map[string]string{}
	made := func(name, path, last string) {
		if path != "" {
			write(t, root, path, text(last))
			git(t, root, "add", "--", ":(literal)"+path)
		}
		commits[commit(t, root, name)] = name
	}
	made("add", old, "1")
	made("nothing", "", "")
	made("below", "below/one.md", "7")
	made("does not count", "below/other.md", "8")
	made("change", old, "2")
	git(t, root, "mv", old, now)
	made("move", now, "3")
	made("odd", odd, "4")
	git(t, root, "switch", "-qc", "side", start)
	made("side", now, "5")
	git(t, root, "switch", "-q", branch)
	git(t, root, "merge", "-q", "-s", "ours", "-m", "ours", "side") // as in one parent
	commits[git(t, root, "rev-parse", "HEAD")] = "ours"
	git(t, root, "switch", "-qc", "both", "HEAD^")
	git(t, root, "merge", "-q", "--no-commit", "-s", "ours", "side")
	made("both", now, "6")
	git(t, root, "rm", "-q", now)
	made("delete", "", "")

	var names []string
	for sha := range commits {
		names = append(names, sha)
	}
	found, err := gitx.Repository{Root: root}.Versions(names, append(paths, "below"), func(path string) bool { return path != "below/other.md" })
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]gitx.Version{}
	for sha, versions := range found {
		got[commits[sha]] = versions
	}
	version := func(path, last string, before ...string) []gitx.Version {
		return []gitx.Version{{Path: path, Text: text(last), Before: before}}
	}
	if want := map[string][]gitx.Version{
		"add": version(old, "1", ""), "below": version("below/one.md", "7", ""), "change": version(old, "2", text("1")), "move": version(now, "3", text("2")),
		"odd": version(odd, "4", ""), "side": version(now, "5", ""), "both": version(now, "6", text("3"), text("5")),
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("it has\n%+v\nwant\n%+v", got, want)
	}
}

// A partial clone, or damage: nobody can say what the file was.
func TestVersionsWithoutTheObjectIsAnError(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "a.md", "a\n")
	git(t, root, "add", "a.md")
	sha := commit(t, root, "a")
	object := git(t, root, "rev-parse", "HEAD:a.md")
	if err := os.Remove(filepath.Join(root, ".git", "objects", object[:2], object[2:])); err != nil {
		t.Fatal(err)
	}
	if found, err := (gitx.Repository{Root: root}).Versions([]string{sha}, []string{"a.md"}, func(string) bool { return true }); err == nil || !strings.Contains(err.Error(), object) {
		t.Errorf("it has %+v and the error %v, want one with the object", found, err)
	}
}

func TestTextsHasAFileAsEachCommitHasIt(t *testing.T) {
	root := testrepo.New(t, "go")
	start := git(t, root, "rev-parse", "HEAD")
	const odd = "docs/a *.md"
	write(t, root, odd, "one\n\n")
	git(t, root, "add", "-A")
	first := commit(t, root, "first")
	same := commit(t, root, "same")
	write(t, root, odd, "")
	git(t, root, "add", "-A")
	empty := commit(t, root, "empty")

	found, err := gitx.Repository{Root: root}.Texts([]string{first, start, same, noCommit, empty, first}, odd)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{first: "one\n\n", same: "one\n\n", empty: ""}; !reflect.DeepEqual(found, want) {
		t.Errorf("it has %q, want %q", found, want)
	}
	for name, test := range map[string]struct {
		commits []string
		path    string
	}{"no commit": {path: odd}, "a directory": {commits: []string{first}, path: "docs"}} {
		if found, err := (gitx.Repository{Root: root}).Texts(test.commits, test.path); err != nil || len(found) != 0 {
			t.Errorf("%s: it has %q, %v", name, found, err)
		}
	}
}
