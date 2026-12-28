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
	// movedKind is the kind of the event of a session that moved HEAD and that spl did not accept.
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

// moved is what one session did with HEAD that spl did not accept.
type moved struct {
	start   string   // where it was before
	commits []string // that the session made, wherever they are now
	end     string   // where the session left it
}

func movedIn(left *workflow.Left) moved { return moved{left.Start, left.Made, left.Head} }

// isNothing says if HEAD stayed where it was.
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

// openRecorded opens the database, or is nil if there is none: whoever only reads must not make one.
func openRecorded(ctx context.Context, root string) (*store.Store, error) {
	directory, err := store.Directory(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(directory, "spl.db")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return store.Open(ctx, root)
}

// recordedMoves has the sessions that moved HEAD, as the database knows them, also those before a new start of spl. If
// spl was killed during a session, nobody has written it down.
func recordedMoves(ctx context.Context, root string) ([]moved, error) {
	db, err := openRecorded(ctx, root)
	if db == nil || err != nil {
		return nil, err
	}
	defer db.Close()
	events, err := db.EventsOf(ctx, movedKind)
	var all []moved
	for _, event := range events {
		all = append(all, movedBy(event.Text))
	}
	return all, err
}

// errUnseen says that nobody has looked at the last commit yet.
var errUnseen = errors.New("a session of an agent")

// lastUnseen is errUnseen if one of these sessions made the last commit, or left HEAD there. What such a commit says is not
// what a person decided, on any branch and about any feature, and also if HEAD went back to it or Git has put it somewhere
// else. The commit of a person on top says that they have seen it.
func lastUnseen(root string, moves []moved) error {
	if len(moves) == 0 {
		return nil
	}
	now, err := headOf(root)
	if err != nil {
		return err
	}
	var all []string
	for _, one := range slices.Backward(moves) {
		if slices.Contains(one.commits, now.sha) {
			return fmt.Errorf("the last commit (%.7s) is of %w, and spl did not accept that one. Look at all that came with it: git diff %.7[3]s HEAD. "+
				"To take it back and keep the files: git reset %.7[3]s. %[4]s", now.sha, errUnseen, one.start, seenIt)
		}
		all = append(all, one.commits...)
	}
	if copied, err := (gitx.Repository{Root: root}).IsCopy(all); err != nil || copied {
		return cmp.Or(err, fmt.Errorf("the last commit (%.7s) is a copy of a commit of %w, and spl did not accept that one. %s", now.sha, errUnseen, lookAtIt))
	}
	for _, one := range slices.Backward(moves) {
		if one.end == now.sha && one.end != one.start {
			return fmt.Errorf("%w left HEAD at the last commit (%.7s), and spl did not accept it. It was at %.7s before. %s", errUnseen, now.sha, one.start, seenIt)
		}
	}
	return nil
}

// nothingUnseen is errUnseen while nobody has looked at the last commit. Whatever goes on from it asks this first. Without
// the database nobody knows, and unknown says why.
func nothingUnseen(ctx context.Context, root string) (unknown string, err error) {
	moves, err := recordedMoves(ctx, root)
	if err == nil {
		err = lastUnseen(root, moves)
	}
	if err != nil && !errors.Is(err, errUnseen) {
		return cannotSay(err), nil
	}
	return "", err
}

func cannotSay(err error) string {
	return "spl cannot say if an earlier session made a commit: " + err.Error()
}
