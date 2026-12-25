package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// search is a text to look for in the lines of a diff and the names of its files.
type search struct {
	input  textinput.Model
	typing bool

	text    string // empty if there is no search
	matches []match
	match   int // the one that the person is at, or none
}

// match is a place in the text of an item.
type match struct{ item, start, end int }

func newSearch() search { return search{input: newInput(), match: none} }

// in has the matches in a document. Capitals count only if the text has one.
func (s search) in(doc *document) []match {
	if s.text == "" {
		return nil
	}
	pattern := regexp.QuoteMeta(s.text)
	if strings.ToLower(s.text) == s.text {
		pattern = "(?i)" + pattern
	}
	expression, err := regexp.Compile(pattern)
	if err != nil { // a text that is not UTF-8
		return nil
	}
	var matches []match
	for i, item := range doc.items {
		if item.kind == hunkItem {
			continue // its title is a line that is somewhere else
		}
		text := item.text
		if item.kind == lineItem {
			text = doc.lineOf(item).Text
		}
		for _, place := range expression.FindAllStringIndex(text, -1) {
			matches = append(matches, match{i, place[0], place[1]})
		}
	}
	return matches
}

// firstIn is the first match in an item or, without one, in what comes after it.
func (s search) firstIn(item int) int {
	first, _ := slices.BinarySearchFunc(s.matches, item, func(m match, item int) int { return m.item - item })
	return first
}

func newInput() textinput.Model {
	input := textinput.New()
	input.Prompt = "/"
	input.SetStyles(textinput.Styles{Focused: textinput.StyleState{Prompt: bold}})
	return input
}

func (d diff) typeSearch(msg tea.KeyPressMsg) (diff, tea.Cmd) {
	switch {
	case key.Matches(msg, backKey):
		d.search.typing = false
		return d, nil
	case key.Matches(msg, openKey):
		d.search.typing = false
		d.search.text, d.search.match = d.search.input.Value(), none
		d.search.matches = d.search.in(d.doc)
		return d.nextMatch(), nil
	}
	var cmd tea.Cmd
	d.search.input, cmd = d.search.input.Update(msg)
	return d, cmd
}

// nextMatch goes on from the match that the person is at or, if they scrolled away, from the top of the
// screen. After the last one comes the first.
func (d diff) nextMatch() diff {
	next := d.search.match + 1
	if !d.atMatch() {
		next = max(slices.IndexFunc(d.search.matches, func(m match) bool { return d.rowOf(m) >= d.offset }), 0)
	}
	return d.goTo(next)
}

func (d diff) previousMatch() diff {
	previous := d.search.match - 1
	if !d.atMatch() {
		previous = none
		for i, m := range d.search.matches {
			if d.rowOf(m) < d.offset {
				previous = i
			}
		}
	}
	return d.goTo(previous)
}

func (d diff) atMatch() bool {
	return d.search.match != none && d.shows(d.rowOf(d.search.matches[d.search.match]))
}

func (d diff) rowOf(m match) int { return d.layout.first[m.item] + d.layout.partAt(m.item, m.start) }

func (d diff) goTo(i int) diff {
	count := len(d.search.matches)
	if count == 0 {
		return d
	}
	d.search.match = (i + count) % count
	return d.show(d.rowOf(d.search.matches[d.search.match]))
}

// count says at which match the person is, if they are at one.
func (s search) count() string {
	switch {
	case len(s.matches) == 0:
		return "no match"
	case s.match == none:
		return fmt.Sprintf("%d found", len(s.matches))
	}
	return fmt.Sprintf("%d of %d", s.match+1, len(s.matches))
}

// line is the footer while the person types the text.
func (s search) line(width int) string {
	hints := "  " + bold.Render("enter") + faint.Render(" search • ") + bold.Render("esc") + faint.Render(" cancel")
	s.input.SetWidth(max(width-lipgloss.Width(hints)-len("/ "), 1))
	return s.input.View() + hints
}
