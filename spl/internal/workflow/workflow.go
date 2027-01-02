// Package workflow works out what comes next for a feature, and what stops it. It decides from Git
// and the files of the project alone, and changes nothing.
package workflow

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// The stages that Next answers with, apart from the ones that have a number in the README.
const (
	Discovery = "project-discovery" // the skill that writes PROJECT.md
	Decide    = "decide"            // a person has to approve or decide something
	Nothing   = ""                  // nothing is left
)

// The numbered stages.
const (
	Requirements  = "0-requirements"
	Plan          = "1-plan"
	Test          = "2-test"
	Build         = "3-build"
	Review        = "4-review"
	FixPlanning   = "5-fix-planning"
	FixExecution  = "6-fix-execution"
	Verification  = "7-verification"
	Learn         = "8-learn"
	ApplyLearning = "9-apply-learnings"
)

// Service answers for one worktree.
type Service struct {
	Root string // the root of the worktree
}

// NextAction is what comes next.
type NextAction struct {
	Stage    string    // one of the constants above
	Task     string    // T03 or FIX-001, and empty if the stage has no task
	Reason   string    // why this is next: "<file>:<line>: <text>", without the line if the file is missing
	Blockers []Blocker // what stops it, in the order in which the loop would find it
	// What a person decides, as in artifacts.Decision, if Stage is Decide. For fix tasks, which only a commit approves, it
	// is TASKS.md with the first of them.
	File, Of string
}

// Blocker is something that stops the next action, and only that one. A changed file, for example,
// stops the loop, but not a review.
type Blocker struct {
	Kind   BlockerKind
	Reason string // like the one of NextAction
}

// BlockerKind says what has to change before the next action.
type BlockerKind string

// The kinds of blockers.
const (
	Locked      BlockerKind = "locked"      // a loop is running
	Detached    BlockerKind = "detached"    // HEAD is on no branch
	Uncommitted BlockerKind = "uncommitted" // an artifact is not in Git, or not as there
	Decided     BlockerKind = "decided"     // the stage would write over decisions
	Protected   BlockerKind = "protected"   // the base branch or a protected one
	Changed     BlockerKind = "changed"     // tracked files have changes
	Sources     BlockerKind = "sources"     // PROJECT.md describes an older project
	Stopped     BlockerKind = "stopped"     // the loop waits for a person
	Dependency  BlockerKind = "dependency"  // the task needs another one that is open
	Finding     BlockerKind = "finding"     // the fix is for a finding that is not approved
)

// Next is the next action for a feature. The feature is its directory, relative to the root.
//
// It runs no check and no test, so it cannot tell that the loop will stop because one fails.
// Without an approved PROJECT.md it looks only for a session that a person or the loop has to look at first, because its
// settings name the branches.
func (s *Service) Next(ctx context.Context, feature string) (NextAction, error) {
	found, err := project.Find(s.Root)
	if err != nil {
		return NextAction{Stage: Discovery, Reason: err.Error()}, ctx.Err()
	}
	f, err := s.facts(found)
	if err != nil {
		return NextAction{}, err
	}
	if status := f.setting(theStatus); status.Text != approved {
		f.keep(ctx.Err())
		next, _ := decide(status.Source, theStatus, notApproved(status))
		next.Blockers = f.blockedProject(next)
		if f.err != nil {
			return NextAction{}, f.err
		}
		return next, nil
	}
	f.keep(ctx.Err())
	f.read(feature)
	f.keep(ctx.Err())
	next := f.next()
	f.keep(ctx.Err())
	next.Blockers = f.blockers(next)
	if f.err != nil {
		return NextAction{}, f.err
	}
	return next, nil
}

// The statuses and decisions of a person.
const (
	approved = "APPROVED"
	rejected = "REJECTED"
	deferred = "DEFERRED"
	enforced = "ENFORCED" // of an approved learning, by stage 9
)

// theStatus is what a person decides about a whole file.
const theStatus = "Status"

// facts is what the rules decide from. It keeps the first error, and asks nothing more after it.
type facts struct {
	err        error
	repository gitx.Repository

	projectFile string // PROJECT.md, as the messages name it
	project     string // its text

	feature   string // its directory, relative to the root
	learnings string // the file with the learnings
	base      string // the base branch
	git       *gitx.State
	*artifacts.Feature
}

func (s *Service) facts(found *project.Project) (*facts, error) {
	file, text, err := found.Text()
	return &facts{repository: gitx.Repository{Root: s.Root}, projectFile: file, project: text}, err
}

func (f *facts) ok() bool { return f.err == nil }

func (f *facts) keep(err error) {
	if f.err == nil {
		f.err = err
	}
}

// setting is a line of PROJECT.md. Without it the text is empty.
func (f *facts) setting(key string) artifacts.Value {
	text, line := project.SettingIn(f.project, key)
	return artifacts.Value{Source: artifacts.Source{File: f.projectFile, Line: max(line, 1)}, Text: text}
}

// required is a setting that the scripts need too.
func (f *facts) required(key string) artifacts.Value {
	value := f.setting(key)
	if value.Text == "" {
		f.keep(fmt.Errorf("%s: the setting %s is missing", f.projectFile, key))
	}
	return value
}

func (f *facts) read(feature string) {
	root, err := filepath.Abs(f.repository.Root)
	f.keep(err)
	f.feature = strings.TrimPrefix(filepath.Clean(feature), root+"/")
	f.learnings = f.required("Learnings").Text
	f.base = f.required("Base branch").Text
	if f.ok() {
		f.Feature, err = artifacts.Read(root, f.feature, f.learnings)
		f.keep(err)
	}
	if f.ok() {
		f.git, err = gitx.Read(root, f.base, f.feature)
		f.keep(err)
	}
}

// name is the path of a file of the feature.
func (f *facts) name(file string) string { return f.feature + "/" + file }

// tasksIn has the tasks of the feature in a commit, and none if it does not have the file.
func (f *facts) tasksIn(commit string) []artifacts.Task {
	if !f.ok() {
		return nil
	}
	file := f.name("TASKS.md")
	text, _, err := f.repository.File(commit, file)
	f.keep(err)
	return artifacts.TasksIn(file, text)
}

func at(source artifacts.Source, format string, args ...any) string {
	return fmt.Sprintf("%s:%d: ", source.File, source.Line) + fmt.Sprintf(format, args...)
}

func notApproved(status artifacts.Value) string {
	return at(status.Source, "the Status is %s, not APPROVED", orMissing(status.Text))
}

func isRejected(status artifacts.Value) string {
	return at(status.Source, "the Status is %s", status.Text)
}

func orMissing(text string) string {
	if text == "" {
		return "missing"
	}
	return text
}
