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
		if r.files, err = r.repository.Files(r.commit); err != nil {
			return nil, err
		}
		slices.Sort(r.files)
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
	files      []string             // of the reviewed commit, sorted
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
	worst := unchanged
	for _, place := range places {
		stale, change := r.fate(place)
		if change > worst {
			followed.Stale, worst = stale, change
		}
		if change < missing && followed.Place.Path == "" {
			followed.Place = place.Place
		}
	}
	return followed
}

// change is what happened to a place. The reason of a stale finding is about the first of the worst.
type change int

const (
	unchanged change = iota
	elsewhere        // only other lines of the file changed
	moved
	different // the lines, or some of them
	missing   // there is nothing to show
)

// span is a place with all of its lines.
type span struct {
	Place
	last int // the same as Line if there is only one
}

var (
	// withLines is a text up to a line or a range of them: bill.go:8 or bill.go:8-12.
	withLines = regexp.MustCompile(`(.+?):([0-9]+)(?:[-–]([0-9]+))?`)
	// moreLines are lines of the file before the comma: the 20-22 of bill.go:8,20-22. Another word right
	// after them is part of them only if there is no space after the comma: not in "bill.go:8, 3 times".
	moreLines = regexp.MustCompile(`^(?:([0-9]+)(?:[-–]([0-9]+))?(?:[\s;()]|\.?$)| +([0-9]+)(?:[-–]([0-9]+))?\s*(?:[;()]|\.?$))`)
	// fileName is a word that is meant to be a file, also if there is none: a.go or b/a.go.
	fileName = regexp.MustCompile(`^[^:]*\.[A-Za-z][A-Za-z0-9]*$`)
)

// places are the ones that a finding names, in its order.
func (r *review) places(text string) []span {
	var places []span
	text = strings.ReplaceAll(text, "`", "")
	for _, part := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || char == '\n' }) {
		starts := true // with a name
		if match := moreLines.FindStringSubmatch(part); match != nil && len(places) > 0 && places[len(places)-1].Line > 0 {
			places = append(places, newSpan(places[len(places)-1].Path, match[1]+match[3], match[2]+match[4]))
			part, starts = part[len(match[0]):], false
		}
		end := 0
		for _, match := range withLines.FindAllStringSubmatchIndex(part, -1) {
			place := newSpan("", part[match[4]:match[5]], part[max(match[6], 0):max(match[7], 0)])
			places = append(places, r.named(part[match[2]:match[3]], place, starts)...)
			end, starts = match[1], false
		}
		places = append(places, r.named(part[end:], span{}, starts)...)
	}
	return places
}

// newSpan has the first and the last line. Without a last one it is a single line.
func newSpan(path, first, last string) span {
	place := span{Place: Place{Path: path, Line: number(first)}}
	place.last = place.Line
	if last != "" {
		place.last = max(place.Line, number(last))
	}
	return place
}

// named has the files in a text. The place has the lines of the last one, or none. The text can be the
// name of one file, with spaces in it, or a sentence. A word of a sentence counts if it is a file or, with
// lines, if it has the name of one. A finding starts with a file, so its first word needs no such name.
func (r *review) named(text string, place span, starts bool) []span {
	text = strings.TrimSpace(text)
	if name := r.file(text); r.text(name) != nil {
		place.Path = name
		return []span{place}
	}
	var places []span
	words := strings.Fields(text)
	if place.Line > 0 && len(words) > 0 {
		var before int
		place.Path, before = r.lastFile(words)
		if r.text(place.Path) != nil || starts && len(words) == 1 || fileName.MatchString(place.Path) {
			places = []span{place}
		}
		words = words[:before]
	}
	var others []span
	for i, word := range words {
		if i > 0 && !strings.ContainsAny(word, "./") {
			continue
		}
		if name := r.file(bare(word)); r.text(name) != nil {
			others = append(others, span{Place: Place{Path: name}})
		}
	}
	return append(others, places...)
}

// lastFile is the file at the end of a sentence, and how many words are before its name. If there is none,
// it is the last word.
func (r *review) lastFile(words []string) (name string, before int) {
	for before = len(words) - 1; before >= 0; before-- {
		if name = r.file(bare(strings.Join(words[before:], " "))); r.text(name) != nil {
			return name, before
		}
	}
	return bare(words[len(words)-1]), len(words) - 1
}

// bare is a name without what can be around it in a sentence.
func bare(name string) string {
	const marks = "()[]\"';"
	return strings.TrimRight(strings.TrimLeft(name, marks), marks+".")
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
	// Most names are only words, and to start Git for each would take long.
	if _, isThere := slices.BinarySearch(r.files, name); isThere && r.err == nil {
		text, ok, err := r.repository.File(r.commit, name)
		if r.err = err; ok {
			found = newText(text)
		}
	}
	r.texts[name] = found
	return found
}

// fate says what happened to a place, and why that makes it stale.
func (r *review) fate(place span) (stale string, what change) {
	text := r.text(place.Path)
	if text == nil {
		return "the reviewed commit has no file " + place.Path, missing
	}
	if place.Line > len(text.lines) {
		return fmt.Sprintf("%s has only %d lines in the reviewed commit", place.Path, len(text.lines)), missing
	}
	i := indexOf(r.changed, place.Path)
	if i == none {
		return "", unchanged
	}
	file := r.changed[i]
	stale = place.Path + " changed"
	switch {
	case file.Change == Renamed:
		stale = place.Path + " is now " + file.New
	case file.Change == Deleted && !slices.ContainsFunc(r.changed, func(f File) bool { return f.New == place.Path }):
		return place.Path + " is gone", missing
	}
	if place.Line == 0 {
		return stale, elsewhere
	}
	lines, what := file.fate(place.Line, min(place.last, len(text.lines)))
	return stale + ", " + lines, what
}

// fate says what became of some lines of the old version.
func (f File) fate(first, last int) (text string, what change) {
	are, changed := "is", "gone or different"
	if last > first {
		are, changed = "are", "different"
	}
	old := lines(first, last)
	switch line := f.start(first, last); line {
	case 0:
		return fmt.Sprintf("and %s %s %s", old, are, changed), different
	case first:
		return fmt.Sprintf("but %s %s the same", old, are), elsewhere
	default:
		return fmt.Sprintf("and %s %s now %s", old, are, lines(line, line+last-first)), moved
	}
}

// start is where some lines start in the new version, and 0 if they are not all there, one after the
// other.
func (f File) start(first, last int) int {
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
