package loop

import (
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// refused is the result of a loop that did not start because another one runs in the worktree.
const refused = name

// restartOf is the failed run that this one starts again, or nil.
func restartOf(store.Run, []store.Run) *store.Run { return nil }

// places are where the project keeps the decisions of a person.
type places struct{ files []string }

func placesOf(string, string) *places { return &places{} }

// earlier is what is known when a run starts.
type earlier struct {
	run   store.Run
	runs  []store.Run
	known []store.Intervention
	left  map[string]string
	hide  func(string) string
}

// inCommits finds what persons did in the commits before a run.
func (p places) inCommits(earlier) ([]store.Intervention, error) {
	return nil, errors.New("not implemented")
}
