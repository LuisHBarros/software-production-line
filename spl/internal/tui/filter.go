package tui

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// filterNames are what the attempts can be filtered by, in the order of valuesOf.
var filterNames = []string{"feature", "risk", "stage", "model"}

// valuesOf are the parts of a filter. Nil lets every value through, and an empty one only the unknown ones.
func valuesOf(filter *app.MetricsFilter) []**string {
	return []**string{&filter.Feature, &filter.Risk, &filter.Stage, &filter.Model}
}

// filterValue says what a part of a filter lets through.
func filterValue(value *string, name string) string {
	switch {
	case value == nil:
		return "every " + name
	case *value == "":
		return "unknown " + name
	}
	return *value
}

// filterTexts has every part of a filter, with its name if the value does not say it.
func filterTexts(filter app.MetricsFilter) []string {
	var parts []string
	for i, value := range valuesOf(&filter) {
		text := filterValue(*value, filterNames[i])
		if *value != nil && **value != "" {
			text = filterNames[i] + " " + text
		}
		parts = append(parts, text)
	}
	return parts
}

// filterPicker chooses one of the filters, and then its value.
type filterPicker struct {
	filter  app.MetricsFilter
	choices [][]*string // of each filter. The first one lets every value through
	field   int         // the chosen filter
	inside  bool        // its values are on the screen
	cursor  int         // the chosen one of them
}

func newFilterPicker(choices app.Choices, filter app.MetricsFilter) *filterPicker {
	p := &filterPicker{filter: filter}
	now := valuesOf(&filter)
	for i, values := range [][]string{choices.Features, choices.Risks, choices.Stages, choices.Models} {
		// Nobody may have worked on the feature of the filter yet.
		if chosen := *now[i]; chosen != nil && !slices.Contains(values, *chosen) {
			values = append([]string{*chosen}, values...)
		}
		all := []*string{nil}
		for _, value := range values {
			all = append(all, &value)
		}
		p.choices = append(p.choices, all)
	}
	return p
}

// now is the place of the value that the filter has.
func (p filterPicker) now() int {
	value := *valuesOf(&p.filter)[p.field]
	return slices.IndexFunc(p.choices[p.field], func(choice *string) bool {
		return choice == value || choice != nil && value != nil && *choice == *value
	})
}

func (p filterPicker) move(by int) *filterPicker {
	if p.inside {
		p.cursor = min(max(p.cursor+by, 0), len(p.choices[p.field])-1)
	} else {
		p.field = min(max(p.field+by, 0), len(filterNames)-1)
	}
	return &p
}

func (m metrics) pick(msg tea.KeyPressMsg) (metrics, tea.Cmd) {
	p := *m.picker
	switch {
	case key.Matches(msg, upKey):
		m.picker = p.move(-1)
	case key.Matches(msg, downKey):
		m.picker = p.move(1)
	case key.Matches(msg, openKey) && !p.inside:
		p.inside, p.cursor = true, p.now()
		m.picker = &p
	case key.Matches(msg, openKey):
		*valuesOf(&m.filter)[p.field] = p.choices[p.field][p.cursor]
		m.picker = nil
		return m.read()
	case key.Matches(msg, backKey) && p.inside:
		p.inside = false
		m.picker = &p
	case key.Matches(msg, backKey):
		m.picker = nil
	}
	return m, nil
}

// panel also says in which line of its box the chosen one ends.
func (p *filterPicker) panel(width int) (panel, int) {
	title, texts, cursor := "Filter by", []string{}, p.field
	if p.inside {
		title, cursor = "Filter by "+filterNames[p.field], p.cursor
		for _, value := range p.choices[p.field] {
			texts = append(texts, filterValue(value, filterNames[p.field]))
		}
	} else {
		texts = filterTexts(p.filter)
	}
	var lines []string
	chosen := 0
	for i, text := range texts {
		lines = append(lines, entry(accent, markOf(i == cursor), text, width)...)
		if i == cursor {
			chosen = len(lines)
		}
	}
	return panel{title, lines}, chosen
}
