package workflow

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// This file reads what the loop left, by the rules of scripts/loop/recovery.sh.

// own says if a commit has a trailer of this feature: trailer_of in scripts/loop/tasks.sh.
func (f *facts) own(commit gitx.Commit) bool { return commit.Feature == filepath.Base(f.feature) }

// attempt has the commits of the last attempt at an open T task that still count, from its first
// test on, the oldest first: find_attempt and find_interrupted_work.
func (f *facts) attempt(task string) []gitx.Entry {
	if !f.ok() {
		return nil
	}
	history, err := f.repository.Line(f.base)
	f.keep(err)
	var commits []gitx.Entry
	for _, commit := range f.kept(history) {
		if !f.own(commit.Commit) || commit.Task != task {
			continue
		}
		if f.ticks(commit.SHA, task) {
			break // an older attempt, because the box is open again
		}
		commits = append([]gitx.Entry{commit}, commits...)
	}
	for i, commit := range commits {
		if commit.Step == "test" {
			return commits[i:]
		}
	}
	return nil
}

// ticks says if a commit ticks the box of the task.
func (f *facts) ticks(commit, task string) bool {
	return hasTask(f.tasksIn(commit), task, isDone) && !hasTask(f.tasksIn(commit+"^"), task, isDone)
}

var reverts = regexp.MustCompile(`.*This reverts commit ([0-9a-f]{7,64})`)

// kept has the commits that were not reverted. They have to start with the newest, so that also a
// revert can be reverted. A commit of a session reverts nothing.
func (f *facts) kept(commits []gitx.Entry) []gitx.Entry {
	var found []gitx.Entry
	reverted := f.reverted(commits)
	for _, commit := range commits {
		if !reverted(commit.SHA) {
			found = append(found, commit)
		}
	}
	return found
}

func (f *facts) reverted(commits []gitx.Entry) func(sha string) bool {
	var names []string
	reverted := func(sha string) bool {
		for _, name := range names {
			if strings.HasPrefix(sha, name) {
				return true
			}
		}
		return false
	}
	for _, commit := range commits {
		if f.own(commit.Commit) || reverted(commit.SHA) {
			continue
		}
		for _, match := range reverts.FindAllStringSubmatch(commit.Message, -1) {
			names = append(names, match[1])
		}
	}
	return reverted
}

// stopped finds a session that the loop did not accept and that waits for a person.
//
// It cannot run the checks again as the loop does. So a session with commits waits until a person
// looked at it, also if the loop would accept it now.
func (f *facts) stopped(next NextAction, loop bool, add adder) {
	recorded, err := gitx.Recorded(f.git.Session)
	f.keep(err)
	task, ended := recorded["task"], recorded["ended"]
	if task == "" { // no session, but the loop judges the tests of a task each time that it starts
		if next.Stage == Build {
			f.rejected(next.Task, nil, add)
		}
		return
	}
	file := f.shown(f.git.Session)
	switch {
	case ended == "":
		switch {
		case loop:
		case f.isApproved():
			add(Stopped, file+interrupted(recorded)+f.startOnce())
		case next.Stage != Requirements && next.Stage != Plan: // these lead to the approval that is missing
			add(Stopped, file+interrupted(recorded)+f.approveFirst(file, recorded))
		}
	case recorded["branch"] != f.git.Branch && !f.someoneSince(ended):
		add(Stopped, file+beganElsewhere(recorded))
	case f.rejected(task, recorded, add):
	case f.untagged(task, recorded):
		add(Stopped, file+": the loop does not accept the tests of "+task+", because a commit of its session does "+
			`not have the trailer "`+task+` test". A commit on top does not change that: revert the commits of the task`)
	case f.waits(recorded):
		add(Stopped, file+f.notAccepted(recorded))
	}
}

// waitsFor adds the blocker of a decision, which is a commit on top whatever it is about.
func (f *facts) waitsFor(next NextAction, add adder) {
	file, _ := f.inProject(next.File)
	if waiting := f.sessions(file); waiting.Reason != "" {
		add(Stopped, waiting.Reason)
	}
}

func interrupted(recorded map[string]string) string {
	return ": " + recorded["task"] + " " + recorded["stage"] + " was interrupted, and nobody checked it. "
}

const sayItIsSeen = "git commit --allow-empty -m seen"

// lookAt is how a person sees what has changed since a session began.
func lookAt(recorded map[string]string) string {
	return "git status and git diff " + shortened(recorded["before"])
}

// approveFirst is how the loop gets to look at a session that was interrupted if an approval is missing. The state file is
// the one with that session.
func (f *facts) approveFirst(state string, recorded map[string]string) string {
	plan := f.name(planName)
	if _, err := os.Stat(filepath.Join(f.repository.Root, plan)); err != nil {
		return "The loop cannot check it any more, because there is no " + plan + ". Look at " + lookAt(recorded) +
			" yourself. If all of it is right, remove what the loop wrote down about the session: rm " + state
	}
	missing := plan
	if project := f.ofTheProject(); project == nil {
		missing = projectName
	} else if project.setting(theStatus).Text != approved {
		missing = project.projectFile
	}
	return "The loop checks it only once " + missing + " is approved. Decide about " + missing + " first, and then start the loop once"
}

// checkedLater is for a decision that the loop needs before it can look. The commit of that does no harm: the loop judges it
// with those of the session, and does not take it for the look. But it stops at the first commit that it refuses, so a person
// has to see the others too.
func (f *facts) checkedLater(recorded map[string]string) string {
	text := "The loop checks it once this is approved. "
	if there, err := f.repository.Exists(recorded["before"]); err != nil || !there {
		f.keep(err)
		return text + "spl cannot show what it did, because the commit before it is gone, so look at git log and git status"
	}
	changed, err := f.repository.Changed(recorded["before"], nil)
	f.keep(err)
	if len(changed) > 0 {
		text += "Commits since it began changed " + Few(changed) + ". "
	}
	return text + "Look at all of that before you decide: " + lookAt(recorded) + ". The loop stops at the first commit that it refuses and " +
		"names only that one. Then commit on top only if everything there is right: " + sayItIsSeen
}

// few is how many names fit on a screen with 60 columns.
const few = 3

// Few names only the first ones of many.
func Few(names []string) string {
	if more := len(names) - few; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:few], ", "), more)
	}
	return strings.Join(names, ", ")
}

// startOnce is how the loop gets to look at a session that was interrupted.
func (f *facts) startOnce() string {
	if f.isOutdated() {
		return "Refresh PROJECT.md with spl init, because one of its sources changed. Then start the loop once before you commit anything else"
	}
	changed, err := f.repository.Uncommitted()
	f.keep(err)
	if len(changed) > 0 {
		return "Start the loop once before you commit. It does not start with changes that are not committed, so put them away until then: git stash"
	}
	return "Start the loop once before you commit"
}

func beganElsewhere(recorded map[string]string) string {
	return ": the session of " + recorded["task"] + " " + recorded["stage"] + " began on the branch " + recorded["branch"] +
		". Go back to it, or commit on top to go on here"
}

func (f *facts) notAccepted(recorded map[string]string) string {
	next := "start the loop again, or commit on top if it is right"
	if !f.isApproved() || f.isOutdated() {
		next = "commit on top if it is right: " + sayItIsSeen
	}
	return ": the loop stopped at " + recorded["task"] + " " + recorded["stage"] + " and did not accept it. " +
		"Look at what the session did, with " + lookAt(recorded) + ". Then " + next
}

// isApproved says if the loop for the feature finds the approvals that it asks for before it looks at its last session:
// require_approved_artifacts in scripts/loop/start.sh. Only a person gives them.
func (f *facts) isApproved() bool {
	loop := f.ofTheProject()
	if loop == nil {
		return false
	}
	plan, err := os.ReadFile(filepath.Join(f.repository.Root, f.name(planName)))
	if err != nil {
		return false // the directory has another name, or there is no plan any more
	}
	status, _ := project.SettingIn(string(plan), theStatus)
	return status == approved && loop.setting(theStatus).Text == approved
}

// isOutdated says if the loop does not start because of a source of PROJECT.md.
func (f *facts) isOutdated() (outdated bool) {
	if loop := f.ofTheProject(); loop != nil {
		outdated = loop.changedSources() != ""
		f.keep(loop.err)
	}
	return outdated
}

// ofTheProject has PROJECT.md as it is now, and is nil if nobody can read it.
func (f *facts) ofTheProject() *facts {
	found, err := project.Find(f.repository.Root)
	if err != nil {
		return nil
	}
	loop, err := (&Service{Root: f.repository.Root}).facts(found)
	if err != nil {
		return nil
	}
	return loop
}

// waits says if nobody has looked at a session that ended: person_committed_since.
func (f *facts) waits(recorded map[string]string) bool {
	// The loop forgets the settings if the session left nothing behind that is not committed.
	_, left := recorded["settings"]
	if recorded["before"] == recorded["ended"] && !left {
		return false
	}
	return f.nobodySince(recorded["ended"])
}

// nobodySince says if HEAD has this commit, and no commit of a person on top.
func (f *facts) nobodySince(ended string) bool {
	contains, looked := f.since(ended)
	return contains && !looked // or a person took commits away or changed them
}

// someoneSince says if HEAD has this commit, and one of a person on top.
func (f *facts) someoneSince(ended string) bool {
	contains, looked := f.since(ended)
	return contains && looked
}

func (f *facts) since(ended string) (contains, looked bool) {
	contains, err := f.repository.Contains(ended)
	f.keep(err)
	if !contains || !f.ok() {
		return false, false
	}
	since, err := f.repository.Since(ended)
	f.keep(err)
	return f.ok(), slices.ContainsFunc(since, func(commit gitx.Entry) bool { return commit.Trailer == "" || f.own(commit.Commit) })
}

// rejected adds a blocker if the last verdict says that the red of the task is not valid, and the
// loop will judge the same commits again. That is so whatever was committed on top.
func (f *facts) rejected(task string, recorded map[string]string, add adder) bool {
	file, tests := f.verdict(task)
	if tests == "" || !f.inAttempt(task, tests) && !f.survives(task, tests, recorded) {
		return false
	}
	add(Stopped, f.shown(file)+": the loop rejected the tests of "+task+". A commit on top does not change that: "+
		"revert the commits of the task")
	return true
}

// verdict is the file with the last verdict on a task, and the last commit with its tests. The
// commit is empty if the red was valid.
func (f *facts) verdict(task string) (file, tests string) {
	file = f.loopFile("production-line-red/" + filepath.Base(f.feature) + "-" + task)
	text, err := os.ReadFile(file)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			f.keep(err)
		}
		return file, ""
	}
	first, rest, _ := strings.Cut(string(text), "\n")
	if first != f.feature+" "+task+": red is not valid" {
		return file, ""
	}
	for line := range strings.Lines(rest) {
		if sha, ok := strings.CutPrefix(line, "With the tests: "); ok {
			return file, strings.TrimSpace(sha)
		}
	}
	return file, ""
}

// inAttempt says if the loop still goes on from these tests of a T task: judge_earlier_red.
func (f *facts) inAttempt(task, tests string) bool {
	return !strings.HasPrefix(task, "FIX-") && slices.ContainsFunc(f.attempt(task),
		func(commit gitx.Entry) bool { return commit.SHA == tests })
}

// survives says if the loop comes to the same verdict on a session again, also with commits of a
// person on top: judge_red_below. The file with the verdict can also be about an older attempt.
func (f *facts) survives(task, tests string, recorded map[string]string) bool {
	judged, left := f.judged(task, recorded)
	last := slices.IndexFunc(judged, func(commit gitx.Entry) bool { return commit.SHA == tests })
	if last < 0 || len(left) == 0 || !f.ok() {
		return false
	}
	if strings.HasPrefix(task, "FIX-") { // without the box the loop does not judge it
		return hasTask(f.tasksIn(recorded["ended"]), task, isDone)
	}
	return slices.ContainsFunc(judged[:last+1], func(commit gitx.Entry) bool {
		return slices.Contains(left, commit) && f.stray(commit, recorded)
	})
}

// untagged says if a session of stage 2 has a commit that the loop never accepts, whatever its tests
// do. After a kill it can be one of a person.
func (f *facts) untagged(task string, recorded map[string]string) bool {
	if _, unsure := recorded["unsure"]; unsure {
		return false
	}
	_, left := f.judged(task, recorded)
	return slices.ContainsFunc(left, func(commit gitx.Entry) bool { return f.stray(commit, recorded) })
}

// stray says if a commit of a session of stage 2 has not the trailer of the tests.
func (f *facts) stray(commit gitx.Entry, recorded map[string]string) bool {
	tagged := f.own(commit.Commit) && commit.Task == recorded["task"] && commit.Step == "test"
	return recorded["stage"] == Test && !tagged
}

// judged has the commits of a session that ended, after those of the task from earlier sessions, the
// oldest first. The ones in left were not reverted. If there are none, the loop forgets the session.
func (f *facts) judged(task string, recorded map[string]string) (all, left []gitx.Entry) {
	contains, err := f.repository.Contains(recorded["ended"])
	f.keep(err)
	if !contains || !f.ok() {
		return nil, nil // a person took commits away or changed them
	}
	earlier, err := gitx.RecordedAll(f.git.Session, "earlier")
	f.keep(err)
	for _, sha := range earlier { // the loop takes only commits with a trailer of the task
		commit := gitx.Commit{SHA: sha, Feature: filepath.Base(f.feature), Task: task}
		all = append(all, gitx.Entry{Commit: commit})
	}
	since, err := f.repository.Since(recorded["before"])
	f.keep(err)
	onTop, err := f.repository.Since(recorded["ended"])
	f.keep(err)
	for _, commit := range slices.Backward(since) {
		if !slices.Contains(onTop, commit) {
			all = append(all, commit)
		}
	}
	reverted := f.reverted(onTop)
	_, unsure := recorded["unsure"] // after a kill, a commit without a trailer can be one of a person
	own := false
	for _, commit := range all {
		if !reverted(commit.SHA) {
			left = append(left, commit)
			own = own || !unsure || f.own(commit.Commit) && commit.Task == task
		}
	}
	if !own {
		left = nil
	}
	return all, left
}

// loopFile is a file of the loop in the Git directory.
func (f *facts) loopFile(name string) string {
	directory, err := f.repository.Directory()
	f.keep(err)
	return filepath.Join(directory, name)
}

// shown is a path as the messages name it.
func (f *facts) shown(path string) string {
	root, err := filepath.Abs(f.repository.Root)
	f.keep(err)
	return strings.TrimPrefix(path, root+"/")
}

// Waiting is what the sessions of the loop mean for a decision.
type Waiting struct {
	// Reason says which session waits until a person or the loop has looked at what it left, and is empty if none does.
	Reason string
	// Killed are the sessions at which the loop looks only after this decision.
	Killed []Killed
}

// Killed is a session of a loop that was killed.
type Killed struct {
	Session string // its task and its stage
	Before  string // the commit before it
	Note    string // what a person has to know
}

// Waiting says what a decision about this file, from the root of the project, has to wait for. Any commit on top tells the
// loop that somebody has looked at its last session. So spl makes none before that, about no feature and on no branch that has
// the commits of the session. While a loop runs, its session is one of these too.
//
// If the loop was killed, only the loop can look, and for that it can need an approval, also the one of a PROJECT.md that was
// refreshed. Nothing but a decision about that goes before the look.
func (s *Service) Waiting(file string) (Waiting, error) {
	f := &facts{repository: gitx.Repository{Root: s.Root}}
	waiting := f.sessions(file)
	return waiting, f.err
}

func (f *facts) sessions(file string) Waiting {
	states, err := f.repository.SessionFiles()
	f.keep(err)
	branch, _, err := f.repository.Head()
	f.keep(err)
	var found Waiting
	needed, first := false, "" // by one of the killed loops, and what the first one of them waits for
	for _, state := range states {
		if !f.ok() {
			break
		}
		recorded, err := gitx.Recorded(state)
		f.keep(err)
		of, state := &facts{repository: f.repository, feature: recorded["feature"], err: f.err}, f.shown(state)
		reason, later := of.waiting(recorded, branch)
		switch {
		case reason != "":
			f.keep(of.err)
			return Waiting{Reason: state + reason}
		case later:
			needed = needed || of.needs(file)
			if first == "" {
				first = state + interrupted(recorded) + of.beforeTheLook(state, recorded)
			}
			found.Killed = append(found.Killed, Killed{recorded["task"] + " " + recorded["stage"], recorded["before"],
				state + interrupted(recorded) + of.checkedLater(recorded)})
		}
		f.keep(of.err)
	}
	if first != "" && !needed {
		return Waiting{Reason: first}
	}
	return found
}

// beforeTheLook is what a person does first if the loop cannot look at a session that was interrupted.
func (f *facts) beforeTheLook(state string, recorded map[string]string) string {
	if f.isApproved() { // and then only a refresh is missing
		return f.startOnce()
	}
	return f.approveFirst(state, recorded)
}

// needs says if a decision about this file leads to what the loop for the feature asks for and does not have.
func (f *facts) needs(file string) bool {
	return filepath.Base(file) == projectName || !f.isApproved() && (file == f.name(planName) || file == f.name(requirementsName))
}

// waiting says why a commit on this branch has to wait for a look at the session, or that the loop can look only later.
func (f *facts) waiting(recorded map[string]string, branch string) (reason string, later bool) {
	switch {
	case recorded["task"] == "": // the loop has just removed it
	case recorded["ended"] == "":
		switch {
		case recorded["branch"] != branch:
		case f.isApproved() && !f.isOutdated():
			return interrupted(recorded) + f.startOnce(), false
		default:
			return "", true
		}
	case recorded["branch"] != branch && recorded["ended_on"] == branch:
		if f.nobodySince(recorded["ended"]) {
			return beganElsewhere(recorded), false
		}
	case f.waits(recorded):
		return f.notAccepted(recorded), false
	}
	return "", false
}
