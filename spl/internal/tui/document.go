package tui

import (
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// document is a diff as a list of items, which do not depend on the size of the terminal.
type document struct {
	files  []app.File
	items  []item
	digits int // of the largest line number
	// colors has the parts of the lines of a hunk, for the hunks that were on the screen.
	colors map[hunkID][][]part
}

// item is a title or a line of the diff.
type item struct {
	kind itemKind
	file int
	hunk int // in the file, for a hunk or a line
	line int // in the hunk, for a line
	text string
}

type itemKind int

const (
	fileItem itemKind = iota
	hunkItem
	lineItem
	spaceItem // between two files
)

type hunkID struct{ file, hunk int }

func newDocument(files []app.File) *document {
	doc := &document{files: files, digits: 1, colors: map[hunkID][][]part{}}
	for f, file := range files {
		if f > 0 {
			doc.items = append(doc.items, item{kind: spaceItem, file: f - 1})
		}
		doc.items = append(doc.items, item{kind: fileItem, file: f, text: file.Heading()})
		for h, hunk := range file.Hunks {
			last := max(hunk.OldStart+hunk.OldLines, hunk.NewStart+hunk.NewLines)
			doc.digits = max(doc.digits, len(strconv.Itoa(last)))
			doc.items = append(doc.items, item{kind: hunkItem, file: f, hunk: h, text: hunk.Heading()})
			for l, line := range hunk.Lines {
				doc.items = append(doc.items,
					item{kind: lineItem, file: f, hunk: h, line: l, text: line.Text + line.End()})
			}
		}
	}
	return doc
}

func (d *document) lineOf(i item) app.Line { return d.files[i.file].Hunks[i.hunk].Lines[i.line] }

// layout has the rows of a document for a width and a view.
type layout struct {
	rows  []row
	first []int // the row where each item starts
	// ends says where the items that need more than one row are broken.
	ends map[int][]int
	// oldWidth and newWidth are the ones of the text of a line: of both versions if they are beside each
	// other, and otherwise the same.
	oldWidth, newWidth int
}

// row is a line on the screen: a part of one item, or of two that are beside each other.
type row struct {
	left  int // none if only the right side has a line
	right int // none if only the left side has one, or if the view is unified
	part  int
}

const none = -1

func (d *document) layout(width int, split bool) *layout {
	l := &layout{first: make([]int, len(d.items)), ends: map[int][]int{}}
	if split {
		both := width - lipgloss.Width(between)
		left := both / 2
		l.oldWidth = left - d.digits - len(" + ")
		l.newWidth = both - left - d.digits - len(" + ")
	} else {
		l.oldWidth = width - 2*(d.digits+1) - len("+ ")
		l.newWidth = l.oldWidth
	}
	for i := 0; i < len(d.items); {
		if d.items[i].kind != lineItem {
			l.add(d, i, none, width)
			i++
		} else if !split {
			l.add(d, i, none, l.oldWidth)
			i++
		} else {
			i = l.addPairs(d, i)
		}
	}
	return l
}

// addPairs puts the lines that were removed beside those that came in their place, and returns the item
// after them.
func (l *layout) addPairs(d *document, start int) int {
	end := func(i int, sign string) int {
		for i < len(d.items) && d.items[i].kind == lineItem && d.lineOf(d.items[i]).Sign == sign {
			i++
		}
		return i
	}
	removed := end(start, "-")
	inserted := end(removed, "+")
	if inserted == start {
		l.add(d, start, start, l.oldWidth)
		return start + 1
	}
	for i := range max(removed-start, inserted-removed) {
		left, right := start+i, removed+i
		if left >= removed {
			left = none
		}
		if right >= inserted {
			right = none
		}
		l.add(d, left, right, l.oldWidth)
	}
	return inserted
}

// add makes the rows of an item, or of two beside each other. The width is the one of the first.
func (l *layout) add(d *document, left, right, width int) {
	parts := 1
	if left != none {
		parts = l.place(d, left, width)
	}
	if right != none {
		parts = max(parts, l.place(d, right, l.newWidth))
	}
	for part := range parts {
		l.rows = append(l.rows, row{left, right, part})
	}
}

// place notes where an item starts and is broken, and returns how many rows it needs. An unchanged line
// is on both sides, and the narrower one decides.
func (l *layout) place(d *document, i, width int) int {
	l.first[i] = len(l.rows)
	if _, ok := l.ends[i]; !ok {
		if ends := breaks(d.items[i].text, width); len(ends) > 0 {
			l.ends[i] = ends
		}
	}
	return len(l.ends[i]) + 1
}

// span is where a part of an item starts and ends in its text. A part that it does not have is empty.
func (l *layout) span(d *document, i, part int) (start, end int) {
	ends := l.ends[i]
	if part > len(ends) {
		return 0, 0
	}
	if part > 0 {
		start = ends[part-1]
	}
	if part < len(ends) {
		return start, ends[part]
	}
	return start, len(d.items[i].text)
}

// partAt is the part of an item that has this place in its text.
func (l *layout) partAt(i, place int) int {
	part, found := slices.BinarySearch(l.ends[i], place)
	if found {
		part++
	}
	return part
}

// breaks says where a text has to be broken so that no part is wider than this. It is after a space, if
// one is in the second half of the part.
func breaks(text string, width int) []int {
	if len(text) <= width { // no character is wider than its bytes
		return nil
	}
	var ends []int
	column, space, atSpace := 0, 0, 0 // space is after the last one, and atSpace its column
	for i := 0; i < len(text); {
		char, wide := ansi.FirstGraphemeCluster(text[i:], ansi.GraphemeWidth)
		if column += wide; column > width && column > wide {
			end, rest := i, wide
			if atSpace > width/2 {
				end, rest = space, column-atSpace
			}
			ends = append(ends, end)
			column, atSpace = rest, 0
		}
		if i += len(char); char == " " {
			space, atSpace = i, column
		}
	}
	return ends
}
