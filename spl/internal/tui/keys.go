package tui

import (
	"slices"
	"strings"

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

	findingsKey = bind("f")
	metricsKey  = bind("m")
	againKey    = bind("r")
	newKey      = bind("n")      // on the home screen
	filterKey   = bind("f")      // on the screen with the metrics
	commitKey   = bind(sendKeys) // while a person types why, or a message
	writeKey    = bind("w")      // in a conversation
	logKey      = bind("l")      // on the home screen
	cancelKey   = bind("x")
	yesKey      = bind("y")
	noKey       = bind("n", "esc")

	pageUpKey    = bind("pgup", "b")
	pageDownKey  = bind("pgdown", "space")
	startKey     = bind("home", "g")
	endKey       = bind("end", "G")
	lastFileKey  = bind("left", "h")
	nextFileKey  = bind("right", "l")
	lastHunkKey  = bind(lastPartKeys)
	nextHunkKey  = bind("tab")
	searchKey    = bind("/")
	nextMatchKey = bind("n")
	lastMatchKey = bind("N")
	viewKey      = bind("s")
	spaceKey     = bind("w")
	pointsKey    = bind("p")
)

func bind(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }

// These are the same in the help of every screen.
const (
	upKeys       = "↑ or k"
	downKeys     = "↓ or j"
	pageUpKeys   = "pgup or b"
	pageDownKeys = "pgdn or space"
	startKeys    = "home or g"
	endKeys      = "end or G"
	lastPartKeys = "shift+tab"
	sendKeys     = "ctrl+s"
	quitKeys     = "q or ctrl+c"

	oneLineUp   = "scroll up"
	oneLineDown = "scroll down"
	onePageUp   = "one page up"
	onePageDown = "one page down"
	toTheStart  = "go to the start"
	toTheEnd    = "go to the end"
	goBack      = "go back"
)

var (
	helpOfHelp = [2]string{"?", "open or close the help"}
	helpOfQuit = [2]string{quitKeys, "quit"}
)

// homeHelp is the text of the help on the home screen: every key, and what it does.
var homeHelp = [][2]string{
	{upKeys, "scroll up, or choose the feature above"},
	{downKeys, "scroll down, or choose the feature below"},
	{"enter", "open the chosen feature, or go on with what is next: a decision, the conversation with the agent, or a session after a question"},
	{"d", "show what the feature changes"},
	{"f", "show what the review found"},
	{"m", "show the metrics of the feature, or of the project"},
	{"n", "start a new feature: its branch, its directory and your request"},
	{"r", "read the status again"},
	{"l", "show the log of the session that spl started"},
	{"esc", "close the help, or go back to the features"},
	helpOfHelp, helpOfQuit,
}

// decisionHelp is the same for the screen with a decision.
var decisionHelp = [][2]string{
	{"a", "approve, and commit what is on the screen"},
	{"c", "ask for changes, with a text. The status is PROPOSED then"},
	{"r", "reject. A plan and requirements need a reason"},
	{"d", "defer a finding or a learning"},
	{upKeys, oneLineUp},
	{downKeys, oneLineDown},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"tab", "next file"},
	{lastPartKeys, "file before"},
	{sendKeys, "commit with the text that you typed"},
	{"esc", "leave the text, or go back. It decides nothing"},
	helpOfHelp, helpOfQuit,
}

// beginningHelp is the same for the screen that asks for the name of a new feature.
var beginningHelp = [][2]string{
	{"enter", "make the branch and the directory, and go on with the request"},
	{"esc", goBack},
	helpOfHelp, helpOfQuit,
}

// followHelp is the same for the screen with the log of a session.
var followHelp = [][2]string{
	{"x", "cancel the session, after a question. y cancels it, and n or esc does not"},
	{upKeys, oneLineUp},
	{downKeys, oneLineDown},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd + ", and follow the log there"},
	{"esc", goBack + ". The session goes on"},
	helpOfHelp,
	{quitKeys, "quit. If the session runs, spl asks first if it should be cancelled"},
}

// talkHelp is the same for the screen with the conversation.
var talkHelp = [][2]string{
	{"enter", "go on: write the request or an answer, let the agent start, or open the decision"},
	{"w", "write to the agent, also before you decide"},
	{sendKeys, "send what you typed"},
	{upKeys, oneLineUp},
	{downKeys, oneLineDown},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"tab", "next message"},
	{lastPartKeys, "message before"},
	{"x", "cancel the agent, after a question. y cancels it, and n or esc does not"},
	{"esc", "leave the text, or go back. The agent goes on"},
	helpOfHelp,
	{quitKeys, "quit. If the agent works, spl asks first if it should be cancelled"},
}

// stepHelp is the same for the screen with the session that is next.
var stepHelp = [][2]string{
	{"y", "start it, with the agent on the screen. No other key does that"},
	{"enter", "look at what is next after the project changed"},
	{"r", "read it again"},
	{"x", "cancel the start, after a question. y cancels it, and n or esc does not"},
	{upKeys, oneLineUp},
	{downKeys, oneLineDown},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"esc", goBack + ". It starts nothing"},
	helpOfHelp, helpOfQuit,
}

// findingsHelp is the same for the screen with the findings.
var findingsHelp = [][2]string{
	{upKeys, "scroll up, or choose the finding or point above"},
	{downKeys, "scroll down, or choose the finding or point below"},
	{"enter", "open the diff at the line of the finding, or take the chosen point"},
	{"p", "choose the point to compare the reviewed commit with"},
	{"esc", goBack},
	helpOfHelp, helpOfQuit,
}

// metricsHelp is the same for the screen with the metrics.
var metricsHelp = [][2]string{
	{upKeys, "scroll up, or choose the line above"},
	{downKeys, "scroll down, or choose the line below"},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"tab", "next list: attempts, decisions, interventions"},
	{lastPartKeys, "start of the list, or the list before"},
	{"enter", "open the chosen attempt, or take the chosen filter"},
	{"f", "filter by feature, risk, stage or model"},
	{"esc", goBack},
	helpOfHelp, helpOfQuit,
}

// attemptHelp is the same for the screen with an attempt.
var attemptHelp = [][2]string{
	{upKeys, oneLineUp},
	{downKeys, oneLineDown},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"tab", "next part: events, Red evidence, log"},
	{lastPartKeys, "part before"},
	{"d", "show what its commits change"},
	{"esc", goBack},
	helpOfHelp, helpOfQuit,
}

// diffHelp is the same for the screen with the diff.
var diffHelp = [][2]string{
	{upKeys, "scroll up, or choose the point above"},
	{downKeys, "scroll down, or choose the point below"},
	{pageUpKeys, onePageUp},
	{pageDownKeys, onePageDown},
	{startKeys, toTheStart},
	{endKeys, toTheEnd},
	{"→ or l", "next file"},
	{"← or h", "start of the file, or the file before"},
	{"tab", "next hunk"},
	{lastPartKeys, "hunk before"},
	{"/", "search. Capitals count if you type one"},
	{"n", "next match"},
	{"N", "match before"},
	{"s", "both versions side by side, or unified"},
	{"w", "ignore changes of spaces, or show them"},
	{"p", "choose the two points to compare"},
	{"enter", "take the chosen point"},
	{"esc", goBack},
	helpOfHelp, helpOfQuit,
}

// findingHelp is the same for the screen with the diff of a finding.
var findingHelp = append([][2]string{
	{"a", "approve the finding, and commit the review"},
	{"r", "reject it"},
	{"d", "defer it"},
	{"enter", "show all of the review, or take the chosen point"},
}, slices.DeleteFunc(slices.Clone(diffHelp), func(line [2]string) bool { return line[0] == "enter" })...)

// hint is a key in the footer.
func hint(name, does string) key.Binding {
	return key.NewBinding(key.WithKeys(name), key.WithHelp(name, does))
}

func (m model) footer(overflows bool) string {
	var hints []key.Binding
	switch {
	case m.follow.asking:
		return questionAbout(m.follow.name(), m.width)
	case m.step.asking:
		return questionAbout(m.step.name(), m.width)
	case m.talk.asking:
		return questionAbout("the agent", m.width)
	case m.talk.stopping && !m.showsTalk():
		return faint.Render(cancellingIt)
	case m.help:
		hints = append(scrollHint(overflows), hint("?", "close"), quitHint)
	case m.following:
		hints = append(m.follow.hints(), helpHint, quitHint)
	case m.deciding, m.decision.writing != nil:
		hints = m.decision.hints(overflows)
	case m.talking:
		hints = m.talk.hints(overflows)
	case m.stepping:
		hints = append(m.step.hints(overflows), helpHint, quitHint)
	case m.beginning:
		hints = m.begin.hints(overflows)
	case m.comparing:
		if m.diff.search.typing {
			return m.diff.search.line(m.width)
		}
		hints = m.diffHints(overflows)
	case m.reviewing:
		hints = append(m.findings.hints(overflows, m.width), helpHint, quitHint)
	case m.measuring:
		hints = append(m.metrics.hints(overflows, m.width), helpHint, quitHint)
	default:
		hints = append(m.homeHints(overflows), helpHint, quitHint)
	}
	return footerOf(hints, m.width)
}

func footerOf(hints []key.Binding, width int) string {
	view := help.New()
	view.Styles = help.Styles{ShortKey: bold, ShortDesc: faint, ShortSeparator: faint, Ellipsis: faint}
	view.SetWidth(width)
	return view.ShortHelpView(hints)
}

// homeHints fit in 60 columns with those for the help and to quit, also with the way back to the features.
// Beside an error a narrow screen has the ones that can help.
func (m model) homeHints(overflows bool) []key.Binding {
	var hints []key.Binding
	wide, failed := m.width >= sideBySide, m.err != nil
	switch {
	case m.choosing():
		hints = append(hints, hint("↑/↓", "choose"), hint("enter", "open"))
	case wide:
		hints = scrollHint(overflows)
	case overflows && (failed || !m.canGoBack()): // else there is no room
		hints = append(hints, hint("↑/↓", "more"))
	}
	if !failed || m.width >= widest {
		hints = append(hints, m.screenHints()...)
	}
	if failed || m.width >= widest {
		hints = append(hints, hint("r", "refresh"))
	}
	if m.canGoBack() {
		where := "features"
		if !wide {
			where = "back"
		}
		hints = append(hints, hint("esc", where))
	}
	return hints
}

// screenHints are the keys that open another screen over the home screen.
func (m model) screenHints() []key.Binding {
	var hints []key.Binding
	if m.canCompare() {
		hints = append(hints, hint("d", "diff"), hint("f", "findings"))
	}
	if m.canMeasure() {
		hints = append(hints, hint("m", "metrics"))
	}
	if m.canBegin() && (m.width >= widest || m.status.Next == nil && len(m.status.Features) == 0) { // else a panel says it, or the help
		hints = append(hints, hint("n", "new"))
	}
	return hints
}

var (
	helpHint = hint("?", "help")
	quitHint = hint("q", "quit")
	// cancelHint is for a session and for a turn.
	cancelHint = hint("x", "cancel")
)

func scrollHint(overflows bool) []key.Binding {
	if !overflows {
		return nil
	}
	return []key.Binding{hint("↑/↓", "scroll")}
}

func (f findings) hints(overflows bool, width int) []key.Binding {
	choose, back := hint("↑/↓", "choose"), hint("esc", "back")
	switch {
	case f.picker != nil:
		return []key.Binding{choose, hint("enter", "take"), back}
	case !f.ready():
		return append(scrollHint(overflows), back)
	}
	hints := []key.Binding{choose}
	if f.chosen() != nil {
		hints = append(hints, hint("enter", "diff"))
	}
	if width >= widest {
		hints = append(hints, hint("p", "point"))
	}
	return append(hints, back)
}

// hints fit in 60 columns, as those of the diff.
func (m metrics) hints(overflows bool, width int) []key.Binding {
	back := hint("esc", "back")
	switch {
	case m.inside:
		return append(m.attempt.hints(overflows), back)
	case m.picker != nil && !m.picker.inside:
		return []key.Binding{hint("↑/↓", "choose"), hint("enter", "values"), back}
	case m.picker != nil:
		return []key.Binding{hint("↑/↓", "choose"), hint("enter", "take"), back}
	case !m.ready():
		return append(scrollHint(overflows), back)
	}
	var hints []key.Binding
	if width >= widest {
		hints = append(hints, hint("↑/↓", "choose"))
	}
	if m.chosen() != nil {
		hints = append(hints, hint("enter", "open"))
	}
	if width >= widest {
		hints = append(hints, hint("tab", "list"))
	}
	return append(hints, hint("f", "filter"), back)
}

func (a attempt) hints(overflows bool) []key.Binding {
	if !a.ready() {
		return scrollHint(overflows)
	}
	hints := []key.Binding{hint("↑/↓", "scroll"), hint("tab", "part")}
	if a.canCompare() {
		hints = append(hints, hint("d", "diff"))
	}
	return hints
}

// diffHints are those of the decision, if there is one beside the diff.
func (m model) diffHints(overflows bool) []key.Binding {
	d := m.diff
	if d.ready() && d.below() > 0 && m.decision.unseen {
		return m.decision.hints(overflows)
	}
	decides := m.decision.valueHints()
	wide, searched := d.width >= widest, d.search.text != ""
	switch {
	case !d.ready() || d.below() == 0 || len(decides) == 0:
		return append(d.hints(overflows), helpHint, quitHint)
	case searched && wide:
		decides = append(decides, hint("n/N", d.search.count()), hint("/", "search"))
	case searched:
		decides = []key.Binding{hint(namesOf(decides), "decide"), hint("n/N", d.search.count())}
	case wide:
		decides = append(decides, hint("enter", "review"), hint("tab", "hunk"), hint("/", "search"))
	}
	return append(decides, hint("esc", "back"), helpHint, quitHint)
}

// namesOf has the keys of some hints, like a/r/d.
func namesOf(hints []key.Binding) string {
	var names []string
	for _, one := range hints {
		names = append(names, one.Help().Key)
	}
	return strings.Join(names, "/")
}

// hints fit in 60 columns with those for the help and to quit. The help has the other keys.
func (d diff) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case d.picker != nil:
		return []key.Binding{hint("↑/↓", "choose"), hint("enter", "take"), back}
	case !d.ready():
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
