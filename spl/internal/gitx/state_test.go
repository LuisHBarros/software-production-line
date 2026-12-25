package gitx_test

import (
	"bufio"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	base    = "main"
	branch  = "feature/x" // the one of testrepo.New
	feature = ".production-line/features/tips"
	trailer = "Production-Line: "
)

// git runs Git in a directory and returns what it prints.
func git(t *testing.T, directory string, args ...string) string {
	t.Helper()
	cmd, err := gitx.Command(directory, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// read is Read for a worktree that can be read.
func read(t *testing.T, root string) *gitx.State {
	t.Helper()
	state, err := gitx.Read(root, base, feature)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// commit makes a commit without changes and returns its SHA.
func commit(t *testing.T, root, message string) string {
	t.Helper()
	git(t, root, "commit", "-q", "--allow-empty", "-m", message)
	return git(t, root, "rev-parse", "HEAD")
}

// write makes a file with its directories.
func write(t *testing.T, root, path, text string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// loopCommand is a piece of Bash that can call the functions of the loop, in the root of a project.
func loopCommand(t *testing.T, root, script string, args ...string) *exec.Cmd {
	t.Helper()
	start, err := filepath.Abs("../../../scripts/loop/start.sh")
	if err != nil {
		t.Fatal(err)
	}
	script = "set -euo pipefail; shopt -s inherit_errexit; . \"$0\"\n" + script
	cmd := exec.Command("bash", append([]string{"-c", script, start}, args...)...)
	cmd.Dir = root
	return cmd
}

// loop is what this piece of Bash prints.
func loop(t *testing.T, root, script string, args ...string) string {
	t.Helper()
	cmd := loopCommand(t, root, script, args...)
	var problem strings.Builder
	cmd.Stderr = &problem
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the loop: %v\n%s%s", err, out, problem.String())
	}
	return string(out)
}

func expect(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s is %q, want %q", what, got, want)
	}
}

func expectFiles(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestReadABranchWithoutWork(t *testing.T) {
	root := testrepo.New(t, "go")
	head := git(t, root, "rev-parse", "HEAD")

	state := read(t, root)

	expect(t, "the branch", state.Branch, branch)
	expect(t, "HEAD", state.Head, head)
	expect(t, "the merge base", state.MergeBase, head)
	expect(t, "the session", state.Session, "")
	expectFiles(t, "changed", state.Changed, nil)
	expectFiles(t, "untracked", state.Untracked, nil)
	if len(state.Commits) != 0 || state.Locked {
		t.Errorf("commits %v and locked %t, want none and false", state.Commits, state.Locked)
	}
}

func TestReadTheBranch(t *testing.T) {
	for name, test := range map[string]struct {
		git  []string
		want string
	}{
		"another branch":           {[]string{"switch", "-qc", "fix/a/b"}, "fix/a/b"},
		"a tag with the same name": {[]string{"tag", branch}, branch},
		"no branch":                {[]string{"switch", "-q", "--detach"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			git(t, root, test.git...)
			expect(t, "the branch", read(t, root).Branch, test.want)
		})
	}
}

func TestReadTheChangedAndTheNewFiles(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, root, ".gitignore", "*.log\n")
	write(t, root, "old name.go", "package bill\n\n// The same text, so that Git finds the rename.\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "more files")

	const odd = "ünusual \"name\"\nwith a line break.txt"
	write(t, root, "bill.go", "package bill\n")
	git(t, root, "rm", "-q", "README.md")
	git(t, root, "mv", "old name.go", "new name.go")
	write(t, root, " staged.txt", "")
	git(t, root, "add", " staged.txt")
	write(t, root, odd, "")
	write(t, root, "new/file.txt", "")
	write(t, root, "ignored.log", "")
	git(t, root, "config", "status.showUntrackedFiles", "no")

	state := read(t, root)

	expectFiles(t, "changed", state.Changed,
		[]string{"bill.go", "README.md", "old name.go", "new name.go", " staged.txt"})
	expectFiles(t, "untracked", state.Untracked, []string{odd, "new/file.txt"})

	print0 := `; ((${#files[@]} == 0)) || printf '%s\0' "${files[@]}"`
	for script, got := range map[string][]string{
		"list_changes": state.Changed,
		"list ls-files -z --others --exclude-standard": state.Untracked,
	} {
		files := strings.Split(strings.TrimSuffix(loop(t, root, script+print0), "\x00"), "\x00")
		expectFiles(t, "compared with "+script, got, files)
	}
}

// contents has the text of every file below a directory.
func contents(t *testing.T, directory string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		found[path] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// A loop can run at the same time. An index that spl writes, or a lock of it, would make the
// commit of a session fail.
func TestReadWritesNothing(t *testing.T) {
	root := testrepo.New(t, "go")
	commit(t, root, "test: T01\n\n"+trailer+"tips/T01 test")
	// Git remembers the time of a file, and git status writes the new one to the index.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "bill.go"), later, later); err != nil {
		t.Fatal(err)
	}
	before := contents(t, root)

	read(t, root)

	after := contents(t, root)
	for path, text := range after {
		if old, ok := before[path]; !ok || old != text {
			t.Errorf("wrote %s", path)
		}
	}
	if len(after) < len(before) {
		t.Errorf("%d files, but %d before", len(after), len(before))
	}
}

func TestReadTheMergeBase(t *testing.T) {
	const origin = "refs/remotes/origin/main"
	for name, test := range map[string]struct {
		// prepare returns the merge base and the commits that are not in the base branch.
		prepare func(t *testing.T, root string) (string, []string)
	}{
		"the base branch went on": {func(t *testing.T, root string) (string, []string) {
			start := git(t, root, "rev-parse", "HEAD")
			own := commit(t, root, "own")
			git(t, root, "switch", "-q", base)
			commit(t, root, "other")
			git(t, root, "switch", "-q", branch)
			return start, []string{own}
		}},
		"the base branch was merged": {func(t *testing.T, root string) (string, []string) {
			own := commit(t, root, "own")
			git(t, root, "switch", "-q", base)
			other := commit(t, root, "other")
			git(t, root, "switch", "-q", branch)
			git(t, root, "merge", "-q", "--no-edit", base)
			return other, []string{git(t, root, "rev-parse", "HEAD"), own}
		}},
		"only origin has it": {func(t *testing.T, root string) (string, []string) {
			start := git(t, root, "rev-parse", "HEAD")
			git(t, root, "update-ref", origin, start)
			git(t, root, "branch", "-qD", base)
			return start, []string{commit(t, root, "own")}
		}},
		"origin is newer": {func(t *testing.T, root string) (string, []string) {
			merged := commit(t, root, "merged")
			git(t, root, "update-ref", origin, merged)
			return merged, []string{commit(t, root, "own")}
		}},
		"origin is older": {func(t *testing.T, root string) (string, []string) {
			git(t, root, "update-ref", origin, "main^")
			return git(t, root, "rev-parse", base), []string{commit(t, root, "own")}
		}},
		"a tag with the same name": {func(t *testing.T, root string) (string, []string) {
			start := git(t, root, "rev-parse", "HEAD")
			own := commit(t, root, "own")
			git(t, root, "tag", base)
			return start, []string{own}
		}},
		"no history in common": {func(t *testing.T, root string) (string, []string) {
			git(t, root, "switch", "-q", "--orphan", "alone")
			return "", []string{commit(t, root, "own")}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			mergeBase, commits := test.prepare(t, root)

			state := read(t, root)

			expect(t, "the merge base", state.MergeBase, mergeBase)
			var found []string
			for _, commit := range state.Commits {
				found = append(found, commit.SHA)
			}
			if !slices.Equal(found, commits) {
				t.Errorf("the commits are %q, want %q", found, commits)
			}
		})
	}
}

// The loop stops with the same words.
func TestReadWithoutTheBaseBranch(t *testing.T) {
	const problem = "there is no base branch main, here or in origin"
	root := testrepo.New(t, "go")
	git(t, root, "branch", "-qD", base)
	git(t, root, "tag", base) // not a branch

	_, err := gitx.Read(root, base, feature)
	if err == nil || err.Error() != problem {
		t.Errorf("the error is %v, want %s", err, problem)
	}
	out, _ := loopCommand(t, root, "read_settings").CombinedOutput()
	if !strings.Contains(string(out), problem) {
		t.Errorf("the loop does not say %q, but %q", problem, out)
	}
}

func TestReadOutsideARepository(t *testing.T) {
	testrepo.New(t, "go") // for the environment
	_, err := gitx.Read(t.TempDir(), base, feature)
	if err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("the error is %v, want the one of Git", err)
	}
}

func TestReadTheTrailers(t *testing.T) {
	root := testrepo.New(t, "go")
	want := map[string]gitx.Commit{}
	var newestFirst []string
	for _, test := range []struct {
		body string
		want gitx.Commit
	}{
		{"", gitx.Commit{}},
		{trailer + "tips/T01 test", gitx.Commit{Trailer: "tips/T01 test", Feature: "tips", Task: "T01", Step: "test"}},
		{trailer + "tips/T01 build", gitx.Commit{Trailer: "tips/T01 build", Feature: "tips", Task: "T01", Step: "build"}},
		{trailer + "tips/FIX-001 fix\nCo-Authored-By: x <x@example.com>",
			gitx.Commit{Trailer: "tips/FIX-001 fix", Feature: "tips", Task: "FIX-001", Step: "fix"}},
		{"production-line: tips/T2 test", gitx.Commit{Trailer: "tips/T2 test", Feature: "tips", Task: "T2", Step: "test"}},
		{trailer + "other/T01 test", gitx.Commit{Trailer: "other/T01 test", Feature: "other", Task: "T01", Step: "test"}},
		{trailer + "a/tips/T01 test", gitx.Commit{Trailer: "a/tips/T01 test", Feature: "a/tips", Task: "T01", Step: "test"}},
		{trailer + "tips/T03 test\n" + trailer + "tips/T04 build",
			gitx.Commit{Trailer: "tips/T03 test", Feature: "tips", Task: "T03", Step: "test"}},
		{trailer + "tips/T05 test\n  and more", gitx.Commit{Trailer: "tips/T05 test", Feature: "tips", Task: "T05", Step: "test"}},
		{trailer + "tips/T01 review", gitx.Commit{Trailer: "tips/T01 review"}},
		{trailer + "tips/T01 test now", gitx.Commit{Trailer: "tips/T01 test now"}},
		{trailer + "tips/T01  test", gitx.Commit{Trailer: "tips/T01  test"}},
		{trailer + "tips/X01 test", gitx.Commit{Trailer: "tips/X01 test"}},
		{trailer + "T01 test", gitx.Commit{Trailer: "T01 test"}},
		{trailer + "tips/T01 test\n\nNot the last paragraph.", gitx.Commit{}},
	} {
		sha := commit(t, root, "subject\n\n"+test.body)
		test.want.SHA = sha
		want[sha] = test.want
		newestFirst = append([]string{sha}, newestFirst...)
	}

	commits := read(t, root).Commits

	if len(commits) != len(want) {
		t.Fatalf("%d commits, want %d", len(commits), len(want))
	}
	seen := strings.Split(loop(t, root, `feature=$1; for commit in "${@:2}"; do
		echo "$(trailer_of "$commit")"; done`, append([]string{feature}, newestFirst...)...), "\n")
	for i, found := range commits {
		if found != want[newestFirst[i]] {
			t.Errorf("commit %d is %+v, want %+v", i, found, want[newestFirst[i]])
		}
		own := ""
		if found.Feature == filepath.Base(feature) {
			own = found.Task + " " + found.Step
		}
		expect(t, "compared with the loop, "+found.Trailer, own, seen[i])
	}
}

// The person can merge each task with a pull request of its own.
func TestReadTheCommitsOfAMergedBranch(t *testing.T) {
	root := testrepo.New(t, "go")
	git(t, root, "switch", "-qc", "task")
	test := commit(t, root, "test: T01\n\n"+trailer+"tips/T01 test")
	build := commit(t, root, "feat: T01\n\n"+trailer+"tips/T01 build")
	git(t, root, "switch", "-q", branch)
	git(t, root, "merge", "-q", "--no-ff", "-m", "Merge T01", "task")

	want := []gitx.Commit{
		{SHA: git(t, root, "rev-parse", "HEAD")},
		{SHA: build, Trailer: "tips/T01 build", Feature: "tips", Task: "T01", Step: "build"},
		{SHA: test, Trailer: "tips/T01 test", Feature: "tips", Task: "T01", Step: "test"},
	}
	if commits := read(t, root).Commits; !slices.Equal(commits, want) {
		t.Errorf("the commits are %+v, want %+v", commits, want)
	}
}

// startLoop takes the lock as a loop does, until the function that it returns is called.
func startLoop(t *testing.T, root string) (stop func()) {
	t.Helper()
	cmd := loopCommand(t, root, `lock_worktree; echo locked; read -r _ || true`)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop = func() {
		if !stopped {
			stopped = true
			stdin.Close()
			cmd.Wait()
		}
	}
	t.Cleanup(stop)
	if line, _ := bufio.NewReader(stdout).ReadString('\n'); line != "locked\n" {
		t.Fatalf("the loop has no lock: %q", line)
	}
	return stop
}

func TestReadTheLockOfTheLoop(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)

	stop := startLoop(t, root)
	if !read(t, root).Locked {
		t.Error("not locked while a loop runs")
	}
	if read(t, other).Locked {
		t.Error("the other worktree is locked too")
	}

	stop()
	if read(t, root).Locked {
		t.Error("still locked by the file that the loop left")
	}
}

// Two spl can look at the same time, and none of them is a loop.
func TestReadDoesNotTakeAnotherReaderForALoop(t *testing.T) {
	root := testrepo.New(t, "go")
	startLoop(t, root)()
	lock, err := os.Open(filepath.Join(root, ".git", "production-line.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if read(t, root).Locked {
		t.Error("locked by another reader")
	}
}

// saved writes the state file of a session as the loop does, and returns its path.
func saved(t *testing.T, root, on, of string, entries ...string) string {
	t.Helper()
	return strings.TrimSpace(loop(t, root, `branch=$1 feature=$2; state=$(state_file)
		session=("feature=$2" "branch=$1" "task=T01" "stage=2-test" "${@:3}")
		save_session; echo "$state"`, append([]string{on, of}, entries...)...))
}

func TestReadTheSessionThatWasNotAccepted(t *testing.T) {
	// The files that a test makes. It returns the one that the loop goes on from, or nothing.
	for name, prepare := range map[string]func(t *testing.T, root string) string{
		"none": func(t *testing.T, root string) string { return "" },
		"a session that failed": func(t *testing.T, root string) string {
			return saved(t, root, branch, feature, "ended=1", "ended_on="+branch)
		},
		"a loop that was killed": func(t *testing.T, root string) string {
			return saved(t, root, branch, feature)
		},
		"another feature on this branch": func(t *testing.T, root string) string {
			saved(t, root, branch, "docs/tips", "ended=1", "ended_on="+branch)
			return ""
		},
		"another feature, whose session left its branch for this one": func(t *testing.T, root string) string {
			saved(t, root, "other", "docs/tips", "ended=1", "ended_on="+branch)
			return ""
		},
		"another branch": func(t *testing.T, root string) string {
			saved(t, root, "other", feature, "ended=1", "ended_on=other")
			return ""
		},
		"another branch that was killed": func(t *testing.T, root string) string {
			saved(t, root, "other", feature)
			return ""
		},
		"a session that left its branch for this one": func(t *testing.T, root string) string {
			return saved(t, root, "other", feature, "ended=1", "ended_on="+branch)
		},
		"this one before another that left its branch": func(t *testing.T, root string) string {
			saved(t, root, "other", feature, "ended=1", "ended_on="+branch)
			return saved(t, root, branch, feature)
		},
		// The loop looks at older commits, so it can be killed there.
		"no branch, after a loop that was killed": func(t *testing.T, root string) string {
			git(t, root, "switch", "-q", "--detach")
			return saved(t, root, branch, feature)
		},
		"no branch, after a session that failed": func(t *testing.T, root string) string {
			git(t, root, "switch", "-q", "--detach")
			saved(t, root, branch, feature, "ended=1", "ended_on="+branch)
			return ""
		},
		"an empty file": func(t *testing.T, root string) string {
			if err := os.Truncate(saved(t, root, branch, feature), 0); err != nil {
				t.Fatal(err)
			}
			return ""
		},
		"a file that was not finished": func(t *testing.T, root string) string {
			file := saved(t, root, "other", feature, "ended=1", "ended_on="+branch)
			if err := os.Rename(file, file+".new"); err != nil {
				t.Fatal(err)
			}
			return ""
		},
		"a lock with a text": func(t *testing.T, root string) string {
			write(t, root, ".git/production-line.lock", "text\n")
			return ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "go")
			want := prepare(t, root)

			state := read(t, root)

			expect(t, "the session", state.Session, want)
			found := loop(t, root, `branch=$1 feature=$2; state=$(state_file)
				! find_session >/dev/null || echo "$state"`, state.Branch, feature)
			expect(t, "the session of the loop", state.Session, strings.TrimSpace(found))
		})
	}
}

// The name of the file has the directory as the loop writes it.
func TestReadTheSessionOfAFeatureInOtherWords(t *testing.T) {
	root := testrepo.New(t, "go")
	want := saved(t, root, branch, feature)
	for _, directory := range []string{feature + "/", "./" + feature, filepath.Join(root, feature)} {
		state, err := gitx.Read(root, base, directory)
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "the session of "+directory, state.Session, want)
	}
}

func TestReadTheSessionOfThisWorktree(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)
	want := saved(t, other, "other", feature)

	expect(t, "the session there", read(t, other).Session, want)
	expect(t, "the session here", read(t, root).Session, "")
}
