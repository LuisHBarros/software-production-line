package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

type (
	// Attempt is an attempt behind the figures. See metrics.Attempt.
	Attempt = metrics.Attempt
	// Event is something that a run said or did. See store.Event.
	Event = store.Event
	// Intervention is something that a person did, or seems to have done. See store.Intervention.
	Intervention = store.Intervention
)

// Record is the evidence of an attempt: what the database, its log and Git have about it.
type Record struct {
	Events  []Event  // in the order in which they came
	Verdict *Verdict // nil if the loop did not judge its tests
	Log     Log
	// The commits before and after its session. One that is not known, or that Git no longer has, has a Problem.
	Before, After Point
}

// Verdict says if the tests of an attempt failed as they should before the code was there.
type Verdict struct {
	Valid    bool
	Reasons  []string // why it is not valid
	Evidence []string // the lines that the loop wrote for a person, ready to be shown
}

// Log is what a session and its checks printed.
type Log struct {
	Path    string   // of the file, from the root if it is there, and empty if the attempt has none
	Lines   []string // ready to be shown
	LeftOut int64    // the bytes before the first of the lines
	Problem string   // why it cannot be read, and empty if it can
}

// longestLog is how much of a log is read. It can have a hundred megabytes, and its end says how it went.
const longestLog = 1 << 20

// ReadAttempt has the evidence of an attempt that ReadMetrics found in the project that has this directory.
func ReadAttempt(ctx context.Context, directory string, attempt Attempt) (*Record, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	record := &Record{}
	if record.Before, err = pointAt(root, "Before", &attempt.BeforeSHA); err != nil {
		return nil, err
	}
	if record.After, err = pointAt(root, "After", attempt.AfterSHA); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := record.readRows(ctx, db, attempt); err != nil {
		return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
	}
	record.Log = readLog(filepath.Dir(db.Path()), attempt.LogPath)
	if path, err := filepath.Rel(root, record.Log.Path); err == nil && filepath.IsLocal(path) {
		record.Log.Path = path
	}
	return record, nil
}

func (r *Record) readRows(ctx context.Context, db *store.Store, attempt Attempt) error {
	events, err := db.Events(ctx, attempt.RunID)
	if err != nil {
		return err
	}
	r.Events = slices.DeleteFunc(events, func(one Event) bool { return one.AttemptID == nil || *one.AttemptID != attempt.ID })
	verdict, err := db.RedVerdict(ctx, attempt.ID)
	if err != nil || verdict == nil {
		return err
	}
	r.Verdict = &Verdict{Valid: verdict.Valid, Evidence: linesOf(verdict.Evidence)}
	if verdict.Reasons != nil {
		r.Verdict.Reasons = linesOf(*verdict.Reasons)
	}
	return nil
}

// pointAt is a commit that the database names. A rebase can have removed it.
func pointAt(root, label string, sha *string) (Point, error) {
	if sha == nil || *sha == "" {
		return Point{Label: label, Problem: "nobody knows the commit"}, nil
	}
	point := Point{Name: *sha, Label: label, SHA: *sha}
	exists, err := gitx.Repository{Root: root}.Exists(*sha)
	if !exists {
		point.Problem = fmt.Sprintf("Git no longer has the commit %.10s", *sha)
	}
	return point, err
}

// readLog reads the end of a log. Its name is relative to the directory of the database, and cannot lead out of it.
func readLog(directory string, name *string) Log {
	if name == nil {
		return Log{}
	}
	log := Log{Path: filepath.Join(directory, *name)}
	file, err := os.OpenInRoot(directory, *name)
	if err != nil {
		log.Problem = err.Error()
		if errors.Is(err, fs.ErrNotExist) {
			log.Problem = "the file is gone"
		}
		return log
	}
	defer file.Close()
	text, leftOut, err := endOf(file)
	if err != nil {
		log.Problem = err.Error()
		return log
	}
	log.Lines, log.LeftOut = linesOf(text), leftOut
	return log
}

// endOf has the last lines of a file, and how many bytes come before them.
func endOf(file *os.File) (text string, leftOut int64, err error) {
	info, err := file.Stat()
	if err != nil {
		return "", 0, err
	}
	leftOut = max(info.Size()-longestLog, 0)
	bytes, err := io.ReadAll(io.NewSectionReader(file, leftOut, longestLog))
	text = string(bytes)
	if leftOut > 0 {
		// The first line is cut, unless it is all that there is.
		if cut, rest, ok := strings.Cut(text, "\n"); ok && rest != "" {
			text, leftOut = rest, leftOut+int64(len(cut))+1
		}
	}
	return text, leftOut, err
}

// colors are what programs print to change the color of a text.
var colors = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// linesOf breaks a text that a program printed into lines that can be shown.
func linesOf(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(colors.ReplaceAllString(text, ""), "\n")
	for i, line := range lines {
		lines[i] = plain(strings.TrimSuffix(line, "\r"))
	}
	return lines
}

// Outcome says how an attempt ended, and "unknown" if it still runs or nobody saw its end.
func Outcome(attempt Attempt) string {
	if attempt.Outcome == nil {
		return "unknown"
	}
	switch *attempt.Outcome {
	case store.RedValid:
		return "expected Red"
	case store.RedRejected:
		return "rejected Red"
	case store.TimedOut:
		return "timed out"
	}
	return string(*attempt.Outcome) // accepted, failed or cancelled
}
