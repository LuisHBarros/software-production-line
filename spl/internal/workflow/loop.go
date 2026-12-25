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
	task, stage, ended := recorded["task"], recorded["stage"], recorded["ended"]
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
			add(Stopped, file+": "+task+" "+stage+" was interrupted, and nobody checked it. "+
				"Start the loop once before you commit")
		}
	case recorded["branch"] != f.git.Branch:
		add(Stopped, file+": the session of "+task+" "+stage+" began on the branch "+recorded["branch"]+
			". Go back to it")
	case f.rejected(task, recorded, add):
	case f.waits(recorded):
		add(Stopped, file+": the loop stopped at "+task+" "+stage+" and did not accept it. "+
			"Look at what the session did, then start the loop again or commit on top")
	}
}

// waits says if nobody has looked at a session that ended: person_committed_since.
func (f *facts) waits(recorded map[string]string) bool {
	// The loop forgets the settings if the session left nothing behind that is not committed.
	_, left := recorded["settings"]
	if recorded["before"] == recorded["ended"] && !left {
		return false
	}
	ended := recorded["ended"]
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
	if tests == "" || !f.inAttempt(task, tests) && !f.survives(task, recorded) {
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

// survives says if the loop judges a session again that has commits of a person on top:
// judge_red_below. Of a T task it only judges one with a commit that has not the trailer of the
// tests, because all others are in the attempt.
func (f *facts) survives(task string, recorded map[string]string) bool {
	ended := recorded["ended"]
	if ended == "" || !f.ok() {
		return false
	}
	contains, err := f.repository.Contains(ended)
	f.keep(err)
	if !contains || !f.ok() {
		return false // a person took commits away or changed them
	}
	since, err := f.repository.Since(recorded["before"])
	f.keep(err)
	onTop, err := f.repository.Since(ended)
	f.keep(err)
	reverted := f.reverted(onTop)
	return slices.ContainsFunc(since, func(commit gitx.Entry) bool {
		tagged := f.own(commit.Commit) && commit.Task == task && commit.Step == "test"
		return !slices.Contains(onTop, commit) && !reverted(commit.SHA) &&
			(strings.HasPrefix(task, "FIX-") || !tagged)
	})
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
