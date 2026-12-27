package route

import (
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// Discovery is the one session without a number. No rule can name it, so it has only the user default.
const Discovery = "project-discovery"

// Session is what a route is for.
type Session struct {
	Stage string           // one of Stages, or Discovery
	Task  string           // T03 or FIX-001, and empty if the stage has no task
	Tasks []artifacts.Task // all of the feature
}

// Resolve has the candidates for a session in their order. The first one runs. There is none if no rule applies.
func Resolve(session Session, run RunFile, user UserConfig) ([]Route, error) {
	return nil, errors.New("not implemented")
}
