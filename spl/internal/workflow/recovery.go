package workflow

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// Ended is how a run of the loop, or a stage without it, ended.
type Ended struct {
	Feature string // its directory from the root, and empty without one
	Task    string // of the session that it ended with, or empty
	Stage   string // the same. Without a task and a stage nothing had started yet
	Loop    bool   // it was the loop

	Outcome string // DONE, LIMIT, FAILED, CANCELLED or USAGE. Anything else means that nobody knows it
	Reason  string // of a failure, in the words of the loop or of spl
	Cause   string // why the agent says that its session failed, as in agents.Cause, or empty
}

// The steps that end most of the texts.
const (
	loopAgain  = "Start the loop again."
	stageAgain = "Start the stage again: enter on the home screen of spl does that while it is still the next step."
	whatIsNext = "enter on the home screen of spl goes on with what comes next, and spl status names it."
)

// Recovery says what a person can do after that, one step after the other. It looks at Git for what the session left, and
// if Git cannot say it, the steps only name less.
func (s *Service) Recovery(ctx context.Context, ended Ended) []string {
	if !ended.Loop {
		return ended.afterStage()
	}
	if at := aTask.FindStringSubmatch(ended.Reason); ended.Task == "" && at != nil {
		ended.Task = at[1]
	}
	switch ended.Outcome {
	case "DONE":
		return []string{"Every task is done. " + whatIsNext}
	case "LIMIT":
		return []string{loopAgain + " It goes on with the next task, and enter on the home screen of spl does the same."}
	case "USAGE":
		return []string{"The loop did not take its arguments, as the reason says. Start it with others."}
	case "FAILED", "CANCELLED":
		return ended.afterLoop(s.remains(ctx, ended))
	}
	return ended.afterKill(s.remains(ctx, ended))
}

// aTask is the start of a reason that names a task before the first session.
var aTask = regexp.MustCompile(`^((?:T|FIX-)[0-9]+): `)

// remains is what a session of the loop left in the project.
type remains struct {
	commits []string // of the task, the newest first, without those that were reverted
	tests   []string // of a T task, the oldest first, from which the loop goes on
	files   []string // of the session, which are not committed
	stage   string   // of the last session, which the loop has not accepted, or empty
	killed  bool     // the loop did not see its end
	merged  bool     // one of the commits is a merge
	began   string   // the commit before the last session, or empty
	out     *way     // back from what the last session committed, or nil. Only with a merge
}

// way is how the commits of a session go out of the branch without a revert. A revert of a merge only takes back what it
// changed: the loop still sees the commits that it brought.
type way struct {
	before string   // the commit before the session
	head   string   // of the branch now
	since  []string // what a person has committed on top, the oldest first
	merges bool     // one of these is a merge
	unsure []string // commits of the session that can be those of a person, because the loop was killed, the oldest first
}

func (s *Service) remains(ctx context.Context, ended Ended) remains {
	found, err := project.Find(s.Root)
	if err != nil {
		return remains{}
	}
	f, err := s.facts(found)
	if err != nil {
		return remains{}
	}
	f.keep(ctx.Err())
	f.read(ended.Feature)
	if !f.ok() {
		return remains{}
	}
	recorded, err := gitx.Recorded(f.git.Session)
	f.keep(err)
	left := remains{stage: recorded["stage"], began: shortened(recorded["before"]), killed: recorded["task"] != "" && recorded["ended"] == ""}
	attempt := f.attempt(ended.Task)
	commits, all := attempt, attempt
	if recorded["task"] == ended.Task && recorded["ended"] != "" {
		all, commits = f.judged(ended.Task, recorded) // also those without a trailer
	}
	if left.merged = slices.ContainsFunc(all, f.isMerge); left.merged && recorded["ended"] != "" {
		left.out = f.wayBack(recorded)
	}
	for _, commit := range slices.Backward(commits) {
		left.commits = append(left.commits, shortened(commit.SHA))
	}
	for _, commit := range attempt {
		left.tests = append(left.tests, shortened(commit.SHA))
	}
	left.files = f.uncommitted(recorded)
	if !f.ok() {
		return remains{}
	}
	return left
}

func (f *facts) isMerge(commit gitx.Entry) bool {
	second, err := f.repository.Exists(commit.SHA + "^2")
	f.keep(err)
	return second
}

// wayBack is the one from the commits of the last session, and nil if it has none.
func (f *facts) wayBack(recorded map[string]string) *way {
	_, head, err := f.repository.Head()
	f.keep(err)
	line, err := f.repository.Line(f.base)
	f.keep(err)
	session, err := f.repository.Since(recorded["before"])
	f.keep(err)
	onTop, err := f.repository.Since(recorded["ended"])
	f.keep(err)
	if len(session) == len(onTop) || !f.ok() {
		return nil
	}
	back := &way{before: shortened(recorded["before"]), head: shortened(head)}
	_, unsure := recorded["unsure"]
	gone := slices.DeleteFunc(slices.Clone(session), func(commit gitx.Entry) bool { return slices.Contains(onTop, commit) })
	for _, commit := range slices.Backward(line) {
		switch {
		case slices.Contains(onTop, commit):
			if takesBack(commit, gone) { // that has nothing to change any more
				gone = append(gone, commit)
				continue
			}
			back.since = append(back.since, shortened(commit.SHA))
			back.merges = back.merges || f.isMerge(commit)
		case unsure && slices.Contains(session, commit) && !f.own(commit.Commit):
			back.unsure = append(back.unsure, shortened(commit.SHA))
		}
	}
	return back
}

// takesBack says if a commit is a revert of one of these.
func takesBack(commit gitx.Entry, those []gitx.Entry) bool {
	return slices.ContainsFunc(reverts.FindAllStringSubmatch(commit.Message, -1), func(match []string) bool {
		return slices.ContainsFunc(those, func(one gitx.Entry) bool { return strings.HasPrefix(one.SHA, match[1]) })
	})
}

func shortened(sha string) string { return sha[:min(len(sha), 7)] }

// uncommitted are the files that keep the loop from going on after a session: look_around and list_changes.
func (f *facts) uncommitted(recorded map[string]string) []string {
	files := slices.Clone(f.git.Changed)
	if _, unseen := recorded["settings"]; unseen { // otherwise the session left no new file
		before, err := gitx.RecordedAll(f.git.Session, "untracked")
		f.keep(err)
		for _, file := range f.git.Untracked {
			if !slices.Contains(before, file) {
				files = append(files, file)
			}
		}
	}
	return files
}

// advice is what to do after a reason. In a step, {revert} is the one that reverts the commits of the task, {files} the one
// about files that are not committed, {began} shows what changed since the session, and $1 a part of the reason.
type advice struct {
	reason *regexp.Regexp
	steps  []string
	// red are more steps for a stage that writes tests, because the loop judges its commits with what they contain.
	red []string
}

func after(reason string, steps ...string) advice {
	return advice{reason: regexp.MustCompile(reason), steps: steps}
}

func (a advice) andForTests(steps ...string) advice {
	a.red = steps
	return a
}

const (
	revertThem    = "{revert}"
	aboutTheFiles = "{files}"
	sinceItBegan  = "{began}"
	readTheLog    = "The log shows what the session said last."
	linesBefore   = "The log of the attempt in the metrics has the lines before that, and spl loop in a terminal prints all of them."
	approveIt     = "Then approve PROJECT.md again."
	discoverAgain = "spl init lets an agent refresh PROJECT.md, so that it describes the project as it is now, and then asks for your approval."
	seen          = "A commit on top tells the loop that you have seen it and want to keep it. "
	orCorrect     = "Correct what is wrong first, or revert it. "

	judgedAsItWas = "The loop judges the commits of the task with the scripts and settings that they have, so a correction alone does not help."

	settingsChanged = "Compare the Git configuration (git config --list --show-origin), .git/info/exclude and the hooks with what " +
		"you want there, and take back what the session changed."
	branchChanged    = "Go back to the branch of the feature: git switch <branch>. Look at what the session committed on the other one."
	historyRewritten = "git reflog shows where the branch was before. Bring back what is missing."
)

// afterTheLoop has the reasons with which scripts/ralph.sh stops. The first one that fits counts.
var afterTheLoop = []advice{
	// Before the first session.
	after(`^timeout is not installed`, "Install timeout. It is a part of GNU coreutils."),
	after(`^another loop or its session is still running`,
		"Wait until the other one has ended, or cancel it where it runs. Only one loop can run in a worktree."),
	after(`^HEAD is detached`, "Go back to the branch of the feature, as the reason says."),
	after(`^no PROJECT\.md`, "Run project-discovery, which writes PROJECT.md, and approve it."),
	after(` is not committed$`, "Commit the file, because the loop goes only by what is in Git."),
	after(`^the artifacts are not valid`, "Run scripts/artifacts.sh of the framework with the directory of the feature. It names each problem with its line.",
		"Correct them and commit."),
	after(`^R-[0-9]+ is not APPROVED`, "Decide the finding, or take its fix out of TASKS.md."),
	after(` is not APPROVED$`, "Read the file, and approve it if it is right. enter on the home screen of spl opens the decision."),
	after(`^there is no base branch`, "Fetch the branch, or correct Base branch in PROJECT.md. "+approveIt),
	after(`must be like 60m$`, "Correct the setting in PROJECT.md. "+approveIt),
	after(` is (the base|a protected) branch$`, "Go to the branch of the feature: git switch <branch>. git switch -c makes a new one."),
	after(`^unknown commit in Discovered at`, discoverAgain),
	after(`^changed since PROJECT\.md was written`, discoverAgain),
	after(` depends on .*, which is open$`, "Put the other task before this one in TASKS.md, or correct Depends on. Commit that."),
	after(`^tests fail before the change`, "Correct these tests or the code, and commit that. Otherwise nobody can tell later if a test fails because of the task."),

	// The commands of the project.
	after(`^the (checks|test report) took longer than`, "Run the command yourself to see what takes so long. Correct that, or raise Check timeout in PROJECT.md. "+approveIt),
	after(`^the (checks|test report) changes? tracked files`, "Let the command write only files that Git ignores, and bring the others back: git restore <file>.").
		andForTests(judgedAsItWas, revertThem),
	after(`^the test report is not valid`, "Correct the script of Test report. scripts/test-report.sh of the framework says if its report is valid.").
		andForTests(judgedAsItWas, revertThem),

	// The tests of a task.
	after(`^red is not valid: ([0-9a-f]+) does not have the trailer of stage 2$`,
		"The commit $1 is the only reason, so revert only that commit: git revert --no-edit $1"),
	after(`^red is not valid`, "production-line-red/ in the Git directory has the evidence.",
		"If the script of Test report or the Red exceptions of the task are wrong, correct them.", revertThem,
		"A commit on top does not change that verdict."),
	after(`the checks pass (without the implementation|on the test commit)$`, "The tests have to fail without the code. See if Check runs them, and what they test.", revertThem),
	after(`^no commit changes a test`, "See if Test paths in PROJECT.md has the tests of the project.", revertThem),
	after(`^(no commit with a regression test|the test commit also changes|no fix after the test commit)`,
		"A fix needs a commit with only its test first, and then one with the correction.", revertThem),

	// What a session did.
	after(`^the session took longer than`, "Split the task if it is too large, or raise Stage timeout in PROJECT.md. "+approveIt),
	after(`^the session failed \(exit`, readTheLog),
	after(`^nothing was committed`, readTheLog, "The next run does the same stage again."),
	after(`^history was rewritten`, historyRewritten, seen),
	after(`^the branch changed`, branchChanged),
	after(`^the Git configuration or a hook changed`, settingsChanged, seen),
	after(`^changed protected files`, "Look at the change. "+seen+"A task can also permit a gate path under May change.",
		"If it is wrong: "+revertThem,
		"If the loop was killed, the file can also be from a commit of yours. But the loop names only the first commit that it refuses, so look at "+
			"everything since the session began: "+sinceItBegan+". If all of it is right, one more commit on top is enough: "+sayItIsSeen),
	after(`^changes hidden from Git`, "Show the files to Git again: git update-index --no-assume-unchanged --no-skip-worktree <file>. Then look at what changed in them."),
	after(`^(new files that are not committed|uncommitted changes)`, aboutTheFiles),
	after(`^a merge was committed`, "Look at what it brought. If it is right and the session was not one for tests: "+seen, "If not: "+revertThem),
	after(`^changed more than its box in TASKS\.md`, "Look at the change in TASKS.md. "+orCorrect+seen),
	after(`^marked as completed before the implementation`, "The box of the task was ticked together with its tests.", revertThem),
	after(`^changed tests`, "Stage 3 may not change a test. If the change is right: "+seen, "If it is wrong: "+revertThem),
	after(`^not marked as completed`, "The session did not finish the task, and the next run goes on with the same stage.",
		"If the task is done, tick its box in TASKS.md and commit that instead."),
	after(`^the checks fail`, "Run the command of Check in PROJECT.md to see what fails, correct it and commit that."),

	// The loop itself.
	after(`^git switch`, "A file that Git does not have is in the way. Move it away, and go back to the branch of the feature: git switch <branch>"),
	after(`^cannot read the link`, "Correct the link, or remove it."),
	after(`^(git .* failed|cannot (write|read|apply|commit) )`, linesBefore, "Look if the disk is full, and who owns the files of the project."),
	after(`^an unexpected error`, "The loop itself failed. "+linesBefore, "If that happens again, it is a problem of the framework."),
	after(`^interrupted`),
}

const unexplained = "spl does not know this reason. The log and the reason say what happened."

// find has the steps for a reason, and false if there are none for it.
func find(all []advice, reason string, tests bool) (steps []string, ok bool) {
	for _, one := range all {
		match := one.reason.FindStringSubmatchIndex(reason)
		if match == nil {
			continue
		}
		steps = one.steps
		if tests {
			steps = slices.Concat(steps, one.red)
		}
		for i, step := range steps {
			if i == 0 {
				steps = slices.Clone(steps)
			}
			steps[i] = string(one.reason.ExpandString(nil, step, reason, match))
		}
		return steps, true
	}
	return []string{unexplained}, false
}

// causes say what to do about the reason that the agent gives for its failure.
var causes = map[string]string{
	"quota":      "The quota of the tool is used up. Wait until there is a new one, or name another tool for the session in RUN.md or with --agent.",
	"rate_limit": "The tool got too many requests. Wait a few minutes.",
	"outage":     "The service of the tool did not answer. Try it later, or name another tool for the session in RUN.md or with --agent.",
	"context":    "The conversation got too long for the model. Make the work smaller, or name another model for the session.",
	"auth":       "Sign in to the tool in a terminal first, because nobody can do that in a session.",
}

// cause is the step for it, if the session failed by itself.
func (e Ended) cause() []string {
	if step := causes[e.Cause]; step != "" && strings.HasPrefix(e.Reason, "the session failed") {
		return []string{step}
	}
	return nil
}

// early says if the session did not get to its end. Then what it had committed until then can still be right.
func (e Ended) early() bool { return earlyEnds.MatchString(e.Reason) }

var earlyEnds = regexp.MustCompile(`^(interrupted$|the session took longer than |the session failed \(exit )`)

// ofTheMerge are the reasons that a merge in a session for tests brings, and that stay with a commit on top or a revert of
// one commit: what it brought has no trailer, and can be older than the tests.
var ofTheMerge = regexp.MustCompile(`^(red is not valid: [0-9a-f]+ does not have the trailer of stage 2$|tests fail before the change)`)

func (e Ended) afterLoop(left remains) []string {
	tests := e.Stage == Test || e.Stage == FixExecution
	steps, _ := find(afterTheLoop, e.Reason, tests)
	if cause := e.cause(); cause != nil { // it says more than the exit code
		steps = cause
	}
	if tests && left.merged && ofTheMerge.MatchString(e.Reason) {
		steps = []string{revertThem}
	}
	if e.Stage != "" && strings.HasPrefix(e.Reason, "the checks fail") {
		steps = append(steps, "If the work of the session is wrong: "+revertThem)
	}
	if e.Stage != "" && !slices.Contains(steps, aboutTheFiles) {
		steps = left.withFiles(steps)
	}
	switch {
	case !e.early() || e.Stage == "":
		steps = append(steps, loopAgain)
	default:
		if e.Stage == Test && len(left.tests) > 0 {
			steps = append(steps, loopAgain+left.goesOn(), "If tests are missing: "+revertThem)
			break
		}
		steps = append(steps, loopAgain+" It first checks what the session did, and then does the stage that is missing.")
	}
	return left.fill(steps)
}

// afterKill is for a loop that did not say how it ended.
func (e Ended) afterKill(left remains) []string {
	left.killed = true
	steps := []string{"The loop did not say how it ended. It was killed, or spl could not listen to it."}
	steps = append(steps, left.uncommitted()...)
	once := "Start the loop once before you commit anything, because it cannot tell your commits from those of the session yet."
	if e.Stage != Test || len(left.tests) == 0 {
		return append(steps, once)
	}
	return left.fill(append(steps, once+left.goesOn(), "If tests are missing, cancel it there. Then: "+revertThem))
}

// uncommitted is the step for the files that the session left.
func (r remains) uncommitted() []string {
	if len(r.files) == 0 {
		return nil
	}
	return []string{"The session left changes that are not committed: " + strings.Join(r.files, ", ") + ". " + r.aboutFiles()}
}

// withFiles adds the step for the files. It comes before one that changes commits, because Git refuses that if it would
// have to change one of these files.
func (r remains) withFiles(steps []string) []string {
	at := slices.IndexFunc(steps, func(step string) bool { return strings.Contains(step, revertThem) })
	if at < 0 {
		at = len(steps)
	}
	return slices.Concat(steps[:at], r.uncommitted(), steps[at:])
}

// aboutFiles says what to do with files that keep the loop from starting. Only a build can go on with a commit of a person:
// in the other stages the loop judges the commits, and after a kill it takes each one for one of the session.
func (r remains) aboutFiles() string {
	if r.killed || r.merged || r.stage == Test || r.stage == FixExecution {
		return "The loop does not start with them, and a commit of yours does not count as the work of this session. Put them away: " +
			"git stash --include-untracked, which takes every file that is not in Git."
	}
	return "The loop does not start with them. Commit the ones that belong to the work, and remove the others or put them away: " +
		"git stash --include-untracked."
}

// goesOn says what the loop does with the tests of a stage 2 that did not get to its end.
func (r remains) goesOn() string {
	return fmt.Sprintf(" The tests of the task are in Git already (%s). If their red is valid, the loop goes on with stage 3, and does not "+
		"do stage 2 again.", strings.Join(r.tests, ", "))
}

// fill puts the commits into the steps.
func (r remains) fill(steps []string) []string {
	revert := "Revert the commits of the task, and it starts again with its first stage: git revert --no-edit " + strings.Join(r.commits, " ")
	if len(r.commits) == 0 {
		revert = "Revert the commits of the task with git revert, the newest first, and it starts again with its first stage."
	}
	switch {
	case r.out != nil:
		revert = r.out.String()
	case r.merged:
		revert = "Take the commits of the task out of the branch. There is a merge among them, for which git revert needs -m 1."
	}
	began := "git diff " + r.began
	if r.began == "" {
		began = "git diff with the commit before it"
	}
	for i, step := range steps {
		steps[i] = strings.NewReplacer(revertThem, revert, aboutTheFiles, r.aboutFiles(), sinceItBegan, began).Replace(step)
	}
	return steps
}

// String has the commands, in their order. What goes out of the branch stays in another one.
func (w way) String() string {
	kept := "kept-" + w.head
	text := "Take the commits of the session out of the branch. A revert does not do here, because there is a merge among them. " +
		"First keep everything in another branch: git branch " + kept + ". Then go back to the commit before the session: git reset --keep " + w.before + "."
	switch {
	case w.merges:
		text += " What was committed on top of it is then only in " + kept + ", so merge again what you merged, and bring back the others with git cherry-pick: " +
			strings.Join(w.since, ", ") + "."
	case len(w.since) > 0:
		text += " Bring back what was committed on top of it: git cherry-pick --allow-empty " + strings.Join(w.since, " ") + "."
	}
	if len(w.unsure) > 0 {
		text += " The loop was killed, so commits of yours can be among them, which are then only in " + kept + ": " + strings.Join(w.unsure, ", ") +
			". Bring yours back with git cherry-pick, and then commit once more on top, so that the loop does not take them for the work of the session: " +
			"git commit --allow-empty -m seen."
	}
	return text
}

// takeBackDecisions is for a session that wrote what only a person writes.
const takeBackDecisions = "Take back what the session did to a decision of yours: git diff shows it, and git restore <file> brings the last commit back. " +
	"If Git does not have the file yet, take the value back in it, or remove the file."

// afterAStage has the reasons with which spl refuses what a stage without the loop left. A reason can have several of them.
var afterAStage = []advice{
	after(`^interrupted$`),
	after(`^the session took longer than`, "Raise Stage timeout in PROJECT.md if the stage needs more time. "+approveIt),
	after(`^the session failed \(exit`, readTheLog),
	after(`^it leaves changes in (.*)`, "Look at what the session left in $1, and take back what you do not want: git restore <file>, or remove a new file."),
	after(`^spl cannot say what it changed`, "Look at git status and git log yourself, because spl could not compare the project with how it was."),
	after(`^the Git configuration or a hook changed`, settingsChanged),
	after(`^the branch changed`, branchChanged),
	after(`^history was rewritten`, historyRewritten),
	after(`^nothing was committed`, readTheLog),
	after(`^changes that are not committed`, "Look at the files that the reason names. Commit what belongs to the work, and take back the rest: git restore <file>."),
	after(`( may not commit, but it made |^changed protected files|^committed changes that were there)`, "Look at what the session committed. Until you have done that, spl takes no decision and starts nothing: "+
		"spl status names the commit to go back to with git reset, which keeps the files. If nothing is wrong, a commit on top says that you have "+
		"seen it: git commit --allow-empty -m seen"),
	after(`may write only `, "Take back the changes in the other files: git restore <file>, or remove a new file."),
	after(`is no regular file any more$`, "Put a regular file in its place: git restore <file>."),
	after(`^the session did not write `, readTheLog),
	after(`had decisions of a person already`, "Take back the change, because the decisions in the file would be lost: git restore <file>. A new review needs a file without decisions."),
	after(`(only a person decides|only stage 9 sets ENFORCED|took back decisions of a person)`, takeBackDecisions),
	after(`^[^ ].*:[0-9]+: `, "Correct the line that the reason names."),
	after(`(still there|still runs?|process)`, "End what is still there, because it can go on changing files."),
}

// isTurn says if it is a part of the conversation about the requirements and the plan.
func (e Ended) isTurn() bool { return e.Stage == Requirements || e.Stage == Plan }

const talkAgain = "enter on the home screen of spl goes on with the conversation."

func (e Ended) afterStage() []string {
	again := stageAgain
	if e.isTurn() {
		again = talkAgain
	}
	switch e.Outcome {
	case "DONE":
		if e.Stage == Verification {
			return []string{"Read " + e.Feature + "/VERIFICATION.md, and commit it yourself: spl commits no report.", whatIsNext}
		}
		return []string{whatIsNext}
	case "FAILED", "CANCELLED":
	default:
		return []string{"Look at what the session left, because nobody checked it: git status and git log.", again}
	}
	steps := e.explain()
	if e.Stage == FixPlanning && strings.Contains(e.Reason, "the session did not write ") {
		return append(steps, "That can be right, if every finding is invalid. Then decide these findings again, because spl goes on "+
			"asking for their fixes: f on the home screen shows them.", "Otherwise start the stage again.")
	}
	return append(steps, again)
}

// explain has the steps for each part of the reason, and each step only once.
func (e Ended) explain() []string {
	steps, explained := e.cause(), false
	for reason := range strings.SplitSeq(e.Reason, "; ") {
		found, ok := find(afterAStage, reason, false)
		if !ok {
			continue // also a part of a name
		}
		explained = true
		for _, step := range found {
			if !slices.Contains(steps, step) {
				steps = append(steps, step)
			}
		}
	}
	if !explained {
		steps = append(steps, unexplained)
	}
	return steps
}
