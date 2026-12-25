package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// between separates the two versions that are beside each other.
const between = " │ "

// ready says if there is a diff to show, and nothing over it.
func (d diff) ready() bool { return d.picker == nil && d.err == nil && d.doc != nil }

// body is the screen while there is no diff: all lines, and the one with the chosen point.
func (d diff) body(width int) (lines []string, chosen int) {
	switch {
	case d.picker != nil:
		panel, chosen := d.picker.panel(inner(width))
		return panel.draw(width), chosen
	case d.err != nil:
		return errorPanel(d.err, inner(width)).draw(width), 0
	}
	return []string{faint.Render("Reading the diff…")}, 0
}

// view is the screen without the footer: what is compared, the file, a line, and the rows that fit.
func (d diff) view() string {
	width := d.columns()
	file := "Nothing differs"
	var rows []string
	if len(d.layout.rows) > 0 {
		at := d.doc.items[d.top()].file
		count := fmt.Sprintf("%d/%d ", at+1, len(d.doc.files))
		path := shorten(app.Visible(d.doc.files[at].Path()), width-len(count))
		file = faint.Render(count) + accent.Render(path)
		for _, row := range d.layout.rows[d.offset:min(d.offset+d.rows(), len(d.layout.rows))] {
			rows = append(rows, d.draw(row))
		}
	}
	points := ansi.Truncate(nameOf(*d.from)+" → "+nameOf(*d.to), width, "…")
	lines := append([]string{bold.Render(points), file, d.rule(width)}, rows...)
	return strings.Join(lines, "\n") + strings.Repeat("\n", d.rows()-len(rows))
}

// rule is the line above the diff, which says how it is shown.
func (d diff) rule(width int) string {
	view := "unified"
	if d.beside() {
		view = "side by side"
	} else if d.split {
		view = fmt.Sprintf("unified: side by side needs %d columns", widest)
	}
	if d.finding != nil {
		id := d.finding.ID
		if d.finding.Stale != "" {
			id += " stale"
		}
		view = id + " · " + view
	}
	if d.ignoreSpace {
		view += " · spaces ignored"
	}
	if d.search.text != "" {
		view += " · " + strconv.Quote(d.search.text)
	}
	rule := ansi.Truncate("── "+view+" ", width, "…")
	return faint.Render(rule + strings.Repeat("─", max(width-lipgloss.Width(rule), 0)))
}

// shorten leaves out the start of a path that is too long, because its end says more.
func shorten(path string, width int) string {
	if longer := lipgloss.Width(path) - width; longer > 0 {
		return ansi.TruncateLeft(path, longer+1, "…")
	}
	return path
}

func (d diff) draw(r row) string {
	if r.left == none || d.doc.items[r.left].kind == lineItem {
		if d.beside() {
			return d.side(r.left, r.part, d.layout.oldWidth, false) + faint.Render(between) +
				d.side(r.right, r.part, d.layout.newWidth, true)
		}
		return d.unified(r)
	}
	switch d.doc.items[r.left].kind {
	case fileItem:
		return d.text(r.left, r.part, accent)
	case hunkItem:
		return d.text(r.left, r.part, faint)
	}
	return ""
}

func (d diff) unified(r row) string {
	line := d.doc.lineOf(d.doc.items[r.left])
	style := signStyle(line.Sign)
	gutter := strings.Repeat(" ", 2*(d.doc.digits+1)+len("+ "))
	if r.part == 0 {
		gutter = fmt.Sprintf("%*s %*s %s ", d.doc.digits, number(line.Old), d.doc.digits, number(line.New), line.Sign)
	}
	return d.gutter(r.left, r.part, gutter, style) + d.text(r.left, r.part, plain)
}

// gutter is what comes before a line. The one of the finding has a mark.
func (d diff) gutter(i, part int, text string, style lipgloss.Style) string {
	if i == d.found && part == 0 {
		text, style = strings.TrimSuffix(text, " ")+">", accent
	}
	return style.Render(text)
}

// side is a line of one version, as wide as its half of the screen.
func (d diff) side(i, part, width int, isNew bool) string {
	blank := strings.Repeat(" ", d.doc.digits+len(" + "))
	if i == none {
		return blank + strings.Repeat(" ", width)
	}
	line := d.doc.lineOf(d.doc.items[i])
	gutter := blank
	if part == 0 {
		at := line.Old
		if isNew {
			at = line.New
		}
		gutter = fmt.Sprintf("%*s %s ", d.doc.digits, number(at), line.Sign)
	}
	start, end := d.layout.span(d.doc, i, part)
	space := strings.Repeat(" ", max(width-ansi.StringWidth(d.doc.items[i].text[start:end]), 0))
	return d.gutter(i, part, gutter, signStyle(line.Sign)) + d.text(i, part, plain) + space
}

func number(line int) string {
	if line == 0 {
		return ""
	}
	return fmt.Sprint(line)
}

func signStyle(sign string) lipgloss.Style {
	switch sign {
	case "-":
		return removed
	case "+":
		return inserted
	}
	return faint
}

// text is a part of an item with its colors and the matches of the search.
func (d diff) text(i, partOfItem int, style lipgloss.Style) string {
	item := d.doc.items[i]
	start, end := d.layout.span(d.doc, i, partOfItem)
	var out strings.Builder
	for at := start; at < end; {
		until, style := d.doc.styleAt(item, at, style)
		until, style = d.search.mark(i, at, min(until, end), style)
		out.WriteString(style.Render(item.text[at:until]))
		at = until
	}
	return out.String()
}

// styleAt is the style at a place in an item, and where it ends. What comes after the code is faint, and
// what has no color gets the other style. A line can have thousands of parts, so it does not go through
// them.
func (d *document) styleAt(i item, at int, other lipgloss.Style) (until int, style lipgloss.Style) {
	if i.kind != lineItem {
		return len(i.text), other
	}
	code := len(d.lineOf(i).Text)
	if at >= code {
		return len(i.text), faint
	}
	parts := d.colorsOf(hunkID{i.file, i.hunk})[i.line]
	next, _ := slices.BinarySearchFunc(parts, at+1, func(p part, place int) int { return p.end - place })
	if next < len(parts) {
		return parts[next].end, parts[next].style
	}
	return code, other
}

// mark changes the style at a place if a match is there. The piece ends where the match starts or ends.
func (s search) mark(item, at, until int, style lipgloss.Style) (int, lipgloss.Style) {
	i, _ := slices.BinarySearchFunc(s.matches, match{item: item, end: at + 1}, func(a, b match) int {
		return cmp.Or(a.item-b.item, a.end-b.end)
	})
	if i == len(s.matches) || s.matches[i].item != item {
		return until, style
	}
	m := s.matches[i]
	switch {
	case at < m.start:
		return min(until, m.start), style
	case i == s.match:
		return min(until, m.end), markedHere
	}
	return min(until, m.end), marked
}
