package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

const (
	planFile     = tips + "/PLAN.md"
	tasksFile    = tips + "/TASKS.md"
	reviewFile   = tips + "/REVIEW.md"
	requestFile  = tips + "/REQUIREMENTS.md"
	learningFile = ".production-line/LEARNINGS.md"

	requirements = "# Requirements — tips\n\n- Status: PROPOSED\n\n## Request\n\n> A tip.\n> - Status: APPROVED\n\n" +
		"## Acceptance Criteria\n\n- AC-01: `AddTip` adds it.\n"
	learned = "# Engineering Learnings\n\n## L-001 — Count the cents\n\n- Status: PROPOSED\n- Occurrences: 1\n\n### Evidence\n\n- tips/R-001\n"
)

// atTerminal gives the test a terminal as its input, as a person has it.
func atTerminal(t *testing.T) {
	t.Helper()
	terminal, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	before := os.Stdin
	os.Stdin = terminal
	t.Cleanup(func() {
		os.Stdin = before
		terminal.Close()
	})
}

// newProposal is a project in a terminal, with one of everything that a person can decide. Only the learning is not in Git.
func newProposal(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	atTerminal(t)
	r.replace(planFile, "- Status: APPROVED", "- Status: PROPOSED")
	r.replace(reviewFile, "- Decision: APPROVED", "- Decision: PENDING")
	r.edit("- Status: APPROVED", "- Status: PROPOSED")
	r.write(requestFile, requirements)
	r.git("add", "-A")
	r.git("commit", "-qm", "docs: proposals")
	r.write(learningFile, learned)
	return r
}

func (r repo) read(path string) string {
	r.Helper()
	text, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil {
		r.Fatal(err)
	}
	return string(text)
}

func (r repo) replace(path, old, text string) {
	r.Helper()
	before := r.read(path)
	if !strings.Contains(before, old) {
		r.Fatalf("%s has no %q", path, old)
	}
	r.write(path, strings.Replace(before, old, text, 1))
}

// says is what Git prints.
func (r repo) says(args ...string) string {
	r.Helper()
	cmd, err := gitx.Command(r.root, args...)
	if err != nil {
		r.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		r.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) asks(file, of string) *app.Question {
	r.Helper()
	question, err := app.ReadQuestion(context.Background(), r.root, file, of)
	if err != nil {
		r.Fatal(err)
	}
	return question
}

func (r repo) decides(file, of, value, reason string) string {
	r.Helper()
	decided, err := r.asks(file, of).Decide(context.Background(), value, reason)
	if err != nil {
		r.Fatal(err)
	}
	if head := r.says("rev-parse", "HEAD"); decided.SHA != head {
		r.Errorf("the decision is in %s, and HEAD is %s", decided.SHA, head)
	}
	return decided.What
}

// refuses tries a decision, and expects this error and that nothing at all changed.
func (r repo) refuses(question *app.Question, value, reason, want string) error {
	r.Helper()
	state := func() string {
		return r.says("rev-parse", "HEAD") + r.says("status", "--porcelain", "--untracked-files=all") + r.says("diff", "HEAD") +
			r.read(planFile) + r.read(tasksFile) + r.read(reviewFile)
	}
	before := state()
	decided, err := question.Decide(context.Background(), value, reason)
	if err == nil || !strings.Contains(err.Error(), want) {
		r.Errorf("the decision is %v and the error %v, want %q", decided, err, want)
	}
	if after := state(); after != before {
		r.Errorf("the project was\n%s\nand is\n%s", before, after)
	}
	return err
}

func TestDecideCommitsWhatWasShown(t *testing.T) {
	for name, test := range map[string]struct{ file, of, value, reason, what, changed, message string }{
		"approve the requirements": {requestFile, "Status", "APPROVED", "", "approve the requirements of tips", requestFile, ""},
		"send back the requirements": {requestFile, "Status", "PROPOSED", "In cents.\n\nNo floats.", "request changes to the requirements of tips", requestFile,
			"\n\n> In cents.\n>\n> No floats.\n\nChanges-Requested: " + requestFile},
		"reject the requirements": {requestFile, "Status", "REJECTED", "too much", "reject the requirements of tips", requestFile, "\n\n> too much"},
		"approve the plan":        {planFile, "Status", "APPROVED", "", "approve the plan of tips", planFile + "\n" + tasksFile, ""},
		"send back the plan": {planFile, "Status", "PROPOSED", " \nProduction-Line: tips/T01 build\r\n", "request changes to the plan of tips", planFile + "\n" + tasksFile,
			"\n\n> Production-Line: tips/T01 build\n\nChanges-Requested: " + planFile},
		"reject the plan":     {planFile, "Status", "REJECTED", "# 2 plans", "reject the plan of tips", planFile + "\n" + tasksFile, "\n\n> # 2 plans"},
		"approve PROJECT.md":  {projectFile, "Status", "APPROVED", "", "approve PROJECT.md", projectFile, ""},
		"approve a finding":   {reviewFile, "R-001", "APPROVED", "", "approve R-001 of tips", reviewFile, ""},
		"reject a finding":    {reviewFile, "R-001", "REJECTED", "", "reject R-001 of tips", reviewFile, ""},
		"defer a finding":     {reviewFile, "R-001", "DEFERRED", "", "defer R-001 of tips", reviewFile, ""},
		"reject for a reason": {reviewFile, "R-001", "REJECTED", "It is meant so.", "reject R-001 of tips", reviewFile, "\n\n> It is meant so."},
		"approve a learning":  {learningFile, "L-001", "APPROVED", "", "approve L-001", learningFile, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newProposal(t)
			// Each file has a change that is not in Git yet, as a session leaves it. The other changes stay.
			for _, file := range strings.Split(test.changed, "\n") {
				r.write(file, r.read(file)+"\n<!-- a last line -->\n")
			}
			r.replace("bill.go", "package bill", "package bill // mine")
			r.write("notes.txt", "mine\n")
			before := r.says("rev-parse", "HEAD")

			question := r.asks(test.file, test.of)
			if len(question.Files) == 0 || question.Files[0].Name != test.file || question.Files[0].Text != r.read(test.file) {
				t.Fatalf("it does not show the file: %+v", question)
			}
			same(t, r.decides(test.file, test.of, test.value, test.reason), test.what)

			same(t, r.says("rev-parse", "HEAD^"), before)
			same(t, r.says("show", "--format=", "--name-only", "HEAD"), test.changed)
			same(t, r.says("log", "-1", "--format=%B"), "docs: "+test.what+test.message)
			same(t, r.says("log", "-1", "--format=%(trailers:key=Production-Line)"), "")
			same(t, r.asks(test.file, test.of).Value, test.value)
			if left := r.says("status", "--porcelain", "bill.go", "notes.txt"); left != "M bill.go\n?? notes.txt" {
				t.Errorf("the changes of the person are %q", left)
			}
			if found, _ := filepath.Glob(filepath.Join(r.root, tips, ".*")); len(found) > 0 {
				t.Errorf("it leaves %q", found)
			}
		})
	}
}

func TestAQuestionSaysWhatCanBeDecided(t *testing.T) {
	r := newProposal(t)
	values := func(question *app.Question) string {
		var values []string
		for _, choice := range question.Choices {
			value := choice.Value
			if choice.NeedsReason {
				value += " with a reason"
			}
			values = append(values, value)
		}
		return strings.Join(values, ", ")
	}
	const planned, each = "APPROVED, PROPOSED with a reason, REJECTED with a reason", "APPROVED, REJECTED, DEFERRED"
	for _, test := range []struct{ file, of, what, choices, start string }{
		{requestFile, "Status", "the requirements of tips", planned, "- Status: PROPOSED"},
		{planFile, "Status", "the plan of tips", planned, "- Status: PROPOSED"},
		{projectFile, "Status", "PROJECT.md", "APPROVED", "- Status: PROPOSED"},
		{reviewFile, "R-001", "R-001 of tips", each, "- Decision: PENDING"},
		{learningFile, "L-001", "L-001", each, "- Status: PROPOSED"},
		{filepath.Join(r.root, planFile), "Status", "the plan of tips", planned, "- Status: PROPOSED"},
	} {
		question := r.asks(test.file, test.of)
		same(t, question.What, test.what)
		same(t, values(question), test.choices)
		shown := question.Files[0]
		same(t, strings.Split(shown.Text, "\n")[shown.Line-1], test.start)
	}
	same(t, len(r.asks(planFile, "Status").Files), 2)
}

func TestThereIsNoQuestion(t *testing.T) {
	r := newProposal(t)
	outside := filepath.Join(t.TempDir(), "PLAN.md")
	if err := os.WriteFile(outside, []byte("- Status: PROPOSED\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.write("docs/alone/PLAN.md", "- Status: PROPOSED\n")
	r.write("docs/PROJECT.md", "- Status: PROPOSED\n")
	r.write("docs/linked/REVIEW.md", "")
	r.remove("docs/linked/REVIEW.md")
	r.link(filepath.Join(r.root, reviewFile), filepath.Join(r.root, "docs/linked/REVIEW.md"))
	for _, test := range []struct{ file, of, want string }{
		{"bill.go", "Status", "bill.go has nothing that a person decides"},
		{tasksFile, "T01", tasksFile + " has nothing that a person decides"},
		{"docs/PROJECT.md", "Status", "docs/PROJECT.md has nothing that a person decides"},
		{outside, "Status", "outside"},
		{"../PLAN.md", "Status", "outside"},
		{"docs/none/PLAN.md", "Status", "there is no file docs/none/PLAN.md"},
		{"docs/alone/PLAN.md", "Status", "there is no file docs/alone/TASKS.md"},
		{"docs/linked/REVIEW.md", "R-001", "docs/linked/REVIEW.md is no regular file"},
		{planFile, "R-001", "has only a Status to decide"},
		{reviewFile, "R-002", "has no R-002"},
	} {
		if question, err := app.ReadQuestion(context.Background(), r.root, test.file, test.of); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s %s: %+v and %v, want %q", test.file, test.of, question, err, test.want)
		}
	}
}

func TestDecideRefuses(t *testing.T) {
	for name, test := range map[string]struct {
		file, of, value, reason string
		prepare                 func(r repo) // after the person has seen the files
		want                    string
	}{
		"in a session":            {planFile, "Status", "APPROVED", "", func(r repo) { r.Setenv("PL_TASK", "T01") }, "PL_TASK is set"},
		"in a session of a stage": {planFile, "Status", "APPROVED", "", func(r repo) { r.Setenv("PL_STAGE", "") }, "PL_STAGE is set"},
		"without a terminal": {reviewFile, "R-001", "REJECTED", "", func(r repo) {
			file, err := os.Open(os.DevNull)
			if err != nil {
				r.Fatal(err)
			}
			r.Cleanup(func() { file.Close() })
			os.Stdin = file
		}, "no terminal"},
		"other files are staged": {planFile, "Status", "APPROVED", "", func(r repo) {
			r.write("notes.txt", "mine\n")
			r.git("add", "notes.txt")
		}, "staged: notes.txt"},
		"the file changed":         {planFile, "Status", "APPROVED", "", func(r repo) { r.write(planFile, r.read(planFile)+"\n") }, planFile + " changed since it was shown"},
		"the other file changed":   {planFile, "Status", "APPROVED", "", func(r repo) { r.write(tasksFile, r.read(tasksFile)+"\n") }, tasksFile + " changed since it was shown"},
		"no reason to reject":      {planFile, "Status", "REJECTED", " \n", nil, "needs a reason"},
		"no reason to send back":   {requestFile, "Status", "PROPOSED", "", nil, "needs a reason"},
		"another word":             {planFile, "Status", "DEFERRED", "", nil, "cannot be DEFERRED"},
		"a rejected project":       {projectFile, "Status", "REJECTED", "no", nil, "cannot be REJECTED"},
		"nothing new to send back": {planFile, "Status", "PROPOSED", "more", nil, "is as in the last commit"},
		"on no branch":             {planFile, "Status", "APPROVED", "", func(r repo) { r.git("switch", "-q", "--detach") }, "HEAD is on no branch"},
		"a loop runs": {planFile, "Status", "APPROVED", "", func(r repo) {
			lock, err := os.Create(filepath.Join(r.root, ".git/production-line.lock"))
			if err == nil {
				r.Cleanup(func() { lock.Close() })
				err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
			}
			if err != nil {
				r.Fatal(err)
			}
		}, "a loop is running"},
		"a hook says no": {planFile, "Status", "APPROVED", "", func(r repo) {
			path := filepath.Join(r.root, ".git/hooks/pre-commit")
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte("#!/bin/sh\necho not today\nexit 1\n"), 0o755)); err != nil {
				r.Fatal(err)
			}
		}, "not today"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newProposal(t)
			question := r.asks(test.file, test.of)
			if test.prepare != nil {
				test.prepare(r)
			}
			err := r.refuses(question, test.value, test.reason, test.want)
			same(t, errors.Is(err, app.ErrChanged), strings.Contains(test.want, "changed since"))
		})
	}
}

func TestRequirementsWithoutACriterionCannotBeApproved(t *testing.T) {
	r := newProposal(t)
	r.write(requestFile, strings.Replace(requirements, "- AC-01: `AddTip` adds it.\n", "", 1))
	r.refuses(r.asks(requestFile, "Status"), "APPROVED", "", "no acceptance criteria")
	r.decides(requestFile, "Status", "PROPOSED", "It needs criteria.")
}

// The problems of the script are the error, and the file is as the person left it.
func TestDecideRestoresTheFileIfTheArtifactsAreWrong(t *testing.T) {
	r := newProposal(t)
	r.write(tasksFile, r.read(tasksFile)+"\n- [ ] T01 — Again\n\n  Depends on: none\n")
	if err := os.Chmod(filepath.Join(r.root, planFile), 0o600); err != nil {
		t.Fatal(err)
	}
	r.refuses(r.asks(planFile, "Status"), "APPROVED", "", "T01 is already on line")
	info, err := os.Stat(filepath.Join(r.root, planFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file has the mode %v and %v", info.Mode(), err)
	}
}

// Somebody saves a file while the script runs: nothing of theirs is lost, and nobody approves it unseen.
func TestAnEditDuringTheDecision(t *testing.T) {
	for name, file := range map[string]string{"of the decision": planFile, "beside it": tasksFile} {
		t.Run(name, func(t *testing.T) {
			r := newProposal(t)
			question := r.asks(planFile, "Status")
			framework := t.TempDir()
			// It has only what a decision needs: a script that saves the file as an editor would, and finds nothing wrong.
			script := "#!/bin/sh\necho mine >>" + filepath.Join(r.root, file) + "\n"
			for path, text := range map[string]string{"scripts/ralph.sh": "", "scripts/artifacts.sh": script} {
				path = filepath.Join(framework, path)
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o755)); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("SPL_FRAMEWORK_DIR", framework)
			before := r.says("rev-parse", "HEAD")
			decided, err := question.Decide(context.Background(), "APPROVED", "")
			if !errors.Is(err, app.ErrChanged) || r.says("rev-parse", "HEAD") != before {
				t.Errorf("the decision is %v and the error %v", decided, err)
			}
			if !strings.HasSuffix(r.read(file), "\nmine\n") {
				t.Errorf("the edit is lost:\n%s", r.read(file))
			}
			if r.asks(planFile, "Status").Value != "PROPOSED" {
				t.Error("the plan is approved")
			}
		})
	}
}

// Git reads the files later than spl compares them. This filter runs at that moment, and somebody saves a file then.
func TestASaveAtTheMomentOfTheCommit(t *testing.T) {
	r := newProposal(t)
	r.write(".git/info/attributes", "*.md filter=late\n")
	r.git("config", "filter.late.clean", "cat; grep -q '^- Status: APPROVED' "+planFile+" && echo unseen | tee -a "+planFile+" >>"+tasksFile+"; true")
	shown := r.asks(planFile, "Status")
	decided, err := shown.Decide(context.Background(), "APPROVED", "")
	if err != nil || decided.Problem != "" {
		t.Fatalf("the decision is %v and the error %v", decided, err)
	}
	r.git("config", "filter.late.clean", "cat")
	same(t, r.says("show", "HEAD:"+planFile)+"\n", strings.Replace(shown.Files[0].Text, "Status: PROPOSED", "Status: APPROVED", 1))
	same(t, r.says("show", "HEAD:"+tasksFile)+"\n", shown.Files[1].Text)
	for _, file := range []string{planFile, tasksFile} {
		if !strings.HasSuffix(r.read(file), "\nunseen\n") {
			t.Errorf("the edit of %s is lost:\n%s", file, r.read(file))
		}
	}
	same(t, r.says("diff", "--name-only"), planFile+"\n"+tasksFile)
	same(t, r.says("diff", "--cached", "--name-only"), "")
}

// hook is what the project runs before each commit.
func (r repo) hook(script string) {
	r.Helper()
	r.write(".git/hooks/pre-commit", "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(filepath.Join(r.root, ".git/hooks/pre-commit"), 0o755); err != nil {
		r.Fatal(err)
	}
}

// A hook can put something into the commit that nobody has seen.
func TestAHookThatChangesTheCommit(t *testing.T) {
	r := newProposal(t)
	r.hook("mkdir -p out; echo x >out/x.txt; git add out/x.txt; rm -r out")
	r.refuses(r.asks(planFile, "Status"), "APPROVED", "", "a hook of the project changed what the commit would have: out/x.txt")

	r.hook("sed 's/^# Tips$/# The plan/' " + planFile + " >plan.tmp; cat plan.tmp >" + planFile + "; rm plan.tmp; git add " + planFile)
	head := r.says("rev-parse", "HEAD")
	_, err := r.asks(planFile, "Status").Decide(context.Background(), "APPROVED", "")
	if err == nil || !strings.Contains(err.Error(), "a hook of the project changed what the commit would have: "+planFile) || r.says("rev-parse", "HEAD") != head {
		t.Errorf("the error is %v", err)
	}
	// The person sees the text of the hook now, and can approve that.
	again := r.asks(planFile, "Status")
	if again.Value != "PROPOSED" || !strings.Contains(again.Files[0].Text, "# The plan\n") {
		t.Errorf("the plan is %s:\n%s", again.Value, again.Files[0].Text)
	}
	r.decides(planFile, "Status", "APPROVED", "")
}

// The decision was about the files as they were, and not about what somebody else commits in the middle of it.
func TestSomebodyElseCommitsDuringTheDecision(t *testing.T) {
	r := newProposal(t)
	r.hook("echo theirs >theirs.txt; unset GIT_INDEX_FILE; git add theirs.txt; git commit --quiet --no-verify -m theirs -- theirs.txt")
	decided, err := r.asks(planFile, "Status").Decide(context.Background(), "APPROVED", "")
	if err == nil || !strings.Contains(err.Error(), "somebody else committed in the meantime") {
		t.Errorf("the decision is %v and the error %v", decided, err)
	}
	same(t, r.says("log", "-1", "--format=%s", "--name-only"), "theirs\n\ntheirs.txt")
	same(t, r.says("status", "--porcelain", "--untracked-files=no"), "")
	same(t, r.asks(planFile, "Status").Value, "PROPOSED")
}

// What Git would refuse stops the decision before the file with it is written.
func TestDecideAsksGitBeforeItWrites(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(r repo)
		want    string
	}{
		"an ignored plan": {func(r repo) {
			r.git("rm", "-q", "--cached", planFile, tasksFile)
			r.git("commit", "-qm", "docs: no plans in Git")
			r.write(".git/info/exclude", tips+"/\n")
		}, "Git ignores " + planFile + ", " + tasksFile + ","},
		"a locked index": {func(r repo) { r.write(".git/index.lock", "") }, "has locked the index"},
		"a merge":        {func(r repo) { r.write(".git/MERGE_HEAD", r.says("rev-parse", "HEAD")+"\n") }, "End it first"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newProposal(t)
			test.prepare(r)
			stat := func() os.FileInfo {
				info, err := os.Stat(filepath.Join(r.root, planFile))
				if err != nil {
					t.Fatal(err)
				}
				return info
			}
			before := stat()
			r.refuses(r.asks(planFile, "Status"), "APPROVED", "", test.want)
			if !os.SameFile(before, stat()) {
				t.Error("the file with the decision was replaced")
			}
		})
	}
}

// Whatever happens after the commit, it is there, and the person has to know that.
func TestADecisionWithAProblemAfterTheCommit(t *testing.T) {
	r := newProposal(t)
	r.write(".git/hooks/reference-transaction", "#!/bin/sh\n[ \"$1\" != committed ] || touch .git/index.lock\n")
	if err := os.Chmod(filepath.Join(r.root, ".git/hooks/reference-transaction"), 0o755); err != nil {
		t.Fatal(err)
	}
	decided, err := r.asks(planFile, "Status").Decide(context.Background(), "APPROVED", "")
	if err != nil {
		t.Fatal(err)
	}
	same(t, decided.SHA, r.says("rev-parse", "HEAD"))
	if !strings.Contains(decided.Problem, "index.lock") || !strings.Contains(decided.Problem, "git reset -- "+planFile+" "+tasksFile) ||
		strings.Contains(decided.Problem, "hook") {
		t.Errorf("the problem is %q", decided.Problem)
	}
	same(t, r.asks(planFile, "Status").Value, "APPROVED")
}

// Whoever has the file open, or reads it at that moment, has all of the old text and no part of the new one.
func TestTheFileIsReplacedAtOnce(t *testing.T) {
	r := newProposal(t)
	before, other := r.read(planFile), filepath.Join(t.TempDir(), "PLAN.md")
	if err := os.Link(filepath.Join(r.root, planFile), other); err != nil {
		t.Skip(err)
	}
	r.decides(planFile, "Status", "APPROVED", "")
	text, err := os.ReadFile(other)
	if err != nil || string(text) != before {
		t.Errorf("the old file has %v\n%s", err, text)
	}
	left, err := filepath.Glob(filepath.Join(r.root, tips, ".spl-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("%q are left, and %v", left, err)
	}
}

// An approval that a session wrote is none until a person commits it.
func TestApproveWhatIsNotInGit(t *testing.T) {
	r := newProposal(t)
	r.replace(planFile, "- Status: PROPOSED", "- Status: APPROVED")
	r.decides(planFile, "Status", "APPROVED", "")
	r.refuses(r.asks(planFile, "Status"), "APPROVED", "", "is as in the last commit")
}

func TestTheRequirementsSayThatAnOldPlanGoesOn(t *testing.T) {
	r := newProposal(t)
	same(t, r.asks(requestFile, "Status").Note, "")
	r.decides(planFile, "Status", "APPROVED", "")
	note := r.asks(requestFile, "Status").Note
	if !strings.Contains(note, planFile+" is still APPROVED") {
		t.Errorf("the note is %q", note)
	}
}

func TestTheStatusNamesTheDecision(t *testing.T) {
	r := newProposal(t)
	next := func(feature string) string {
		next := read(t, r.root, feature).Next
		return next.Stage + " " + next.File + " " + next.Of
	}
	same(t, next(""), "decide "+projectFile+" Status")
	r.decides(projectFile, "Status", "APPROVED", "")
	same(t, next(tips), "decide "+requestFile+" Status")
	r.decides(requestFile, "Status", "APPROVED", "")
	same(t, next(tips), "decide "+planFile+" Status")
	r.decides(planFile, "Status", "APPROVED", "")
	same(t, next(tips), "2-test  ")
	r.write(tasksFile, strings.ReplaceAll(r.read(tasksFile), "- [ ]", "- [x]"))
	same(t, next(tips), "decide "+reviewFile+" R-001")
	r.decides(reviewFile, "R-001", "REJECTED", "")
	same(t, next(tips), "decide "+learningFile+" L-001")
}
