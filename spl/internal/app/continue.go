package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// verificationName is the report of stage 7 in the directory of a feature.
const verificationName = "VERIFICATION.md"

// NextStep is what Continue does next for a feature.
type NextStep struct {
	Status *Status // as it is now
	// Sessions are how the sessions would start that Continue can start now, in their order. There is none if something
	// blocks the next action, and if that is no session of its own.
	Sessions []RoutePreview
	Warnings []string // what a person has to know before that

	directory, feature string // as they were given
	at                 place
}

// ErrMoved says that the project is not as it was when the person said yes.
var ErrMoved = errors.New("the project changed since this was shown")

// IsSession says if a session of an agent does this without a conversation: the loop, or a stage beside it.
func (n *Next) IsSession() bool {
	return !n.IsConversation() && n.Stage != workflow.Nothing && n.Stage != workflow.Decide
}

func inLoop(stage string) bool {
	return slices.Contains([]string{workflow.Test, workflow.Build, workflow.FixExecution}, stage)
}

// PlanNext looks at the next action for a feature, and starts nothing. The feature is as for ReadStatus. It is an error if
// one of the sessions has no route that could start.
func PlanNext(ctx context.Context, directory, feature string) (*NextStep, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	step := &NextStep{directory: directory, feature: feature}
	if step.at, err = headOf(root); err != nil {
		return nil, err
	}
	if step.Status, err = ReadStatus(ctx, directory, feature); err != nil {
		return nil, err
	}
	next := step.Status.Next
	if next == nil || !next.IsSession() || len(next.Blockers) > 0 {
		return step, nil
	}
	if next.Stage == workflow.Discovery {
		if _, err := ReadOnboarding(ctx, directory); err != nil { // nobody could approve what the session writes
			return nil, err
		}
	}
	for _, question := range next.questions(step.Status.Feature) {
		preview, err := PreviewRoute(ctx, directory, question)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", strings.TrimSpace(question.Task+" "+question.Stage), err)
		}
		preview.Session = strings.TrimSpace(question.Task + " " + question.Stage)
		for _, warning := range preview.Warnings {
			step.warns(warning)
		}
		step.Sessions = append(step.Sessions, *preview)
	}
	return step, step.look(ctx, root)
}

// questions are the sessions that one start does. The loop goes on until the task is done.
func (n *Next) questions(feature string) []RouteQuestion {
	if n.Stage == workflow.Discovery {
		feature = "" // it is about the whole project
	}
	found := []RouteQuestion{{Stage: n.Stage, Task: n.Task, Feature: feature}}
	if n.Stage == workflow.Test {
		found = append(found, RouteQuestion{Stage: workflow.Build, Task: n.Task, Feature: feature})
	}
	return found
}

func (s *NextStep) warns(text string) {
	if !slices.Contains(s.Warnings, text) {
		s.Warnings = append(s.Warnings, text)
	}
}

// look finds what a session would go on from and nobody has said yet.
func (s *NextStep) look(ctx context.Context, root string) error {
	unknown, err := nothingUnseen(ctx, root)
	if err != nil {
		return err
	}
	if unknown != "" {
		s.warns(unknown)
	} else if said, err := lastStage(ctx, root, s.at.sha); err != nil {
		s.warns(noLastStage(err))
	} else if said != "" {
		s.warns(said)
	}
	if slices.Contains([]string{workflow.Review, workflow.FixPlanning, workflow.Learn}, s.Status.Next.Stage) {
		if err := takesADecision(gitx.Repository{Root: root}, "", nil, func(string) bool { return false }); err != nil {
			s.warns("You decide about what this session writes, and spl could not commit that now: " + err.Error())
		}
	}
	if err := s.lookAtTheCode(root); err != nil {
		return err
	}
	if s.Status.Feature == "" || s.Status.Next.Stage == workflow.Verification { // that one writes it again
		return nil
	}
	report := s.Status.Feature + "/" + verificationName
	same, err := gitx.Repository{Root: root}.AsCommitted(report)
	if err == nil && !same {
		s.warns(report + " is not as in the last commit. spl commits no report: read it, and commit it yourself")
	}
	return err
}

// lookAtTheCode names what is in no commit, before a session whose report is about a commit.
func (s *NextStep) lookAtTheCode(root string) error {
	if !slices.Contains([]string{workflow.Review, workflow.Verification}, s.Status.Next.Stage) {
		return nil
	}
	files, err := gitx.Repository{Root: root}.Loose()
	report := s.Status.Feature + "/" + verificationName // that has a warning of its own
	files = slices.DeleteFunc(files, func(name string) bool { return name == report })
	if err != nil || len(files) == 0 {
		return err
	}
	s.warns("The report will be about the last commit, and these changes are not committed: " + workflow.Few(files))
	return nil
}

func noLastStage(err error) string {
	return "spl cannot say how the last session ended: " + err.Error()
}

// lastStage says what a person has to know of the last session, if that was a stage or a turn and spl did not accept it. The
// loop looks at its own. A commit after it says that somebody has seen it. If spl was killed, nobody knows more.
func lastStage(ctx context.Context, root, head string) (string, error) {
	db, err := openRecorded(ctx, root)
	if db == nil || err != nil {
		return "", err
	}
	defer db.Close()
	runs, err := db.Runs(ctx)
	if err != nil {
		return "", err
	}
	runs = slices.DeleteFunc(runs, func(run store.Run) bool { return run.Kind == store.Import || run.Worktree != root })
	if len(runs) == 0 || runs[len(runs)-1].Kind != store.Stage {
		return "", nil
	}
	attempts, err := db.Attempts(ctx, runs[len(runs)-1].ID)
	if err != nil || len(attempts) == 0 {
		return "", err
	}
	last := attempts[len(attempts)-1]
	switch {
	case last.Outcome == nil:
		return "The last session, " + last.Stage + ", has no end: spl was stopped while it ran, so nobody checked what it left. " +
			"Look at git status and git log first", nil
	case *last.Outcome != store.Accepted && last.AfterSHA != nil && *last.AfterSHA == head:
		reason := ""
		if last.Reason != nil {
			reason = ": " + *last.Reason
		}
		return "The last session, " + last.Stage + ", was not accepted" + reason, nil
	}
	return "", nil
}

// Start starts what was planned: one task in the loop, or one stage. Only a person at a terminal can do that. It is
// ErrMoved if the next step is not the one of the plan any more, so nobody gets a session that they have not seen. spl is
// the path of a program that does RunSession. The context is only for the start.
func (s *NextStep) Start(ctx context.Context, spl string) (*Session, error) {
	if err := MayDecide(); err != nil {
		return nil, err
	}
	next := s.Status.Next
	if next == nil || !next.IsSession() {
		return nil, errors.New("the next step is no session")
	}
	if len(next.Blockers) > 0 {
		var reasons []string
		for _, blocker := range next.Blockers {
			reasons = append(reasons, blocker.Reason)
		}
		return nil, fmt.Errorf("%s cannot start: %s", next.Stage, strings.Join(reasons, "; "))
	}
	now, err := PlanNext(ctx, s.directory, s.feature)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(now, s) {
		return nil, ErrMoved
	}
	if inLoop(next.Stage) {
		return startLoop(ctx, s.directory, []string{s.Status.Feature, "1"}, spl, nil, nil, nil)
	}
	return StartStage(ctx, s.directory, StageStart{RouteQuestion: next.questions(s.Status.Feature)[0], Spl: spl})
}
