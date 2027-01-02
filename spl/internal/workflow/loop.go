package workflow

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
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
		if !loop {
			add(Stopped, file+interrupted(recorded))
		}
	case recorded["branch"] != f.git.Branch:
		add(Stopped, file+beganElsewhere(recorded))
	case f.rejected(task, recorded, add):
	case f.untagged(task, recorded):
		add(Stopped, file+": the loop does not accept the tests of "+task+", because a commit of its session does "+
			`not have the trailer "`+task+` test". A commit on top does not change that: revert the commits of the task`)
	case f.waits(recorded):
		add(Stopped, file+notAccepted(recorded))
	}
}

func interrupted(recorded map[string]string) string {
	return ": " + recorded["task"] + " " + recorded["stage"] + " was interrupted, and nobody checked it. Start the loop once before you commit"
}

func beganElsewhere(recorded map[string]string) string {
	return ": the session of " + recorded["task"] + " " + recorded["stage"] + " began on the branch " + recorded["branch"] + ". Go back to it"
}

func notAccepted(recorded map[string]string) string {
	return ": the loop stopped at " + recorded["task"] + " " + recorded["stage"] + " and did not accept it. " +
		"Look at what the session did, then start the loop again or commit on top"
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
	contains, err := f.repository.Contains(ended)
	f.keep(err)
	if !contains || !f.ok() {
		return false // a person took commits away or changed them
	}
	since, err := f.repository.Since(ended)
	f.keep(err)
	for _, commit := range since {
		if commit.Trailer == "" || f.own(commit.Commit) {
			return false
		}
	}
	return true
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

// Waiting says which session of the loop waits until a person has looked at what it left, and is empty if none does. Any
// commit on top tells the loop that somebody has. So spl makes none before that, about no feature and on no branch that has
// the commits of the session. While a loop runs, its session is one of these too.
func (s *Service) Waiting() (string, error) {
	f := &facts{repository: gitx.Repository{Root: s.Root}}
	files, err := f.repository.SessionFiles()
	f.keep(err)
	branch, _, err := f.repository.Head()
	f.keep(err)
	for _, file := range files {
		if !f.ok() {
			break
		}
		recorded, err := gitx.Recorded(file)
		f.keep(err)
		f.feature = recorded["feature"]
		if reason := f.waiting(recorded, branch); reason != "" {
			return f.shown(file) + reason, f.err
		}
	}
	return "", f.err
}

// waiting says why a commit on this branch has to wait for a look at the session, or is empty.
func (f *facts) waiting(recorded map[string]string, branch string) string {
	switch {
	case recorded["task"] == "": // the loop has just removed it
	case recorded["ended"] == "":
		if recorded["branch"] == branch {
			return interrupted(recorded)
		}
	case recorded["branch"] != branch && recorded["ended_on"] == branch:
		if f.nobodySince(recorded["ended"]) {
			return beganElsewhere(recorded)
		}
	case f.waits(recorded):
		return notAccepted(recorded)
	}
	return ""
}
