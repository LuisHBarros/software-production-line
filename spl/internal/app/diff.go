package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/visible"
)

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
	Change           string // added, deleted, modified, renamed or, from CompareAt, unchanged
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
func ReadPoints(ctx context.Context, directory, feature string) ([]Point, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	if feature, err = inside(root, feature); err != nil {
		return nil, err
	}
	return pointsOf(root, feature)
}

func rootOf(ctx context.Context, directory string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return git(directory, "rev-parse", "--show-toplevel")
}

func pointsOf(root, feature string) ([]Point, error) {
	found, err := diffs.Points(root, feature)
	if err != nil {
		return nil, err
	}
	var points []Point
	for _, point := range found {
		name := string(point.Kind)
		if point.Kind == diffs.Fix {
			name = point.Label
		}
		points = append(points, Point{Name: name, Label: point.Label, SHA: point.SHA, Problem: point.Problem})
	}
	return points, nil
}

// FindPoints has the points with these names. The branch says which feature it is about, as for spl
// status. A name that is no point of it is one that Git knows for a commit.
func FindPoints(ctx context.Context, directory string, names ...string) ([]Point, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	all, err := pointsOfBranch(root)
	var points []Point
	for _, name := range names {
		point, problem := find(root, name, all)
		if problem != nil && err != nil {
			problem = fmt.Errorf("%w (%w)", problem, err)
		}
		if problem != nil {
			return nil, problem
		}
		points = append(points, point)
	}
	return points, nil
}

// pointsOfBranch has the points of the feature that the branch names. HEAD and the worktree are there
// in every project, so an error only says why others are missing.
func pointsOfBranch(root string) ([]Point, error) {
	head, err := gitx.Repository{Root: root}.Full("HEAD")
	always := []Point{{Name: string(diffs.Head), Label: "HEAD", SHA: head},
		{Name: string(diffs.Worktree), Label: "Worktree"}}
	if err != nil {
		return always, err
	}
	feature, err := featureOfBranch(root)
	if err != nil {
		return always, err
	}
	points, err := pointsOf(root, feature)
	if err != nil {
		return always, err
	}
	if feature == "" {
		err = errors.New("the branch names no feature")
	}
	return points, err
}

// featureOfBranch is empty if the branch names none.
func featureOfBranch(root string) (string, error) {
	found, err := project.Find(root)
	if err != nil {
		return "", err
	}
	branch, err := branchOf(root)
	if err != nil {
		return "", err
	}
	feature, _, err := choose(root, found, branch)
	if err != nil || feature == "" {
		return "", err
	}
	return inside(root, feature)
}

// find has the point with this name, or else the commit.
func find(root, name string, points []Point) (Point, error) {
	var found, names []string
	var point Point
	for _, candidate := range points {
		if strings.EqualFold(candidate.Name, name) {
			point = candidate
			found = append(found, candidate.SHA)
		}
		names = append(names, candidate.Name)
	}
	switch {
	case len(found) > 1:
		return Point{}, fmt.Errorf("%s is more than one commit, so name one of them: %s", name, strings.Join(found, ", "))
	case point.Problem != "":
		return Point{}, errors.New(point.Problem)
	case len(found) == 1:
		return point, nil
	}
	sha, err := gitx.Repository{Root: root}.Full(name)
	if err == nil && sha == "" {
		err = fmt.Errorf("there is no point or commit %s. The points are %s", name,
			strings.Join(slices.Compact(names), ", "))
	}
	return Point{Name: name, Label: name, SHA: sha}, err
}

// Compare has the files that differ between two points of the project that has this directory.
func Compare(ctx context.Context, directory string, from, to Point, ignoreSpace bool) ([]File, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	found, err := diffs.Compare(root, from.asDiffs(), to.asDiffs(), diffs.Options{IgnoreSpace: ignoreSpace})
	return newFiles(found), err
}

func newFiles(found []diffs.File) []File {
	var files []File
	for _, file := range found {
		files = append(files, newFile(file))
	}
	return files
}

func (p Point) asDiffs() diffs.Point {
	return diffs.Point{Kind: diffs.Kind(p.Name), Label: p.Label, SHA: p.SHA, Problem: p.Problem}
}

func newFile(file diffs.File) File {
	made := File{Change: string(file.Change), Old: file.Old, New: file.New,
		OldMode: file.OldMode, NewMode: file.NewMode, Binary: file.Binary}
	made.Hunks = newHunks(file.Hunks)
	return made
}

func newHunks(found []diffs.Hunk) []Hunk {
	var hunks []Hunk
	for _, hunk := range found {
		lines := make([]Line, len(hunk.Lines))
		for i, line := range hunk.Lines {
			lines[i] = newLine(line)
		}
		hunks = append(hunks, Hunk{OldStart: hunk.OldStart, OldLines: hunk.OldLines,
			NewStart: hunk.NewStart, NewLines: hunk.NewLines, Section: hunk.Section, Lines: lines})
	}
	return hunks
}

var signs = map[diffs.LineKind]string{diffs.Both: " ", diffs.Removed: "-", diffs.Inserted: "+"}

func newLine(line diffs.Line) Line {
	text, hasReturn := strings.CutSuffix(line.Text, "\r")
	return Line{Sign: signs[line.Kind], Old: line.Old, New: line.New, Text: plain(text),
		Return: hasReturn, NoNewline: line.NoNewline}
}

const tabWidth = 4

// plain has spaces for the tabs of a line of code, and shows what a terminal would obey as Git and less
// do: ^[ or <U+202E>.
func plain(text string) string {
	if !strings.ContainsFunc(text, func(char rune) bool { return visible.Obeyed(char) || char == unicode.ReplacementChar }) {
		return text
	}
	var out strings.Builder
	column, start := 0, 0 // of what is not measured yet
	for _, char := range text {
		switch {
		case char == '\t':
			column += lipgloss.Width(out.String()[start:])
			spaces := tabWidth - column%tabWidth
			out.WriteString(strings.Repeat(" ", spaces))
			column, start = column+spaces, out.Len()
		case char < ' ' || char == 0x7f:
			out.WriteString("^" + string(char^0x40))
		case visible.Obeyed(char):
			fmt.Fprintf(&out, "<%U>", char)
		default:
			out.WriteRune(char) // also for a byte that is not UTF-8
		}
	}
	return out.String()
}

// End is what comes after the text of a line and would not be seen.
func (l Line) End() string {
	end := ""
	if l.Return {
		end = "^M"
	}
	if l.NoNewline {
		end += " (no newline at the end)"
	}
	return end
}

const (
	link      = "120000"
	submodule = "160000"
)

// Heading says in one line what happened to a file.
func (f File) Heading() string {
	name := f.Path()
	if f.Change == string(diffs.Renamed) {
		name = f.Old + " → " + f.New
	}
	heading := f.Change + " " + name
	if notes := f.notes(); len(notes) > 0 {
		heading += " (" + strings.Join(notes, ", ") + ")"
	}
	return Visible(heading)
}

// Path is where the file is now, or where it was if it is deleted.
func (f File) Path() string {
	if f.New == "" {
		return f.Old
	}
	return f.New
}

// notes are what the lines of a file do not show.
func (f File) notes() []string {
	var notes []string
	mode := f.NewMode
	if mode == "" {
		mode = f.OldMode
	}
	switch {
	case f.OldMode != "" && f.NewMode != "" && f.OldMode != f.NewMode:
		notes = append(notes, "mode "+f.OldMode+" → "+f.NewMode)
	case mode == link:
		notes = append(notes, "link")
	case mode == submodule:
		notes = append(notes, "submodule")
	}
	switch {
	case f.Binary:
		notes = append(notes, "binary")
	case len(f.Hunks) > 0 || f.Change == string(diffs.Renamed):
	case f.Change != string(diffs.Modified):
		notes = append(notes, "empty")
	case mode == "":
		notes = append(notes, "only files in the submodule")
	}
	return notes
}

// Heading is the title of a hunk, as Git prints it.
func (h Hunk) Heading() string {
	part := func(start, lines int) string {
		if lines == 1 {
			return fmt.Sprint(start)
		}
		return fmt.Sprintf("%d,%d", start, lines)
	}
	heading := "@@ -" + part(h.OldStart, h.OldLines) + " +" + part(h.NewStart, h.NewLines) + " @@ " + h.Section
	return Visible(strings.TrimSuffix(heading, " "))
}
