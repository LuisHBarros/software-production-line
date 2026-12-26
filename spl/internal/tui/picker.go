package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// picker chooses two points, one after the other.
type picker struct {
	points []app.Point
	from   int // the first point, or none until it is chosen
	cursor int
	to     int // where the cursor starts for the second point
}

func newPicker(points []app.Point, from, to *app.Point) *picker {
	p := &picker{points: points, from: none}
	// Without an earlier choice they are the first point that can be compared, and the worktree.
	first := slices.IndexFunc(points, func(point app.Point) bool { return point.Problem == "" })
	p.cursor = p.find(from, first)
	p.to = p.find(to, len(points)-1)
	return p
}

// find is the place of a point that was chosen before. HEAD can be another commit by now, and a fix can
// have the name of another one.
func (p *picker) find(chosen *app.Point, otherwise int) int {
	place := none
	if chosen != nil {
		place = slices.Index(p.points, *chosen)
		if place == none {
			place = slices.IndexFunc(p.points, func(point app.Point) bool { return point.Name == chosen.Name })
		}
	}
	if place == none || p.points[place].Problem != "" {
		place = otherwise
	}
	return place
}

// move goes to the next point in a direction that can be compared, if there is one.
func (p picker) move(by int) *picker {
	for i := p.cursor + by; i >= 0 && i < len(p.points); i += by {
		if p.points[i].Problem == "" {
			p.cursor = i
			break
		}
	}
	return &p
}

func (d diff) pick(msg tea.KeyPressMsg) (next diff, cmd tea.Cmd, stays bool) {
	p := *d.picker
	switch {
	case key.Matches(msg, upKey):
		d.picker = p.move(-1)
	case key.Matches(msg, downKey):
		d.picker = p.move(1)
	case key.Matches(msg, openKey) && p.from == none:
		p.from, p.cursor = p.cursor, p.to
		d.picker = &p
	case key.Matches(msg, openKey):
		d.from, d.to, d.finding, d.picker = &p.points[p.from], &p.points[p.cursor], nil, nil
		d.doc, d.layout = nil, nil
		next, cmd = d.readFiles()
		return next, cmd, true
	case key.Matches(msg, backKey) && p.from != none:
		p.from, p.to, p.cursor = none, p.cursor, p.from
		d.picker = &p
	case key.Matches(msg, backKey):
		d.picker = nil
		if d.from == nil {
			return d, nil, false
		}
		if d.doc == nil { // there was an error instead of a diff
			next, cmd = d.readFiles()
			return next, cmd, true
		}
	}
	return d, nil, true
}

// panel also says in which line of its box the chosen point ends.
func (p *picker) panel(width int) (panel, int) {
	title, lines := "Compare from", []string{}
	if p.from != none {
		title = "Compare to"
		lines = append(app.Wrap("From "+nameOf(p.points[p.from]), width), "")
	}
	chosen := 0
	for i, point := range p.points {
		mark, name := "  ", nameOf(point)
		if i == p.cursor {
			mark = "> "
		}
		if point.Problem == "" {
			lines = append(lines, entry(accent, mark, name, width)...)
		} else {
			lines = append(lines, entry(accent, mark, name+": cannot be compared", width)...)
			for _, line := range entry(faint, "    ", point.Problem, width) {
				lines = append(lines, faint.Render(line))
			}
		}
		if i == p.cursor {
			chosen = len(lines)
		}
	}
	return panel{title, lines}, chosen
}

// nameOf has the start of the SHA too, because two fixes can have the same label.
func nameOf(point app.Point) string {
	return strings.TrimSpace(point.Label + " " + shortSHA(point))
}

func shortSHA(point app.Point) string { return point.SHA[:min(len(point.SHA), 7)] }
