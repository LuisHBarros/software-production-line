package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// secondFix is another task for the finding of the fixture.
const secondFix = "\n- [ ] FIX-002 — Refuse no people\n\n  Finding: R-001\n  Severity: P2\n  Risk: Low\n  Complexity: Low\n" +
	"  Affected files: bill.go\n\n  Root cause:\n  Nothing looks at the number.\n\n  Expected behavior:\n  An error.\n\n" +
	"  Proposed correction:\n  Return an error.\n\n  Acceptance criteria:\n  - AC-02\n\n  Regression test:\n  `Split(1000, 0)` is an error.\n"

// planned is a project in a terminal after stage 5: T01 is done, and TASKS.md has two fix tasks that are not in Git.
func planned(t *testing.T) (r repo, before string) {
	t.Helper()
	r = newRepo(t)
	atTerminal(t)
	before, fixes, _ := strings.Cut(strings.Replace(r.read(tasksFile), "- [ ] T01", "- [x] T01", 1), "\n## Review fixes")
	r.write(tasksFile, before)
	r.git("commit", "-qam", "docs: T01 is done")
	r.write(tasksFile, before+"\n## Review fixes"+fixes+secondFix)
	return r, before
}

func (r repo) stat(path string) os.FileInfo {
	r.Helper()
	info, err := os.Stat(filepath.Join(r.root, path))
	if err != nil {
		r.Fatal(err)
	}
	return info
}

// shownIn are the changes that a person sees, with the sign of each line.
func shownIn(question *app.Question) string {
	var lines []string
	for _, hunk := range question.Changes {
		for _, line := range hunk.Lines {
			lines = append(lines, line.Sign+line.Text)
		}
	}
	return strings.Join(lines, "\n")
}

func TestApproveTheNewFixTasks(t *testing.T) {
	r, _ := planned(t)
	r.replace("bill.go", "package bill", "package bill // mine")
	text, head := r.read(tasksFile), r.says("rev-parse", "HEAD")

	next := read(t, r.root, tips).Next
	same(t, next.Stage+" "+next.File+" "+next.Of, "decide "+tasksFile+" FIX-001")
	question := r.asks(next.File, next.Of)
	same(t, question.What, "FIX-001 and FIX-002 of tips")
	same(t, question.Value, "not committed")
	same(t, question.Note, "")
	same(t, fmt.Sprint(question.Choices), "[{APPROVED false}]")
	shown := shownIn(question)
	for _, want := range []string{"\n+- [ ] FIX-001 — Split the remainder too\n", "\n+  Regression test:\n+  `Split(1000, 0)` is an error."} {
		if !strings.Contains(shown, want) {
			t.Errorf("it does not show %q:\n%s", want, shown)
		}
	}
	if strings.Contains(shown, "T01") {
		t.Errorf("it shows more than what is new:\n%s", shown)
	}

	info := r.stat(tasksFile)
	same(t, r.decides(tasksFile, "FIX-002", "APPROVED", ""), "approve FIX-001 and FIX-002 of tips")
	same(t, r.says("log", "-1", "--format=%B%P"), "docs: approve FIX-001 and FIX-002 of tips\n\nFixes-Approved: "+tasksFile+"\n"+head)
	same(t, r.says("show", "--format=", "--name-only", "HEAD"), tasksFile)
	same(t, r.says("show", "HEAD:"+tasksFile)+"\n", text)
	same(t, r.says("status", "--porcelain"), "M bill.go")
	if !os.SameFile(info, r.stat(tasksFile)) {
		t.Error("the file was replaced, though nothing in it changes")
	}
	next = read(t, r.root, tips).Next
	same(t, next.Stage+" "+next.Task+next.File, "6-fix-execution FIX-001")
}

func TestThereIsNoFixTaskToApprove(t *testing.T) {
	r, _ := planned(t)
	for of, want := range map[string]string{
		"T01":     tasksFile + " has no fix task T01 that waits for a person. These do: FIX-001, FIX-002",
		"FIX-003": tasksFile + " has no fix task FIX-003 that waits for a person",
		"Status":  tasksFile + " has no fix task Status that waits for a person",
	} {
		if _, err := app.ReadQuestion(context.Background(), r.root, tasksFile, of); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the error is %v, want %q", of, err, want)
		}
	}
	for _, value := range []string{"REJECTED", "PROPOSED", "DEFERRED"} {
		if err := app.CanDecide(context.Background(), r.root, tasksFile, "FIX-001", value); err == nil || !strings.Contains(err.Error(), "use APPROVED") {
			t.Errorf("%s: the error is %v", value, err)
		}
	}
	r.decides(tasksFile, "FIX-001", "APPROVED", "")
	_, err := app.ReadQuestion(context.Background(), r.root, tasksFile, "FIX-001")
	if want := tasksFile + " has nothing that a person decides: every fix task is in Git"; err == nil || err.Error() != want {
		t.Errorf("the error is %v, want %q", err, want)
	}
}

// The checks of every other decision hold here too.
func TestFixTasksAreNotApproved(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(r repo)
		want    string
	}{
		"in a session": {func(r repo) { r.Setenv("PL_STAGE", "5-fix-planning") }, "PL_STAGE is set"},
		"other files are staged": {func(r repo) {
			r.write("notes.txt", "mine\n")
			r.git("add", "notes.txt")
		}, "staged: notes.txt"},
		"another text": {func(r repo) { r.write(tasksFile, r.read(tasksFile)+"\n") }, tasksFile + " changed since it was shown"},
		// The commit would take back what somebody else committed, and the person did not see that.
		"another commit": {func(r repo) {
			text := r.read(tasksFile)
			r.git("checkout", "-q", "HEAD", "--", tasksFile)
			r.write(tasksFile, r.read(tasksFile)+"\nTheirs.\n")
			r.git("commit", "-qam", "theirs")
			r.write(tasksFile, text)
		}, tasksFile + " changed since it was shown"},
		"a hook says no": {func(r repo) { r.hook("echo not today; exit 1") }, "not today"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := planned(t)
			question := r.asks(tasksFile, "FIX-001")
			test.prepare(r)
			before := r.stat(tasksFile)
			err := r.refuses(question, "APPROVED", "", test.want)
			same(t, errors.Is(err, app.ErrChanged), strings.Contains(test.want, "changed since"))
			if !os.SameFile(before, r.stat(tasksFile)) {
				t.Error("the file was replaced")
			}
		})
	}
	t.Run("the artifacts are wrong", func(t *testing.T) {
		r, _ := planned(t)
		r.replace(tasksFile, "- [ ] FIX-002", "- [ ] FIX-001")
		r.refuses(r.asks(tasksFile, "FIX-001"), "APPROVED", "", "FIX-001 is already on line")
	})
}

// Stage 5 only adds tasks, and the title names only those. So whoever approves them has to know of anything else.
func TestSomethingElseChangesWithTheFixTasks(t *testing.T) {
	for name, test := range map[string]struct {
		change func(text string) string
		line   string // the text of the line that the note names, or empty if there is no note
	}{
		"only the tasks": {func(text string) string { return text }, ""},
		"the box of another task": {func(text string) string {
			return strings.Replace(text, "- [x] T01", "- [ ] T01", 1)
		}, "- [ ] T01 — Add a tip to a total"},
		"a field of another task": {func(text string) string {
			return strings.Replace(text, "  Risk: Low\n", "  Risk: Low\n  May change: go.mod\n", 1)
		}, "  May change: go.mod"},
		"a line less": {func(text string) string {
			return strings.Replace(text, "  Depends on: none\n", "", 1)
		}, "  Risk: Low"},
		"the last line before them less": {func(text string) string {
			return strings.Replace(text, "  - A unit test with an exact tip and one that is rounded.\n", "", 1)
		}, "  Verification:"},
		"another task": {func(text string) string {
			return text + "\n- [ ] T02 — More\n\n  Requirements: AC-01\n"
		}, "- [ ] T02 — More"},
		"another heading": {func(text string) string {
			return strings.Replace(text, "## Implementation\n", "## Work\n", 1)
		}, "## Work"},
		"a heading less": {func(text string) string {
			return strings.Replace(text, "## Implementation\n", "", 1)
		}, "- [x] T01 — Add a tip to a total"},
		"a new heading": {func(text string) string {
			return strings.Replace(text, "## Review fixes\n", "## Fixes\n\n### Of the first review\n", 1)
		}, ""},
		"a text after them": {func(text string) string { return text + "\n## Notes\n\nNone.\n" }, "## Notes"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := planned(t)
			text := test.change(r.read(tasksFile))
			r.write(tasksFile, text)
			note := r.asks(tasksFile, "FIX-001").Note
			if test.line == "" {
				same(t, note, "")
				return
			}
			line := strings.Count(text[:strings.Index(text, test.line+"\n")], "\n") + 1
			if want := fmt.Sprintf("%s:%d is no part of these tasks and changes too.", tasksFile, line); !strings.HasPrefix(note, want) {
				t.Errorf("the note is %q, want %q", note, want)
			}
		})
	}
}

// The loop does not do a task whose box is ticked.
func TestANewFixTaskThatIsTicked(t *testing.T) {
	r, _ := planned(t)
	r.replace(tasksFile, "- [ ] FIX-002", "- [x] FIX-002")
	same(t, r.asks(tasksFile, "FIX-001").Note, "FIX-002 is ticked already, so the loop will not do it.")
	r.replace(tasksFile, "- [x] T01", "- [ ] T01")
	if note := r.asks(tasksFile, "FIX-001").Note; !strings.Contains(note, "changes too.") || !strings.HasSuffix(note, " FIX-002 is ticked already, so the loop will not do it.") {
		t.Errorf("the note is %q", note)
	}
}

func TestTheLineEndsOfWindowsAreNoChange(t *testing.T) {
	r, _ := planned(t)
	r.write(".git/info/attributes", "*.md text\n")
	r.write(tasksFile, strings.ReplaceAll(r.read(tasksFile), "\n", "\r\n"))
	r.replace(tasksFile, "- [ ] FIX-002", "- [ ] FIX-003 — One more\r\n\r\n- [ ] FIX-002")
	question := r.asks(tasksFile, "FIX-001")
	same(t, question.What, "FIX-001, FIX-003 and FIX-002 of tips")
	same(t, question.Note, "")
	if shown := shownIn(question); strings.Contains(shown, "\n-") {
		t.Errorf("it shows other changes:\n%s", shown)
	}
}

// meanwhile runs a script the second time that spl asks Git if it ignores the files. That is after the last look at them,
// and right before the commit.
func (r repo) meanwhile(script string) {
	r.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		r.Fatal(err)
	}
	directory := r.TempDir()
	text := "#!/bin/sh\ncase \"$*\" in *check-ignore*)\n  if [ -e " + directory + "/once ] && [ ! -e " + directory + "/twice ]; then\n" +
		"    touch " + directory + "/twice\n    (" + script + ") >&2 </dev/null || exit 9\n  fi\n  touch " + directory + "/once\nesac\n" +
		"exec " + git + ` "$@"` + "\n"
	if err := errors.Join(os.Chmod(directory, 0o755), os.WriteFile(directory+"/git", []byte(strings.ReplaceAll(text, "GIT", git)), 0o755)); err != nil {
		r.Fatal(err)
	}
	r.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Nobody has seen this commit, so no decision may take it back.
func TestACommitInTheLastMoment(t *testing.T) {
	const theirs = "GIT add " + tasksFile + " && GIT commit -qm theirs -- " + tasksFile
	t.Run("before fix tasks", func(t *testing.T) {
		r, before := planned(t)
		r.write(".git/theirs", before+"\nTheirs.\n")
		ours := r.read(tasksFile)
		question := r.asks(tasksFile, "FIX-001")
		r.meanwhile("cp " + tasksFile + " .git/ours && cp .git/theirs " + tasksFile + " && " + theirs + " && cp .git/ours " + tasksFile)
		decided, err := question.Decide(context.Background(), "APPROVED", "")
		if err == nil || !strings.Contains(err.Error(), "somebody else committed in the meantime") {
			t.Errorf("the decision is %v and the error %v", decided, err)
		}
		same(t, r.says("log", "-1", "--format=%s"), "theirs")
		same(t, r.read(tasksFile), ours)
		if question.SameAs(r.asks(tasksFile, "FIX-001")) {
			t.Error("the person does not see that the changes are other ones now")
		}
	})
	t.Run("before a plan", func(t *testing.T) {
		r := newProposal(t)
		question := r.asks(planFile, "Status")
		r.meanwhile("echo Theirs. >>" + tasksFile + " && " + theirs)
		decided, err := question.Decide(context.Background(), "APPROVED", "")
		if err == nil || !strings.Contains(err.Error(), "somebody else committed in the meantime") {
			t.Errorf("the decision is %v and the error %v", decided, err)
		}
		same(t, r.says("log", "-1", "--format=%s", "--name-only"), "theirs\n\n"+tasksFile)
		same(t, r.asks(planFile, "Status").Value, "PROPOSED")
	})
}

// Before the first commit of TASKS.md all of it is new.
func TestFixTasksInAFileThatIsNotInGit(t *testing.T) {
	r, _ := planned(t)
	r.git("rm", "-q", "--cached", tasksFile)
	r.git("commit", "-qm", "docs: no tasks in Git")
	question := r.asks(tasksFile, "FIX-001")
	if shown := shownIn(question); !strings.HasPrefix(shown, "+# Tasks — tips\n") || question.Note == "" {
		t.Errorf("the note is %q, and it shows\n%s", question.Note, shown)
	}
	r.decides(tasksFile, "FIX-001", "APPROVED", "")
	same(t, r.says("show", "--format=", "--name-status", "HEAD"), "A\t"+tasksFile)
}

// Then the commit would have nothing of what the file has.
func TestFixTasksThatGitDoesNotSee(t *testing.T) {
	r, before := planned(t)
	r.write(".git/before", before)
	r.write(".git/info/attributes", "TASKS.md filter=old\n")
	r.git("config", "filter.old.clean", "cat >/dev/null; cat .git/before")
	_, err := app.ReadQuestion(context.Background(), r.root, tasksFile, "FIX-001")
	if err == nil || !strings.Contains(err.Error(), "Git sees no change in "+tasksFile) {
		t.Errorf("the error is %v", err)
	}
}
