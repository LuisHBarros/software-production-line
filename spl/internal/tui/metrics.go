package tui

import (
	"cmp"
	"context"
	"slices"
	"sort"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// metrics is the screen with the figures about the attempts, and with what is behind them: the attempts, the
// decisions and the interventions.
type metrics struct {
	directory     string
	width, height int

	filter app.MetricsFilter
	found  *app.Metrics // nil until it is read. Its lists have the newest first
	err    error
	picker *filterPicker // nil if no filter is being chosen

	// The number of the last request. An answer to an earlier one comes too late.
	asked int

	sheet  *sheet
	items  []int // the block of each line that can be chosen
	lists  []list
	cursor int // the chosen one of the items
	offset int // the first line on the screen

	inside  bool // the screen is the attempt
	attempt attempt
}

// list is where the items of a box start.
type list struct{ item, line int }

type metricsMsg struct {
	asked int
	found *app.Metrics
	err   error
}

// open starts with the figures of a feature, or with those of the whole project if that is empty.
func (m metrics) open(directory, feature string) (metrics, tea.Cmd) {
	opened := metrics{directory: directory, width: m.width, height: m.height, asked: m.asked, attempt: m.attempt}
	if feature != "" {
		opened.filter.Feature = &feature
	}
	return opened.read()
}

func (m metrics) read() (metrics, tea.Cmd) {
	m.asked++
	m.found, m.err, m.cursor, m.offset = nil, nil, 0, 0
	asked, directory, filter := m.asked, m.directory, m.filter
	return m, func() tea.Msg {
		found, err := app.ReadMetrics(context.Background(), directory, filter)
		if found != nil {
			sortLastStarted(found.Attempts)
			sortNewest(found.Decisions)
			sortNewest(found.Inferred)
		}
		return metricsMsg{asked, found, err}
	}
}

// sortLastStarted has the attempt that started last at the top, because an import adds older ones after newer ones.
// Of those that started at the same time, the one that was added last comes first.
func sortLastStarted(all []app.Attempt) {
	slices.SortFunc(all, func(a, b app.Attempt) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID))
	})
}

// sortNewest is by the time, because a decision is found only when the next loop starts.
func sortNewest(all []app.Intervention) {
	slices.SortStableFunc(all, func(a, b app.Intervention) int { return b.At.Compare(a.At) })
}

func (m metrics) set(msg metricsMsg) metrics {
	if msg.asked != m.asked {
		return m
	}
	m.found, m.err = msg.found, msg.err
	return m.arrange()
}

func (m metrics) resize(width, height int) metrics {
	m.width, m.height = width, height
	m.attempt = m.attempt.resize(width, height)
	return m.arrange()
}

// arrange makes the lines again, for example for another width, with the chosen one on the screen.
func (m metrics) arrange() metrics {
	if m.found == nil {
		return m
	}
	m.sheet, m.items, m.lists = &sheet{width: max(m.width, narrowest)}, nil, nil
	m.addLists()
	if m.cursor == 0 {
		m.offset = 0
		return m
	}
	return m.reveal()
}

// ready says if there are figures to show, and nothing over them.
func (m metrics) ready() bool {
	if m.inside {
		return m.attempt.ready()
	}
	return m.picker == nil && m.err == nil && m.found != nil
}

// problem is the error that the screen shows, if it does.
func (m metrics) problem() error {
	if m.inside {
		return m.attempt.err
	}
	return m.err
}

// rows is what the footer leaves.
func (m metrics) rows() int { return max(m.height-1, 1) }

// chosen is the attempt that enter opens, and nil if there is none on the screen.
func (m metrics) chosen() *app.Attempt {
	if !m.ready() || m.cursor >= len(m.found.Attempts) {
		return nil
	}
	if start, _ := m.span(m.cursor); start < m.offset || start >= m.offset+m.rows() {
		return nil
	}
	return &m.found.Attempts[m.cursor]
}

// span has the lines of an item.
func (m metrics) span(item int) (start, end int) {
	i := m.items[item]
	return m.sheet.starts[i], m.sheet.starts[i] + m.sheet.blocks[i].height
}

// press handles a key. It returns false for one that leaves the screen.
func (m metrics) press(msg tea.KeyPressMsg) (next metrics, cmd tea.Cmd, stays bool) {
	switch {
	case m.inside:
		m.attempt, m.inside = m.attempt.press(msg)
	case m.picker != nil:
		next, cmd = m.pick(msg)
		return next, cmd, true
	case key.Matches(msg, backKey):
		return m, nil, false
	case !m.ready():
	case key.Matches(msg, filterKey):
		m.picker = newFilterPicker(m.found.Choices, m.filter)
	case key.Matches(msg, openKey):
		if chosen := m.chosen(); chosen != nil {
			m.inside = true
			m.attempt, cmd = m.attempt.open(m.directory, *chosen)
			return m, cmd, true
		}
	default:
		return m.navigate(msg), nil, true
	}
	return m, nil, true
}

func (m metrics) navigate(msg tea.KeyPressMsg) metrics {
	switch {
	case key.Matches(msg, upKey):
		return m.up()
	case key.Matches(msg, downKey):
		return m.down()
	case key.Matches(msg, pageUpKey):
		return m.page(-m.rows())
	case key.Matches(msg, pageDownKey):
		return m.page(m.rows())
	case key.Matches(msg, startKey):
		m.cursor, m.offset = 0, 0
	case key.Matches(msg, endKey):
		m.cursor, m.offset = max(len(m.items)-1, 0), m.sheet.lastTop(m.rows())
	case key.Matches(msg, nextHunkKey):
		return m.nextList()
	case key.Matches(msg, lastHunkKey):
		return m.lastList()
	}
	return m
}

// down goes to the next item. It scrolls if the end of the chosen one is not on the screen yet, or if there is no
// other.
func (m metrics) down() metrics {
	if m.cursor+1 < len(m.items) {
		if _, end := m.span(m.cursor); end <= m.offset+m.rows() {
			m.cursor++
			return m.reveal()
		}
	}
	m.offset = min(m.offset+1, m.sheet.lastTop(m.rows()))
	return m
}

// up does the same in the other direction. Above the first item are the figures.
func (m metrics) up() metrics {
	if m.cursor > 0 {
		if start, _ := m.span(m.cursor); start >= m.offset {
			m.cursor--
			return m.reveal()
		}
	}
	m.offset = max(m.offset-1, 0)
	return m
}

// page goes to the item that is this many lines away.
func (m metrics) page(by int) metrics {
	if len(m.items) == 0 {
		m.offset = min(max(m.offset+by, 0), m.sheet.lastTop(m.rows()))
		return m
	}
	start, _ := m.span(m.cursor)
	next := sort.Search(len(m.items), func(i int) bool { at, _ := m.span(i); return at >= start+by })
	if next == len(m.items) {
		m.cursor, m.offset = next-1, m.sheet.lastTop(m.rows())
		return m
	}
	m.cursor = next
	if by < 0 && start+by <= 0 {
		m.offset = 0
		return m
	}
	return m.reveal()
}

// reveal scrolls as little as it can to show the chosen item, and a line more if there is room.
func (m metrics) reveal() metrics {
	m.offset = min(m.offset, m.sheet.lastTop(m.rows()))
	if len(m.items) == 0 {
		return m
	}
	start, end := m.span(m.cursor)
	if m.rows() >= end-start+2 {
		start, end = start-1, end+1
	}
	m.offset = min(max(m.offset, end-m.rows()), start)
	return m
}

// nextList goes to the first item of the next list, with its title at the top if enough comes after it.
func (m metrics) nextList() metrics {
	for _, list := range m.lists {
		if list.item > m.cursor {
			return m.goTo(list)
		}
	}
	return m
}

// lastList goes to the start of the list or, from there, to the one before.
func (m metrics) lastList() metrics {
	for _, list := range slices.Backward(m.lists) {
		if list.item < m.cursor {
			return m.goTo(list)
		}
	}
	m.offset = 0
	return m
}

func (m metrics) goTo(to list) metrics {
	m.cursor, m.offset = to.item, min(to.line, m.sheet.lastTop(m.rows()))
	return m.reveal()
}
