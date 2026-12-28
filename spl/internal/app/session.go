package app

import (
	"context"
	"errors"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
)

// SessionStart is a session outside the loop that a person starts: a stage, or the first turn of a conversation.
type SessionStart struct {
	RouteQuestion
	Message      string // the text of the session
	Conversation bool   // it ends with each answer of the agent, and AnswerSession goes on with it
	Resume       string // the ID of a conversation that it goes on with, or empty
	Spl          string // the path of a program that does RunSession, which an adapter starts

	talks bool // it is a conversation in whichever way the adapter has: turn by turn, or on the screen of the agent
}

// StartSession starts a session in the project that has this directory, with the route that PreviewRoute shows. It is an
// error if an adapter of the route does not support what it asks for, and while the worktree has another session.
func StartSession(ctx context.Context, directory string, start SessionStart) (*session.Session, error) {
	secrets := redact.New(os.Environ())
	stage, _, err := stageOf(ctx, directory, start, secrets)
	if err != nil {
		return nil, errors.New(secrets.Text(err.Error()))
	}
	return sessions.Start(stage)
}

// AnswerSession starts the next turn of a conversation with what the person wrote. It has the route of the last turn.
func AnswerSession(last *session.Session, message string) (*session.Session, error) {
	return sessions.Answer(last, message)
}

// stageOf is the session with its route.
func stageOf(ctx context.Context, directory string, start SessionStart, secrets *redact.Secrets) (stage session.Stage, first Route, err error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return stage, first, err
	}
	framework, err := FrameworkDir()
	if err != nil {
		return stage, first, err
	}
	if start.Agent == "" { // otherwise no rule counts
		if err := committedRules(root); err != nil {
			return stage, first, err
		}
	}
	preview, err := resolve(root, start.RouteQuestion)
	if err != nil {
		return stage, first, err
	}
	first = preview.Candidates[0]
	about := dryRun{framework: framework, directory: directory, root: root, question: start.RouteQuestion, secrets: secrets,
		resume: start.Resume}
	if start.Conversation {
		about.mode = turnByTurn
	}
	if start.talks {
		if about.mode, err = about.talks(ctx, first); err != nil {
			return stage, first, err
		}
	}
	if _, err := about.all(ctx, preview.Candidates); err != nil {
		return stage, first, err
	}
	stage = session.Stage{Root: root, Stage: start.Stage, Task: start.Task, Message: start.Message, Model: first.Model,
		Effort: first.Effort, Args: start.Args, Conversation: about.mode == turnByTurn, Screen: about.mode == onScreen,
		Resume: start.Resume, Spl: start.Spl}
	if stage.Commands, err = allowedCommands(framework, root, start.Stage); err != nil {
		return stage, first, err
	}
	stage.Adapter, err = about.adapter(first)
	return stage, first, err
}
