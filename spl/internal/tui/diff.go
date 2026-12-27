package tui

import (
	"context"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

const (
	widest   = 100 // from this width on, the two versions can be beside each other
	diffHead = 3   // the lines above the diff
	both     = 16  // from this height on, a finding can be under its diff
)

// diff is the screen that compares two points of a feature.
type diff struct {
	directory, feature string
	width, height      int

	from, to    *app.Point   // nil until they are chosen
	finding     *app.Finding // the one that the diff was opened for, until other points are chosen
	ignoreSpace bool
	split       bool // the person wants the versions beside each other
	err         error
	picker      *picker // nil if no point is being chosen

	// The number of the last request. An answer to an earlier one comes too late.
	pointsAsked, filesAsked int

	doc    *document // nil until it is read
	layout *layout
	offset int // the first row on the screen
	found  int // the item with the line of the finding, or none
	search search
}

type pointsMsg struct {
	asked  int
	points []app.Point
	err    error
}

type filesMsg struct {
	asked int
	doc   *document
	err   error
}

// open starts with what the feature changes: the merge base and HEAD.
func (d diff) open(directory, feature string) (diff, tea.Cmd) {
	return d.clear(directory, feature).readPoints()
}

// openFinding compares the points of a review, and starts at the line of one of its findings.
func (d diff) openFinding(directory, feature string, review app.Review, finding app.Finding) (diff, tea.Cmd) {
	d = d.clear(directory, feature)
	d.from, d.to, d.finding = &review.Reviewed, &review.To, &finding
	return d.readFiles()
}

// openPoints compares two commits that belong together, like those before and after a session.
func (d diff) openPoints(directory, feature string, from, to app.Point) (diff, tea.Cmd) {
	d = d.clear(directory, feature)
	d.from, d.to = &from, &to
	return d.readFiles()
}

// clear is the screen without a diff. The answers to what it asked before come too late.
func (d diff) clear(directory, feature string) diff {
	return diff{directory: directory, feature: feature, width: d.width, height: d.height,
		pointsAsked: d.pointsAsked + 1, filesAsked: d.filesAsked + 1, search: newSearch()}
}

func (d diff) readPoints() (diff, tea.Cmd) {
	d.pointsAsked++
	asked, directory, feature := d.pointsAsked, d.directory, d.feature
	return d, func() tea.Msg {
		points, err := app.ReadPoints(context.Background(), directory, feature)
		return pointsMsg{asked, points, err}
	}
}

func (d diff) readFiles() (diff, tea.Cmd) {
	d.filesAsked++
	d.err = nil
	asked, directory, from, to, ignoreSpace := d.filesAsked, d.directory, *d.from, *d.to, d.ignoreSpace
	finding := d.finding
	return d, func() tea.Msg {
		var files []app.File
		var err error
		if finding != nil {
			files, err = app.CompareAt(context.Background(), directory, from, to, ignoreSpace, finding.Place)
		} else {
			files, err = app.Compare(context.Background(), directory, from, to, ignoreSpace)
		}
		if err != nil {
			return filesMsg{asked, nil, err}
		}
		return filesMsg{asked, newDocument(files), nil}
	}
}

func (d diff) update(msg tea.Msg) (diff, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return d.resize(msg.Width, msg.Height), nil
	case pointsMsg:
		if msg.asked == d.pointsAsked {
			return d.setPoints(msg)
		}
	case filesMsg:
		if msg.asked == d.filesAsked {
			return d.setFiles(msg), nil
		}
	default:
		if d.search.typing {
			var cmd tea.Cmd
			d.search.input, cmd = d.search.input.Update(msg)
			return d, cmd
		}
	}
	return d, nil
}

func (d diff) setPoints(msg pointsMsg) (diff, tea.Cmd) {
	d.search.typing = false // the points or the error hide it
	if d.err = msg.err; d.err != nil {
		return d, nil
	}
	if d.from == nil {
		base := slices.IndexFunc(msg.points, func(p app.Point) bool { return p.Name == "merge-base" && p.Problem == "" })
		head := slices.IndexFunc(msg.points, func(p app.Point) bool { return p.Name == "head" && p.Problem == "" })
		if base != none && head != none {
			d.from, d.to = &msg.points[base], &msg.points[head]
			return d.readFiles()
		}
	}
	d.picker = newPicker(msg.points, d.from, d.to)
	return d, nil
}

// setFiles stays at the same line, if the new diff has it. The first diff of a finding starts at its
// line.
func (d diff) setFiles(msg filesMsg) diff {
	before := d
	d.doc, d.err = msg.doc, msg.err
	d.layout, d.offset, d.found, d.search.match = nil, 0, none, none
	if d.doc == nil {
		d.search.typing = false
		return d
	}
	d.search.matches = d.search.in(d.doc)
	d.layout = d.doc.layout(d.columns(), d.beside())
	if d.finding != nil {
		d.found = d.doc.find(d.finding.Place)
	}
	if before.doc == nil && d.found != none {
		return d.startAt(d.found)
	}
	if before.doc != nil && len(before.doc.items) > 0 && len(d.doc.items) > 0 {
		d.offset = d.layout.first[d.doc.near(before.doc, before.top())]
	}
	return d.keepFinding(before)
}

// startAt shows an item with some rows above it, but none of another file.
func (d diff) startAt(i int) diff {
	title := i
	for d.doc.items[title].kind != fileItem {
		title--
	}
	d.offset = max(min(d.layout.first[i]-d.rows()/3, d.lastTop()), d.layout.first[title])
	return d
}

// find is the item with a line of the first point or, without one, the title of its file.
func (d *document) find(place app.Place) int {
	title := none
	for i, item := range d.items {
		if d.files[item.file].Old != place.Path {
			continue
		}
		if item.kind == fileItem {
			title = i
		}
		if item.kind == lineItem && d.lineOf(item).Old == place.Line && place.Line > 0 {
			return i
		}
	}
	return title
}

// keepFinding goes to the line of the finding if it was on the screen before a change and no longer is.
func (d diff) keepFinding(before diff) diff {
	if before.showsFinding() && d.found != none && !d.showsFinding() {
		return d.startAt(d.found)
	}
	return d
}

func (d diff) showsFinding() bool {
	return d.finding != nil && d.layout != nil && d.found != none && d.shows(d.layout.first[d.found])
}

func (d diff) resize(width, height int) diff {
	before := d
	full := d.layout != nil && d.offset <= d.lastTop() // no empty rows below the diff
	d.width, d.height = width, height
	d = d.arrange()
	if full {
		d.offset = min(d.offset, d.lastTop())
	}
	return d.keepFinding(before)
}

// arrange makes the rows again for another width or view, with the same item at the top.
func (d diff) arrange() diff {
	if d.layout == nil {
		return d
	}
	top := none
	if len(d.layout.rows) > 0 {
		top = d.top()
	}
	d.layout, d.offset = d.doc.layout(d.columns(), d.beside()), 0
	if top != none {
		d.offset = d.layout.first[top]
	}
	return d
}

func (d diff) columns() int { return max(d.width, narrowest) }

// beside says if the two versions are beside each other.
func (d diff) beside() bool { return d.split && d.width >= widest }

// rows is what the lines above the diff, the finding and the footer leave.
func (d diff) rows() int { return max(d.height-diffHead-d.below()-1, 1) }

// below is how many lines the finding has under its diff.
func (d diff) below() int {
	if d.finding == nil || d.height < both {
		return 0
	}
	return d.height/3 + 1
}

// lastTop is the offset that shows the last page.
func (d diff) lastTop() int { return max(len(d.layout.rows)-d.rows(), 0) }

// top is the item in the first row on the screen.
func (d diff) top() int {
	row := d.layout.rows[d.offset]
	if row.left == none {
		return row.right
	}
	return row.left
}

// near is the item that is closest to one of an earlier diff: the same line of the same file, or else
// the one that comes after it.
func (d *document) near(before *document, i int) int {
	old := before.items[i]
	file := before.files[old.file]
	start := slices.IndexFunc(d.items, func(i item) bool {
		return i.kind == fileItem && d.files[i.file].Old == file.Old && d.files[i.file].New == file.New
	})
	if start == none {
		return 0
	}
	if old.kind != lineItem && old.kind != hunkItem {
		return start
	}
	place := before.numbers(old)
	best := start
	for i := start; i < len(d.items) && d.items[i].file == d.items[start].file; i++ {
		if d.items[i].kind != old.kind {
			continue
		}
		best = i
		if here := d.numbers(d.items[i]); here[0] >= place[0] && here[1] >= place[1] {
			break
		}
	}
	return best
}

// numbers are those of a line or a hunk in the two versions, and 0 if one does not have it.
func (d *document) numbers(i item) [2]int {
	if i.kind == hunkItem {
		hunk := d.files[i.file].Hunks[i.hunk]
		return [2]int{hunk.OldStart, hunk.NewStart}
	}
	line := d.lineOf(i)
	return [2]int{line.Old, line.New}
}

// press handles a key. It returns false for one that leaves the screen.
func (d diff) press(msg tea.KeyPressMsg) (next diff, cmd tea.Cmd, stays bool) {
	switch {
	case d.search.typing:
		next, cmd = d.typeSearch(msg)
		return next, cmd, true
	case d.picker != nil:
		return d.pick(msg)
	case key.Matches(msg, backKey):
		return d, nil, false
	case key.Matches(msg, pointsKey):
		next, cmd = d.readPoints()
		return next, cmd, true
	case !d.ready():
		return d, nil, true
	case key.Matches(msg, spaceKey):
		d.ignoreSpace = !d.ignoreSpace
		next, cmd = d.readFiles()
		return next, cmd, true
	case key.Matches(msg, viewKey):
		before := d
		d.split = !d.split
		return d.arrange().keepFinding(before), nil, true
	case key.Matches(msg, searchKey):
		d.search.typing = true
		d.search.input.Reset()
		return d, d.search.input.Focus(), true
	case len(d.layout.rows) > 0:
		return d.navigate(msg), nil, true
	}
	return d, nil, true
}

func (d diff) navigate(msg tea.KeyPressMsg) diff {
	switch {
	case key.Matches(msg, upKey):
		return d.scroll(-1)
	case key.Matches(msg, downKey):
		return d.scroll(1)
	case key.Matches(msg, pageUpKey):
		return d.scroll(-d.rows())
	case key.Matches(msg, pageDownKey):
		return d.scroll(d.rows())
	case key.Matches(msg, startKey):
		d.offset = 0
	case key.Matches(msg, endKey):
		d.offset = max(d.offset, d.lastTop())
	case key.Matches(msg, nextFileKey):
		return d.next(fileItem)
	case key.Matches(msg, lastFileKey):
		return d.previous(fileItem)
	case key.Matches(msg, nextHunkKey):
		return d.next(hunkItem)
	case key.Matches(msg, lastHunkKey):
		return d.previous(hunkItem)
	case key.Matches(msg, nextMatchKey):
		return d.nextMatch()
	case key.Matches(msg, lastMatchKey):
		return d.previousMatch()
	}
	return d
}

func (d diff) scroll(by int) diff {
	if by > 0 {
		// After a jump to a short file at the end, the offset can be below the last page.
		d.offset = max(d.offset, min(d.offset+by, d.lastTop()))
	} else {
		d.offset = max(d.offset+by, 0)
	}
	return d
}

// next goes to the next file or hunk, which gets the first row also if less than a page comes after it.
func (d diff) next(kind itemKind) diff {
	for i := d.top(); i < len(d.doc.items); i++ {
		if d.doc.items[i].kind == kind && d.layout.first[i] > d.offset {
			d.offset = d.layout.first[i]
			break
		}
	}
	return d
}

// previous goes to the start of the file or hunk, or to the one before if it is there already.
func (d diff) previous(kind itemKind) diff {
	for i := d.top(); i >= 0; i-- {
		if d.doc.items[i].kind == kind && d.layout.first[i] < d.offset {
			d.offset = d.layout.first[i]
			break
		}
	}
	return d
}

// show scrolls to a row if it is not on the screen, with some rows above it.
func (d diff) show(row int) diff {
	if !d.shows(row) {
		d.offset = min(max(row-d.rows()/3, 0), d.lastTop())
	}
	return d
}

func (d diff) shows(row int) bool { return row >= d.offset && row < d.offset+d.rows() }
