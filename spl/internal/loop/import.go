package loop

import (
	"context"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// Imported is what an import found and added.
type Imported struct {
	Branch   string          // empty if HEAD is on none
	Base     string          // the base branch, whose commits do not count
	Sessions int             // those that Git shows, also if the database had them
	Attempts []store.Attempt // those that were added, the oldest first
}

// Import adds the attempts that the commits of a branch show and the database does not have. The feature is its
// directory, relative to the root of the worktree.
func Import(ctx context.Context, root, feature string) (*Imported, error) {
	return &Imported{}, nil
}
