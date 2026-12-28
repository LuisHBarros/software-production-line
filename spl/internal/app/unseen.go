package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	// unseenKind is the kind of the blocker for a commit of a session that a person has not looked at.
	unseenKind = "unseen"
	// movedKind is the kind of the event of a turn that moved HEAD, which it may not do.
	movedKind = "moved"

	lookAtIt = "Look at that and take back what is wrong. " + seenIt
	seenIt   = "A commit on top says that you have seen it, also an empty one: git commit --allow-empty"
)

// place is where HEAD is.
type place struct{ branch, sha string }

func headOf(root string) (place, error) {
	branch, sha, err := gitx.Repository{Root: root}.Head()
	return place{branch, sha}, err
}

// moved is what one turn of a conversation did with HEAD.
type moved struct {
	start   string   // where it was before
	commits []string // that the turn made, wherever they are now
	end     string   // where the turn left it
}

func movedIn(left *workflow.Left) moved { return moved{left.Start, left.Made, left.Head} }

// isNothing says if HEAD stayed where it was. Of a stage that is no turn nobody asks it.
func (m moved) isNothing() bool { return m.start == "" || len(m.commits) == 0 && m.end == m.start }

// text is what the event says. movedBy reads it.
func (m moved) text() string {
	return "from " + strings.Join(slices.Concat([]string{m.start}, m.commits, []string{m.end}), " to ")
}

var aCommit = regexp.MustCompile(`\b[0-9a-f]{40,64}\b`)

func movedBy(text string) moved {
	if all := aCommit.FindAllString(text, -1); len(all) > 1 {
		return moved{all[0], all[1 : len(all)-1], all[len(all)-1]}
	}
	return moved{}
}

// recordedTurns has the turns that moved HEAD, as the database knows them, also those before a new start of spl. If spl was killed
// during a turn, nobody has written it down.
func recordedTurns(ctx context.Context, root string) ([]moved, error) {
	directory, err := store.Directory(root)
	if err != nil {
		return nil, err
	}
	// Whoever only reads must not make a database.
	if _, err := os.Stat(filepath.Join(directory, "spl.db")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	db, err := store.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	events, err := db.EventsOf(ctx, movedKind)
	var turns []moved
	for _, event := range events {
		turns = append(turns, movedBy(event.Text))
	}
	return turns, err
}

// errUnseen says that nobody has looked at the last commit yet.
var errUnseen = errors.New("a session about the requirements or the plan")

// lastUnseen is errUnseen if one of these turns made the last commit, or left HEAD there. What such a commit says is not
// what a person decided, on any branch and about any feature, and also if HEAD went back to it or Git has put it somewhere
// else. The commit of a person on top says that they have seen it.
func lastUnseen(root string, turns []moved) error {
	if len(turns) == 0 {
		return nil
	}
	now, err := headOf(root)
	if err != nil {
		return err
	}
	var all []string
	for _, turn := range slices.Backward(turns) {
		if slices.Contains(turn.commits, now.sha) {
			return fmt.Errorf("the last commit (%.7s) is of %w, which may not commit. Look at all that came with it: git diff %.7[3]s HEAD. "+
				"To take it back and keep the files: git reset %.7[3]s. %[4]s", now.sha, errUnseen, turn.start, seenIt)
		}
		all = append(all, turn.commits...)
	}
	if copied, err := (gitx.Repository{Root: root}).IsCopy(all); err != nil || copied {
		return cmp.Or(err, fmt.Errorf("the last commit (%.7s) is a copy of one of %w, which may not commit. %s", now.sha, errUnseen, lookAtIt))
	}
	for _, turn := range slices.Backward(turns) {
		if turn.end == now.sha && turn.end != turn.start {
			return fmt.Errorf("%w left HEAD at the last commit (%.7s), which it may not do. It was at %.7s before. %s", errUnseen, now.sha, turn.start, seenIt)
		}
	}
	return nil
}

// nothingUnseen is errUnseen while nobody has looked at the last commit. Whatever goes on from it asks this first. Without
// the database nobody knows, and unknown says why.
func nothingUnseen(ctx context.Context, root string) (unknown string, err error) {
	turns, err := recordedTurns(ctx, root)
	if err == nil {
		err = lastUnseen(root, turns)
	}
	if err != nil && !errors.Is(err, errUnseen) {
		return cannotSay(err), nil
	}
	return "", err
}

func cannotSay(err error) string {
	return "spl cannot say if an earlier session made a commit: " + err.Error()
}
