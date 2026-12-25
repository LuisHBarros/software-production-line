// Package tui is the terminal interface of spl. It only shows what internal/app says, and has no rule
// of the workflow.
package tui

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// model is the home screen, and the diff that can be over it.
type model struct {
	directory     string
	width, height int

	status *app.Status // nil until it is read, or if that failed
	err    error
	// features is the status that had the features to choose from, for the way back to them.
	features *app.Status
	cursor   int // the chosen one of the features

	help   bool
	offset int // the first line on the screen, if not all of them fit

	comparing bool // the screen is the diff
	diff      diff
}

// New is the app for the project that has this directory.
func New(directory string) tea.Model { return model{directory: directory} }

func (m model) Init() tea.Cmd { return m.read("") }

type statusMsg struct {
	status *app.Status
	err    error
}

// read asks for the status without stopping the app.
func (m model) read(feature string) tea.Cmd {
	return func() tea.Msg {
		status, err := app.ReadStatus(context.Background(), m.directory, feature)
		return statusMsg{status, err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.diff, _ = m.diff.update(msg)
		m = m.scroll(0)
	case statusMsg:
		m.status, m.err = msg.status, msg.err
		if m.status != nil && m.status.Next == nil {
			m.features = m.status
		}
	case tea.KeyPressMsg:
		return m.press(msg)
	default:
		var cmd tea.Cmd
		m.diff, cmd = m.diff.update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) press(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	typing := m.comparing && m.diff.search.typing
	switch {
	case key.Matches(msg, stopKey), key.Matches(msg, quitKey) && !typing:
		return m, tea.Quit
	case key.Matches(msg, helpKey) && !typing, m.help && key.Matches(msg, backKey):
		m.help, m.offset = !m.help, 0
	case m.comparing && !m.help && !m.scrollsLines(msg):
		var cmd tea.Cmd
		m.diff, cmd, m.comparing = m.diff.press(msg)
		m.offset = 0
		return m, cmd
	case key.Matches(msg, upKey):
		return m.move(-1), nil
	case key.Matches(msg, downKey):
		return m.move(1), nil
	case key.Matches(msg, openKey) && m.choosing():
		feature := m.status.Features[m.cursor]
		m.status, m.offset = nil, 0
		return m, m.read(feature)
	case key.Matches(msg, diffKey) && m.canCompare():
		var cmd tea.Cmd
		m.comparing, m.offset = true, 0
		m.diff, cmd = m.diff.open(m.directory, m.status.Feature)
		return m, cmd
	case key.Matches(msg, backKey) && m.canGoBack():
		m.status, m.err = m.features, nil
	}
	return m, nil
}

// move goes to another feature, or scrolls if there is none to choose.
func (m model) move(by int) model {
	if !m.choosing() {
		return m.scroll(by)
	}
	m.cursor = min(max(m.cursor+by, 0), len(m.status.Features)-1)
	return m
}

// scrollsLines says if the arrows scroll an error of the diff, as they do on the home screen.
func (m model) scrollsLines(msg tea.KeyPressMsg) bool {
	return m.diff.err != nil && m.diff.picker == nil && (key.Matches(msg, upKey) || key.Matches(msg, downKey))
}

func (m model) scroll(by int) model {
	lines, _ := m.body()
	m.offset = min(max(m.offset+by, 0), max(len(lines)-m.rows(), 0))
	return m
}

// choosing says if the arrows choose a feature.
func (m model) choosing() bool {
	return !m.help && !m.comparing && m.status != nil && m.status.Next == nil && len(m.status.Features) > 0
}

// canGoBack says if there are features to go back to, from one of them or from an error.
func (m model) canGoBack() bool {
	return !m.help && m.features != nil && (m.err != nil || m.status != nil && m.status != m.features)
}

// canCompare says if there is a feature with points to compare.
func (m model) canCompare() bool {
	return !m.help && m.status != nil && m.status.Next != nil && m.status.Feature != ""
}
