package app

import (
	"context"
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/session"
)

// StageStart is a stage that a person starts without the loop: 4, 5, 7, 8, 9 or project-discovery. It has no task.
type StageStart struct {
	RouteQuestion
	Spl string // the path of a program that does RunSession, which an adapter starts
}

// StartStage starts one of these stages in a fresh session.
func StartStage(ctx context.Context, directory string, start StageStart) (*session.Session, error) {
	return nil, errors.ErrUnsupported
}
