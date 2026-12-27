package app

import (
	"context"
	"errors"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/session"
)

var errTodo = errors.New("nothing starts a session yet")

// SessionStart is a session outside the loop that a person starts. The functions are empty so far.
type SessionStart struct {
	RouteQuestion
	Message      string
	Conversation bool
	Resume, Spl  string
}

func StartSession(context.Context, string, SessionStart) (*session.Session, error) {
	return nil, errTodo
}
func AnswerSession(*session.Session, string) (*session.Session, error) { return nil, errTodo }
func StartLoop(string, []string, string, *os.File, *os.File, *os.File) (*session.Session, error) {
	return nil, errTodo
}
