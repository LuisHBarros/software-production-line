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
			followed.Place = place.Place
		}
	}
	return followed
}

// span is a place with all of its lines.
type span struct {
	Place
	last int // the same as Line if there is only one
}

// withLines is a text up to a line or a range of them: bill.go:8 or bill.go:8-12.
var withLines = regexp.MustCompile(`(.+?):([0-9]+)(?:[-–]([0-9]+))?`)

// places are the ones that a finding names, in its order.
func (r *review) places(text string) []span {
	var places []span
	text = strings.ReplaceAll(text, "`", "")
	for _, part := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || char == '\n' }) {
		end := 0
		for _, match := range withLines.FindAllStringSubmatchIndex(part, -1) {
			first, last := number(part[match[4]:match[5]]), 0
			if match[6] >= 0 {
				last = number(part[match[6]:match[7]])
			}
			places = append(places, r.named(part[match[2]:match[3]], first, max(first, last))...)
			end = match[1]
		}
		places = append(places, r.named(part[end:], 0, 0)...)
	}
	return places
}

// marks can be around the name of a file in a sentence.
const marks = "()[]\"';"

// named has the files in a text. The lines are those of the last one, or 0. The text can be the name of
// one file, with spaces in it, or have other words, which count only if they look like a path. Without a
// line such a word can be anything, so it also has to be a file.
func (r *review) named(text string, first, last int) []span {
	text = strings.TrimSpace(text)
	if name := r.file(text); r.text(name) != nil {
		return []span{{Place{Path: name, Line: first}, last}}
	}
	var places []span
	words := strings.Fields(text)
	for i, word := range words {
		word = strings.TrimRight(strings.TrimLeft(word, marks), marks+".")
		if i > 0 && !strings.ContainsAny(word, "./") {
			continue
		}
		name := r.file(word)
		if i == len(words)-1 && first > 0 {
			places = append(places, span{Place{Path: name, Line: first}, last})
		} else if r.text(name) != nil {
			places = append(places, span{Place{Path: name}, 0})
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
func (r *review) fate(place span) (stale string, isThere bool) {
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
	return change + ", " + file.fate(place.Line, min(place.last, len(text.lines))), true
}

// fate says what became of some lines of the old version.
func (f File) fate(first, last int) string {
	are, different := "is", "gone or different"
	if last > first {
		are, different = "are", "different"
	}
	old := lines(first, last)
	switch line := f.moved(first, last); line {
	case 0:
		return fmt.Sprintf("and %s %s %s", old, are, different)
	case first:
		return fmt.Sprintf("but %s %s the same", old, are)
	default:
		return fmt.Sprintf("and %s %s now %s", old, are, lines(line, line+last-first))
	}
}

// moved is where some lines start in the new version, and 0 if they are not all there, one after the
// other.
func (f File) moved(first, last int) int {
	start := f.Line(first)
	for i := first; i <= last; i++ {
		if line := f.Line(i); line == 0 || line-start != i-first {
			return 0
		}
	}
	return start
}

func lines(first, last int) string {
	if first == last {
		return fmt.Sprintf("line %d", first)
	}
	return fmt.Sprintf("lines %d to %d", first, last)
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
