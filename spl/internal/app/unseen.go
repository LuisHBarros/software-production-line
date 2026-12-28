package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// unseenKind is the kind of the blocker for a commit of a session that a person has not looked at.
const unseenKind = "unseen"

const lookAtIt = "Look at that and take back what is wrong. A commit on top says that you have seen it"

// place is where HEAD is.
type place struct{ branch, sha string }

func headOf(root string) (place, error) {
	branch, sha, err := gitx.Repository{Root: root}.Head()
	return place{branch, sha}, err
}

// unseen says if a turn of a conversation about the feature left the last commit of the branch. No turn may commit, so what
// that commit says is not what a person decided. The database knows it, also after a new start of spl.
func unseen(ctx context.Context, root, feature string) (bool, error) {
	directory, err := store.Directory(root)
	if err != nil {
		return false, err
	}
	// Whoever only reads must not make a database.
	if _, err := os.Stat(filepath.Join(directory, "spl.db")); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	now, err := headOf(root)
	if err != nil {
		return false, err
	}
	db, err := store.Open(ctx, root)
	if err != nil {
		return false, err
	}
	defer db.Close()
	runs, err := db.Runs(ctx)
	if err != nil {
		return false, err
	}
	last := slices.IndexFunc(runs, func(run store.Run) bool {
		return run.Kind == store.Stage && run.Feature == feature && run.EndSHA != nil && *run.EndSHA != run.StartSHA &&
			now == place{run.Branch, *run.EndSHA}
	})
	if last < 0 {
		return false, nil
	}
	attempts, err := db.Attempts(ctx, runs[last].ID)
	return slices.ContainsFunc(attempts, func(one store.Attempt) bool {
		return one.Stage == workflow.Requirements || one.Stage == workflow.Plan
	}), err
}
