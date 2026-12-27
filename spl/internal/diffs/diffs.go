package diffs

import (
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

// File is a file that differs between two points. One that became a link, or the other way round, is
// there twice: deleted and added.
type File struct {
	Change Change
	Old    string // its path from the root, and empty if it was added
	New    string // and empty if it was deleted
	// The modes of Git, such as 100755 for a program, 120000 for a link and 160000 for a submodule. Both
	// are empty if the file was only renamed, or if only files in a submodule changed.
	OldMode, NewMode string
	Binary           bool   // Git does not show its lines
	Hunks            []Hunk // none if only the name or the mode changed, or if the file is empty or binary
}

// Change is what happened to a file.
type Change string

// The changes. A renamed file can have other changes too.
const (
	Added    Change = "added"
	Deleted  Change = "deleted"
	Modified Change = "modified"
	Renamed  Change = "renamed"
	// Unchanged is only for a file that CompareAt adds.
	Unchanged Change = "unchanged"
)

// Hunk is a part of a file with changes, and the lines around them.
type Hunk struct {
	OldStart, OldLines int // the first line is 1. Without lines it is the one before the hunk
	NewStart, NewLines int
	Section            string // the line above that Git shows as the title, such as the one of a function
	Lines              []Line
}

// Line is a line of a hunk.
type Line struct {
	Kind      LineKind
	Old, New  int    // its number in each version, and 0 in the one that does not have it
	Text      string // without the end of the line, but with a carriage return before it
	NoNewline bool   // the file ends here, without the end of a line
}

// LineKind says which version has a line.
type LineKind string

// The kinds of lines.
const (
	Both     LineKind = "both"
	Removed  LineKind = "removed"
	Inserted LineKind = "inserted"
)

// Options change what counts as a difference.
type Options struct {
	IgnoreSpace bool // a line that differs only in its spaces and tabs did not change
}

// Compare has the files that differ between two points, in the order of Git. The root is the one of the
// worktree. The settings of a person for git diff change nothing.
func Compare(root string, from, to Point, options Options) ([]File, error) {
	for _, point := range []Point{from, to} {
		if point.Problem != "" {
			return nil, errors.New(point.Problem)
		}
	}
	var flags []string
	if options.IgnoreSpace {
		flags = append(flags, "--ignore-all-space")
	}
	repository := gitx.Repository{Root: root}
	var text string
	var err error
	switch {
	case from.Kind == Worktree && to.Kind == Worktree:
		return nil, nil
	case from.Kind == Worktree:
		text, err = repository.DiffWorktree(to.SHA, append(flags, "-R")...)
	case to.Kind == Worktree:
		text, err = repository.DiffWorktree(from.SHA, flags...)
	default:
		text, err = repository.Diff(from.SHA, to.SHA, flags...)
	}
	if err != nil {
		return nil, err
	}
	return parse(text)
}

// CompareTexts has the changes from one text of a file to the one that a commit would give it. A text can have any
// characters, and no setting of the project hides a change.
func CompareTexts(root, name, before, after string) ([]Hunk, error) {
	text, err := gitx.Repository{Root: root}.DiffTexts(name, before, after)
	if err != nil {
		return nil, err
	}
	files, err := parse(text)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	return files[0].Hunks, nil
}
