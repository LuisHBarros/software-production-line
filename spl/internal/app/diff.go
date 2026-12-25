package app

import "context"

// Point is a version of the project that can be compared: a commit or the worktree.
type Point struct {
	// Name is what spl diff calls it: merge-base, reviewed, verified, FIX-001, head, worktree or, if it
	// is no point of the feature, the commit as the person named it.
	Name    string
	Label   string // for a person. More than one fix can have the same
	SHA     string // of the commit, and empty for the worktree
	Problem string // why it cannot be compared, and empty if it can
}

// File is a file that differs between two points. See diffs.File.
type File struct {
	Change           string // added, deleted, modified or renamed
	Old, New         string // its paths. The one that a point does not have is empty
	OldMode, NewMode string
	Binary           bool
	Hunks            []Hunk
}

// Hunk is a part of a file with changes. See diffs.Hunk.
type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Section            string
	Lines              []Line
}

// Line is a line of a hunk, ready to be shown.
type Line struct {
	Sign      string // "+", "-", or " " if both versions have it
	Old, New  int    // its number in each version, and 0 in the one that does not have it
	Text      string // with spaces for its tabs, and nothing that controls the terminal
	Return    bool   // there is a carriage return at its end, which Text does not have
	NoNewline bool   // the file ends here, without the end of a line
}

// ReadPoints has the points of a feature in the project that has this directory. The feature is its
// directory, relative to the root.
func ReadPoints(ctx context.Context, directory, feature string) ([]Point, error) { return nil, nil }

// FindPoints has the points with these names. The branch says which feature it is about, as for spl
// status. A name that is no point of it is one that Git knows for a commit.
func FindPoints(ctx context.Context, directory string, names ...string) ([]Point, error) {
	return nil, nil
}

// Compare has the files that differ between two points of the project that has this directory.
func Compare(ctx context.Context, directory string, from, to Point, ignoreSpace bool) ([]File, error) {
	return nil, nil
}

// Heading says in one line what happened to a file.
func (f File) Heading() string { return "" }

// Heading is the title of a hunk, as Git prints it.
func (h Hunk) Heading() string { return "" }

// Path is where the file is now, or where it was if it is deleted.
func (f File) Path() string { return "" }

// End is what comes after the text of a line and would not be seen.
func (l Line) End() string { return "" }
