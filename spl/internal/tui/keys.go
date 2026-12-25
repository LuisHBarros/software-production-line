package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
)

// The keys of the app. The footer shows the ones that do something now.
var (
	upKey   = bind("up", "k")
	downKey = bind("down", "j")
	openKey = bind("enter")
	backKey = bind("esc")
	helpKey = bind("?")
	quitKey = bind("q", "ctrl+c")
)

func bind(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }

// helpLines is the text of the help: every key, and what it does.
var helpLines = [][2]string{
	{"↑ or k", "scroll up, or choose the feature above"},
	{"↓ or j", "scroll down, or choose the feature below"},
	{"enter", "open the chosen feature"},
	{"esc", "close the help, or go back to the features"},
	{"?", "open or close the help"},
	{"q or ctrl+c", "quit"},
}

// hint is a key in the footer.
func hint(name, does string) key.Binding {
	return key.NewBinding(key.WithKeys(name), key.WithHelp(name, does))
}

func (m model) footer(overflows bool) string {
	var hints []key.Binding
	if m.choosing() {
		hints = append(hints, hint("↑/↓", "choose"), hint("enter", "open"))
	} else if overflows {
		hints = append(hints, hint("↑/↓", "scroll"))
	}
	if m.canGoBack() {
		hints = append(hints, hint("esc", "features"))
	}
	if m.help {
		hints = append(hints, hint("?", "close"))
	} else {
		hints = append(hints, hint("?", "help"))
	}
	hints = append(hints, hint("q", "quit"))

	view := help.New()
	view.Styles = help.Styles{ShortKey: bold, ShortDesc: faint, ShortSeparator: faint, Ellipsis: faint}
	view.SetWidth(m.width)
	return view.ShortHelpView(hints)
}

var (
	bold   = lipgloss.NewStyle().Bold(true)
	faint  = lipgloss.NewStyle().Faint(true)
	accent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan)
	good   = lipgloss.NewStyle().Foreground(lipgloss.Green)
	bad    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red)
)
