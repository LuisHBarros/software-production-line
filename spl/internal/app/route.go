package app

import (
	"context"
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/route"
)

// Route is a tool with its model and effort, and the rules that chose them. See route.Route.
type Route = route.Route

// RouteQuestion is a session that has not started, and what a person says for it on the command line.
type RouteQuestion struct {
	Stage   string
	Task    string   // empty if the stage has none
	Feature string   // its directory, or empty if the branch says which one
	Agent   string   // after --agent, or empty
	Args    []string // after --
}

// RoutePreview is how a session would start.
type RoutePreview struct {
	Candidates []Route  // the first one runs, and the others are the fallbacks in their order
	Command    string   // what the adapter of the first one would run, without secrets, and empty if it cannot say it
	Warnings   []string // about the files with the rules
}

// PreviewRoute says how a session of the project that has this directory would start, and starts nothing.
func PreviewRoute(ctx context.Context, directory string, question RouteQuestion) (*RoutePreview, error) {
	return nil, errors.New("not implemented")
}
