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
	stopKey = bind("ctrl+c") // also quits while a person types
	diffKey = bind("d")

	pageUpKey    = bind("pgup", "b")
	pageDownKey  = bind("pgdown", "space")
	startKey     = bind("home", "g")
	endKey       = bind("end", "G")
	lastFileKey  = bind("left", "h")
	nextFileKey  = bind("right", "l")
	lastHunkKey  = bind("shift+tab")
	nextHunkKey  = bind("tab")
	searchKey    = bind("/")
	nextMatchKey = bind("n")
	lastMatchKey = bind("N")
	viewKey      = bind("s")
	spaceKey     = bind("w")
	pointsKey    = bind("p")
)

func bind(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }

// homeHelp is the text of the help on the home screen: every key, and what it does.
var homeHelp = [][2]string{
	{"↑ or k", "scroll up, or choose the feature above"},
	{"↓ or j", "scroll down, or choose the feature below"},
	{"enter", "open the chosen feature"},
	{"d", "show what the feature changes"},
	{"esc", "close the help, or go back to the features"},
	{"?", "open or close the help"},
	{"q or ctrl+c", "quit"},
}

// diffHelp is the same for the screen with the diff.
var diffHelp = [][2]string{
	{"↑ or k", "scroll up, or choose the point above"},
	{"↓ or j", "scroll down, or choose the point below"},
	{"pgup or b", "one page up"},
	{"pgdn or space", "one page down"},
	{"home or g", "go to the start"},
	{"end or G", "go to the end"},
	{"→ or l", "next file"},
	{"← or h", "start of the file, or the file before"},
	{"tab", "next hunk"},
	{"shift+tab", "hunk before"},
	{"/", "search. Capitals count if you type one"},
	{"n", "next match"},
	{"N", "match before"},
	{"s", "both versions side by side, or unified"},
	{"w", "ignore changes of spaces, or show them"},
	{"p", "choose the two points to compare"},
	{"enter", "take the chosen point"},
	{"esc", "go back"},
	{"?", "open or close the help"},
	{"q or ctrl+c", "quit"},
}

// hint is a key in the footer.
func hint(name, does string) key.Binding {
	return key.NewBinding(key.WithKeys(name), key.WithHelp(name, does))
}

func (m model) footer(overflows bool) string {
	var hints []key.Binding
	switch {
	case m.help:
		hints = append(scrollHint(overflows), hint("?", "close"), quitHint)
	case m.comparing:
		if m.diff.search.typing {
			return m.diff.search.line(m.width)
		}
		hints = append(m.diff.hints(overflows), helpHint, quitHint)
	default:
		if m.choosing() {
			hints = append(hints, hint("↑/↓", "choose"), hint("enter", "open"))
		} else {
			hints = scrollHint(overflows)
		}
		if m.canCompare() {
			hints = append(hints, hint("d", "diff"))
		}
		if m.canGoBack() {
			hints = append(hints, hint("esc", "features"))
		}
		hints = append(hints, helpHint, quitHint)
	}
	view := help.New()
	view.Styles = help.Styles{ShortKey: bold, ShortDesc: faint, ShortSeparator: faint, Ellipsis: faint}
	view.SetWidth(m.width)
	return view.ShortHelpView(hints)
}

var (
	helpHint = hint("?", "help")
	quitHint = hint("q", "quit")
)

func scrollHint(overflows bool) []key.Binding {
	if !overflows {
		return nil
	}
	return []key.Binding{hint("↑/↓", "scroll")}
}

// hints fit in 60 columns with those for the help and to quit. The help has the other keys.
func (d diff) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case d.picker != nil:
		return []key.Binding{hint("↑/↓", "choose"), hint("enter", "take"), back}
	case d.doc == nil:
		return append(scrollHint(overflows), hint("p", "points"), back)
	case d.search.text != "":
		return []key.Binding{hint("n/N", d.search.count()), hint("/", "search"), back}
	}
	hints := []key.Binding{hint("←/→", "file"), hint("tab", "hunk"), hint("/", "search")}
	if d.width >= widest {
		hints = append(hints, hint("s", "view"), hint("w", "spaces"), hint("p", "points"))
	}
	return append(hints, back)
}

var (
	bold   = lipgloss.NewStyle().Bold(true)
	faint  = lipgloss.NewStyle().Faint(true)
	accent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan)
	good   = lipgloss.NewStyle().Foreground(lipgloss.Green)
	bad    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red)
)
