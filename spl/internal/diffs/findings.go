package diffs

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// Place is a line of a file in the reviewed commit.
type Place struct {
	Path string // from the root
	Line int    // 0 if the finding names only the file
}

// Finding is a finding of a review, and what became of its place.
type Finding struct {
	artifacts.Finding
	// Place is what CompareAt can show: the first one that the finding names and that is still there. Its
	// path is empty if there is none.
	Place Place
	// Stale says why the finding may no longer be right: a file that it names changed after the review,
	// or its line cannot be found. It is empty if neither is so.
	Stale string
}

// Findings has the findings in the REVIEW.md of a feature, compared with a later point. The first point
// is the reviewed commit. If that has a problem, every finding is stale.
func Findings(root, feature string, reviewed, to Point) ([]Finding, error) {
	found, err := project.Find(root)
	if err != nil {
		return nil, err
	}
	files, err := readFeature(root, feature, found)
	if err != nil || files.Review == nil {
		return nil, err
	}
	r := &review{repository: gitx.Repository{Root: root}, feature: feature, commit: reviewed.SHA,
		texts: map[string]*fileText{}}
	if reviewed.Problem == "" {
		if r.changed, err = Compare(root, reviewed, to, Options{}); err != nil {
			return nil, err
		}
	}
	var findings []Finding
	for _, finding := range files.Review.Findings {
		if reviewed.Problem != "" {
			findings = append(findings, Finding{Finding: finding, Stale: "there is no reviewed commit to compare with"})
			continue
		}
		findings = append(findings, r.follow(finding))
	}
	return findings, r.err
}

// review follows places from the reviewed commit to another point, and keeps the first error.
type review struct {
	repository gitx.Repository
	feature    string
	commit     string
	changed    []File
	texts      map[string]*fileText // of the reviewed commit, and nil for a file that it does not have
	err        error
}

func (r *review) follow(finding artifacts.Finding) Finding {
	followed := Finding{Finding: finding}
	places := r.places(finding.File.Text)
	switch {
	case finding.File.Text == "":
		followed.Stale = "the finding names no file"
	case len(places) == 0:
		followed.Stale = "the reviewed commit has no file " + finding.File.Text
	}
	for _, place := range places {
		stale, isThere := r.fate(place)
		if followed.Stale == "" {
			followed.Stale = stale
		}
		if isThere && followed.Place.Path == "" {
			followed.Place = place
		}
	}
	return followed
}

// withLine is a file and its line, or the first of its lines: bill.go:8 or bill.go:8-12.
var withLine = regexp.MustCompile(`^(.+?):([0-9]+)`)

// places are the ones that a finding names, with commas between them. What has no line can be anything,
// such as the name of a function, so it counts only if it is a file.
func (r *review) places(text string) []Place {
	var places []Place
	text = strings.ReplaceAll(text, "`", "")
	for _, part := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || char == '\n' }) {
		part = strings.TrimSpace(part)
		if match := withLine.FindStringSubmatch(part); match != nil {
			places = append(places, Place{Path: r.file(match[1]), Line: number(match[2])})
			continue
		}
		name, _, _ := strings.Cut(part, " ")
		for _, name := range []string{part, name} {
			if name := r.file(name); r.text(name) != nil {
				places = append(places, Place{Path: name})
				break
			}
		}
	}
	return places
}

// file is the path of a file from the root. A review can name a file of its feature, such as PLAN.md,
// without the directory.
func (r *review) file(name string) string {
	name = filepath.Clean(name)
	inFeature := filepath.Join(r.feature, name)
	if r.text(name) == nil && r.text(inFeature) != nil {
		return inFeature
	}
	return name
}

// text is nil if the reviewed commit has no such file.
func (r *review) text(name string) *fileText {
	if text, ok := r.texts[name]; ok {
		return text
	}
	var found *fileText
	if filepath.IsLocal(name) && r.err == nil {
		text, ok, err := r.repository.File(r.commit, name)
		if r.err = err; ok {
			found = newText(text)
		}
	}
	r.texts[name] = found
	return found
}

// fate says why a place is stale, if it is, and if the file is still there and had this line.
func (r *review) fate(place Place) (stale string, isThere bool) {
	text := r.text(place.Path)
	if text == nil {
		return "the reviewed commit has no file " + place.Path, false
	}
	if place.Line > len(text.lines) {
		return fmt.Sprintf("%s has only %d lines in the reviewed commit", place.Path, len(text.lines)), false
	}
	i := indexOf(r.changed, place.Path)
	if i == none {
		return "", true
	}
	file := r.changed[i]
	change := place.Path + " changed"
	switch {
	case file.Change == Renamed:
		change = place.Path + " is now " + file.New
	case file.Change == Deleted && !slices.ContainsFunc(r.changed, func(f File) bool { return f.New == place.Path }):
		return place.Path + " is gone", false
	}
	if place.Line == 0 {
		return change, true
	}
	switch line := file.Line(place.Line); line {
	case 0:
		return fmt.Sprintf("%s, and line %d is gone or different", change, place.Line), true
	case place.Line:
		return fmt.Sprintf("%s, but line %d is the same", change, line), true
	default:
		return fmt.Sprintf("%s, and line %d is now line %d", change, place.Line, line), true
	}
}

const none = -1

// indexOf is where a file of the first point is, or none if it did not change.
func indexOf(files []File, name string) int {
	return slices.IndexFunc(files, func(f File) bool { return f.Old == name })
}

// Line is the number that a line of the old version has in the new one, and 0 if it changed or is gone.
func (f File) Line(old int) int {
	if f.Binary {
		return 0
	}
	shift := 0
	for _, hunk := range f.Hunks {
		if old < hunk.OldStart {
			break
		}
		for _, line := range hunk.Lines {
			if line.Old == old {
				return line.New
			}
		}
		shift = hunk.shift()
	}
	return old + shift
}

// shift is how far the lines after a hunk moved.
func (h Hunk) shift() int { return h.NewStart + h.NewLines - h.OldStart - h.OldLines }

// fileText has the lines of a file.
type fileText struct {
	lines     []string
	noNewline bool // after the last one
	binary    bool
}

// Git looks for a NUL in the start of a file to know that it is binary.
const looksAt = 8000

func newText(text string) *fileText {
	if text == "" {
		return &fileText{}
	}
	found := &fileText{binary: strings.Contains(text[:min(len(text), looksAt)], "\x00")}
	text, ended := strings.CutSuffix(text, "\n")
	found.lines, found.noNewline = strings.Split(text, "\n"), !ended
	return found
}

// around is how many lines CompareAt shows before and after a line that is in no hunk.
const around = 10

// CompareAt is Compare with the lines around a place of the first point, also if they are the same in
// both, or if the whole file is.
func CompareAt(root string, from, to Point, options Options, place Place) ([]File, error) {
	files, err := Compare(root, from, to, options)
	if err != nil {
		return nil, err
	}
	i := indexOf(files, place.Path)
	if i != none && (place.Line == 0 || files[i].Binary || files[i].has(place.Line)) {
		return files, nil
	}
	content, ok, err := gitx.Repository{Root: root}.File(from.SHA, place.Path)
	if err != nil || !ok {
		return files, err
	}
	text := newText(content)
	if i == none {
		if i = slices.IndexFunc(files, func(f File) bool { return max(f.Old, f.New) > place.Path }); i == none {
			i = len(files)
		}
		files = slices.Insert(files, i, File{Change: Unchanged, Old: place.Path, New: place.Path, Binary: text.binary})
	}
	if line := max(place.Line, 1); line <= len(text.lines) && !files[i].Binary {
		files[i].add(text, line)
	}
	return files, nil
}

// has says if a hunk shows a line of the old version.
func (f File) has(old int) bool {
	return slices.ContainsFunc(f.Hunks, func(h Hunk) bool { return old >= h.OldStart && old < h.OldStart+h.OldLines })
}

// add puts a hunk with the lines around a line of the old version between the others, which do not have
// that line.
func (f *File) add(text *fileText, line int) {
	first, last := max(line-around, 1), min(line+around, len(text.lines))
	shift, place := 0, 0
	for _, hunk := range f.Hunks {
		if hunk.OldStart > line {
			last = min(last, hunk.OldStart-1)
			break
		}
		first = max(first, hunk.OldStart+hunk.OldLines)
		shift = hunk.shift()
		place++
	}
	count := last - first + 1
	hunk := Hunk{OldStart: first, OldLines: count, NewStart: first + shift, NewLines: count}
	for number := first; number <= last; number++ {
		hunk.Lines = append(hunk.Lines, Line{Kind: Both, Old: number, New: number + shift,
			Text: text.lines[number-1], NoNewline: text.noNewline && number == len(text.lines)})
	}
	f.Hunks = slices.Insert(f.Hunks, place, hunk)
}
