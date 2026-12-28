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

const lookAtIt = "Look at that and take back what is wrong. A commit on top says that you have seen it, " +
	"also an empty one: git commit --allow-empty"

var errUnseen = errors.New("the last commit is of a session about the requirements or the plan, which may not commit. " + lookAtIt)

// place is where HEAD is.
type place struct{ branch, sha string }

func headOf(root string) (place, error) {
	branch, sha, err := gitx.Repository{Root: root}.Head()
	return place{branch, sha}, err
}

// unseen says if a turn of a conversation left the last commit. No turn may commit, so what that commit says is not what a
// person decided, on any branch and about any feature. The database knows it, also after a new start of spl, unless spl was
// killed during that turn.
func unseen(ctx context.Context, root string) (bool, error) {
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
		return run.Kind == store.Stage && run.EndSHA != nil && *run.EndSHA != run.StartSHA && *run.EndSHA == now.sha
	})
	if last < 0 {
		return false, nil
	}
	attempts, err := db.Attempts(ctx, runs[last].ID)
	return slices.ContainsFunc(attempts, func(one store.Attempt) bool {
		return one.Stage == workflow.Requirements || one.Stage == workflow.Plan
	}), err
}

// nothingUnseen is errUnseen while nobody has looked at such a commit. Whatever goes on from the last commit asks it first.
// Without the database nobody knows, and unknown says why.
func nothingUnseen(ctx context.Context, root string) (unknown string, err error) {
	left, err := unseen(ctx, root)
	if err != nil {
		return "spl cannot say if an earlier session made a commit: " + err.Error(), nil
	}
	if left {
		return "", errUnseen
	}
	return "", nil
}
