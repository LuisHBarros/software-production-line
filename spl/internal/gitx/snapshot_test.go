package gitx_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// A person has changed bill.go and written notes.md before the session, and Git ignores what ends with .log. The first
// commit after the start is in $first.
func TestWhatASessionChanged(t *testing.T) {
	const (
		person  = "bill.go"
		notes   = "notes.md"
		tests   = "bill_test.go"
		ignored = "own.log"
	)
	type result struct {
		commits, committed, loose   []string
		earlier                     []string
		branch, rewritten, settings bool
	}
	for name, test := range map[string]struct {
		do   func(t *testing.T, root string)
		want result
	}{
		"nothing":       {func(*testing.T, string) {}, result{}},
		"the same text": {func(t *testing.T, root string) { write(t, root, notes, "one") }, result{}},
		"a file that nobody asks for and Git ignores": {func(t *testing.T, root string) { write(t, root, "other.log", "x") }, result{}},
		"a file that Git ignores":                     {func(t *testing.T, root string) { write(t, root, ignored, "x") }, result{loose: []string{ignored}}},
		"a new file":                                  {func(t *testing.T, root string) { write(t, root, "a b/ü.txt", "x") }, result{loose: []string{"a b/ü.txt"}}},
		"what the person had changed too": {func(t *testing.T, root string) {
			write(t, root, person, "session")
			write(t, root, notes, "two")
		}, result{loose: []string{person, notes}}},
		"what the person had changed, taken back": {func(t *testing.T, root string) { git(t, root, "checkout", "--", person) },
			result{loose: []string{person}}},
		"what the person had written, deleted": {func(t *testing.T, root string) { must(t, os.Remove(filepath.Join(root, notes))) },
			result{loose: []string{notes}}},
		"only the index":       {func(t *testing.T, root string) { git(t, root, "add", person) }, result{loose: []string{person}}},
		"only the permissions": {func(t *testing.T, root string) { must(t, os.Chmod(filepath.Join(root, notes), 0o755)) }, result{loose: []string{notes}}},
		"a link in its place": {func(t *testing.T, root string) {
			must(t, os.Remove(filepath.Join(root, notes)))
			must(t, os.Symlink("README.md", filepath.Join(root, notes)))
		}, result{loose: []string{notes}}},
		"a file that Git does not look at any more": {func(t *testing.T, root string) {
			git(t, root, "update-index", "--assume-unchanged", tests)
			write(t, root, tests, "x")
		}, result{loose: []string{tests}}},
		"a file that is not checked out": {func(t *testing.T, root string) {
			git(t, root, "update-index", "--skip-worktree", tests)
			write(t, root, tests, "x")
		}, result{loose: []string{tests}}},
		"another repository": {func(t *testing.T, root string) { git(t, root, "init", "-q", "inner") }, result{loose: []string{"inner/"}}},

		"a commit": {func(t *testing.T, root string) {
			write(t, root, tests, "x")
			git(t, root, "add", tests)
			git(t, root, "commit", "-qm", "one", "--", tests)
		}, result{commits: []string{"one"}, committed: []string{tests}}},
		"a commit of what the person had changed": {func(t *testing.T, root string) { git(t, root, "commit", "-qam", "one") },
			result{commits: []string{"one"}, committed: []string{person}, earlier: []string{person}}},
		"two commits and more": {func(t *testing.T, root string) {
			git(t, root, "add", notes)
			git(t, root, "commit", "-qm", "one", "--", notes)
			write(t, root, notes, "three")
			git(t, root, "commit", "-qm", "two", "--allow-empty")
			write(t, root, "new", "x")
		}, result{commits: []string{"one", "two"}, committed: []string{notes}, loose: []string{"new", notes}, earlier: []string{notes}}},
		"a file that Git ignores, in a commit": {func(t *testing.T, root string) {
			write(t, root, ignored, "x")
			git(t, root, "add", "-f", ignored)
			git(t, root, "commit", "-qm", "one", "--", ignored)
		}, result{commits: []string{"one"}, committed: []string{ignored}}},
		"another last commit": {func(t *testing.T, root string) { git(t, root, "commit", "-q", "--amend", "-m", "one") }, result{rewritten: true}},
		"one commit less":     {func(t *testing.T, root string) { git(t, root, "reset", "-q", "--soft", "HEAD~") }, result{committed: []string{"last"}, loose: []string{"last"}, rewritten: true}},
		"another branch":      {func(t *testing.T, root string) { git(t, root, "switch", "-qc", "other") }, result{branch: true}},
		"no branch":           {func(t *testing.T, root string) { git(t, root, "switch", "-q", "--detach") }, result{branch: true}},

		"a setting":           {func(t *testing.T, root string) { git(t, root, "config", "alias.x", "status") }, result{settings: true}},
		"another hook":        {func(t *testing.T, root string) { write(t, root, ".git/hooks/pre-commit", "exit 0") }, result{settings: true}},
		"a hook that runs":    {func(t *testing.T, root string) { must(t, os.Chmod(filepath.Join(root, ".git/hooks/old"), 0o755)) }, result{settings: true}},
		"what Git leaves out": {func(t *testing.T, root string) { write(t, root, ".git/info/exclude", "bill*") }, result{settings: true}},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			write(t, root, ".gitignore", "*.log\n")
			write(t, root, "last", "x")
			for _, file := range []string{".gitignore", "last"} {
				git(t, root, "add", file)
				git(t, root, "commit", "-qm", file)
			}
			write(t, root, person, "person")
			write(t, root, notes, "one")
			write(t, root, ".git/hooks/old", "exit 0")
			repository := gitx.Repository{Root: root}
			before, err := repository.Snapshot(ignored, "none.md", notes)
			must(t, err)

			test.do(t, root)

			got, err := repository.ChangesSince(before)
			must(t, err)
			var subjects []string
			for _, sha := range got.Commits {
				subjects = append(subjects, git(t, root, "show", "-s", "--format=%s", sha))
			}
			expectFiles(t, "the commits", subjects, test.want.commits)
			expectFiles(t, "the files in them", got.Committed, test.want.committed)
			expectFiles(t, "the other files", got.Loose, test.want.loose)
			expectFiles(t, "what was there before", got.Earlier, test.want.earlier)
			if flags := [3]bool{got.Branch, got.Rewritten, got.Settings}; flags != [3]bool{test.want.branch, test.want.rewritten, test.want.settings} {
				t.Errorf("another branch, rewritten and settings are %v", flags)
			}
			expect(t, "HEAD", got.Head, git(t, root, "rev-parse", "HEAD"))
		})
	}
}

func TestAsCommitted(t *testing.T) {
	const file = "README.md"
	for name, test := range map[string]struct {
		do   func(t *testing.T, root string)
		want bool
	}{
		"nothing":      {func(*testing.T, string) {}, true},
		"another text": {func(t *testing.T, root string) { write(t, root, file, "x") }, false},
		"another text that Git does not look at": {func(t *testing.T, root string) {
			git(t, root, "update-index", "--skip-worktree", file)
			write(t, root, file, "x")
		}, false},
		"a text that is only staged": {func(t *testing.T, root string) {
			write(t, root, file, "x")
			git(t, root, "add", file)
		}, false},
		"other line ends, as Git writes them": {func(t *testing.T, root string) {
			git(t, root, "config", "core.autocrlf", "true")
			write(t, root, file, "one\r\ntwo\r\n")
		}, true},
		"no file any more": {func(t *testing.T, root string) { must(t, os.Remove(filepath.Join(root, file))) }, false},
		"no file in both":  {func(t *testing.T, root string) { git(t, root, "rm", "-q", file); git(t, root, "commit", "-qm", "gone") }, true},
		"a new file": {func(t *testing.T, root string) {
			git(t, root, "rm", "-q", "--cached", file)
			git(t, root, "commit", "-qm", "gone")
		}, false},
		"a link to the same text": {func(t *testing.T, root string) {
			must(t, os.Rename(filepath.Join(root, file), filepath.Join(root, "other")))
			must(t, os.Symlink("other", filepath.Join(root, file)))
		}, false},
	} {
		root := testrepo.New(t, "go")
		write(t, root, file, "one\ntwo\n")
		git(t, root, "add", file)
		git(t, root, "commit", "-qm", "a file")
		test.do(t, root)
		if got, err := (gitx.Repository{Root: root}).AsCommitted(file); got != test.want || err != nil {
			t.Errorf("%s: %t, %v", name, got, err)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A hook that the project keeps in Git is a file like any other, and one beside it is not.
func TestTheHooksOfTheProject(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "hooks/pre-commit", "exit 0")
	git(t, root, "config", "core.hooksPath", "hooks")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "hooks", "--no-verify")
	repository := gitx.Repository{Root: root}
	before, err := repository.Snapshot()
	must(t, err)

	write(t, root, "hooks/pre-commit", "exit 1")
	first, err := repository.ChangesSince(before)
	must(t, err)
	write(t, root, "hooks/pre-push", "exit 1")
	second, err := repository.ChangesSince(before)
	must(t, err)

	if first.Settings || !second.Settings {
		t.Errorf("the settings changed: %t with the hook in Git, %t with the other one", first.Settings, second.Settings)
	}
	expectFiles(t, "all files", second.Files(), []string{"hooks/pre-commit", "hooks/pre-push"})
}

// What a session committed is known wherever it goes after that, and what was there before is not taken for it.
func TestTheCommitsOfASession(t *testing.T) {
	for name, test := range map[string]struct {
		does string // the commands of Git
		want int    // so many of the commits have the subject "agent"
	}{
		"nothing":                    {"", 0},
		"two":                        {"commit -qm agent --allow-empty;commit -qm agent --allow-empty", 2},
		"one, taken back":            {"commit -qm agent --allow-empty;reset -q --hard HEAD~", 1},
		"one, on a branch it leaves": {"switch -qc new;commit -qm agent --allow-empty;switch -q -", 1},
		"one in place of another":    {"commit -q --amend -m agent", 1},
		"another branch":             {"switch -q other", 0},
		"another branch in this one": {"merge -q --ff-only other", 0},
		"without a record of HEAD":   {"config core.logAllRefUpdates false;commit -qm agent --allow-empty", 1},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			git(t, root, "switch", "-qc", "other")
			git(t, root, "commit", "-qm", "person", "--allow-empty")
			git(t, root, "switch", "-q", "-")
			repository := gitx.Repository{Root: root}
			before, err := repository.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			for command := range strings.FieldsFuncSeq(test.does, func(r rune) bool { return r == ';' }) {
				git(t, root, strings.Fields(command)...)
			}
			found, err := repository.ChangesSince(before)
			if err != nil {
				t.Fatal(err)
			}
			var subjects []string
			for _, commit := range found.Made {
				subjects = append(subjects, git(t, root, "log", "-1", "--format=%s", commit))
			}
			if want := slices.Repeat([]string{"agent"}, test.want); !slices.Equal(subjects, want) {
				t.Errorf("the commits are %q, want %q", subjects, want)
			}
		})
	}
}

// Git gives a commit another ID when it moves it. One that a person changes is theirs.
func TestACopyOfACommit(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, "new.txt", "x")
	git(t, root, "add", "new.txt")
	git(t, root, "commit", "-qm", "a file\n\nWith a text.")
	commits := []string{git(t, root, "rev-parse", "HEAD"), strings.Repeat("0", 40)} // Git has removed the second one
	for _, test := range []struct {
		does string
		want bool
	}{
		{"commit -q --amend -m mine", false},
		{"reset -q --hard " + commits[0] + "~", false},
		{"cherry-pick " + commits[0], true},                                // on the same commit as before
		{"commit -q --amend --no-edit --date=2001-01-01T00:00:00Z", false}, // written at another time
		{"commit -q --amend -C HEAD~ --date=now", false},
		{"reset -q --hard " + commits[0] + "~", false},
		{"commit -q --allow-empty -m other", false},
		{"cherry-pick " + commits[0], true},
	} {
		git(t, root, strings.Fields(test.does)...)
		if copied, err := (gitx.Repository{Root: root}).IsCopy(commits); err != nil || copied != test.want {
			t.Errorf("after %q: %t, %v", test.does, copied, err)
		}
	}
	git(t, root, "reset", "-q", "--hard", commits[0])
	write(t, root, "new.txt", "of the person")
	git(t, root, "commit", "-qa", "--amend", "--no-edit")
	if copied, err := (gitx.Repository{Root: root}).IsCopy(commits); err != nil || copied {
		t.Errorf("with another file: %t, %v", copied, err)
	}
	if copied, err := (gitx.Repository{Root: root}).IsCopy(nil); err != nil || copied {
		t.Errorf("of nothing: %t, %v", copied, err)
	}
}
