package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// Follow is the app with the log of a session on the screen. The feature is its directory from the root of the project,
// or empty if it is about none.
func Follow(directory, feature string, one *app.Session) tea.Model {
	m := model{directory: directory}
	m, m.first = m.watch(feature, one)
	return m
}

// watch opens the log of a session that has just started. The app follows it from then on, whatever is on the screen.
func (m model) watch(feature string, one *app.Session) (model, tea.Cmd) {
	m.following, m.offset = true, 0
	m.follow = follow{width: m.follow.width, height: m.follow.height, session: one, follower: app.Follow(m.directory, feature, one)}
	m.follow = m.follow.arrange()
	return m, m.follow.listen()
}

// follow is the screen with the log of a session, and the session itself: it runs until somebody cancels it, also
// while another screen is over it.
type follow struct {
	width, height int
	session       *app.Session // the last one that the app started, or nil
	follower      *app.Follower

	task, stage string // of the last entry
	since       string // when that session started
	lines       []logLine
	size        int  // of their texts
	cut         bool // the first ones are gone
	ending      *app.Ending

	asking   bool  // the question if the session should be cancelled is on the screen
	stopping bool  // the answer was yes
	stopped  bool  // that is done, as far as it was possible
	problem  error // what of the session is still there

	sheet  *sheet
	offset int // the first line of the sheet on the screen
	next   int // the line where the part with the next steps starts
}

// logLine is a line of the log. Only the first one of an entry has a time.
type logLine struct {
	at, mark, text string
	kind           app.EntryKind
}

// newsMsg has what happened in a session.
type newsMsg struct {
	session *app.Session
	entries []app.Entry
	ending  *app.Ending
}

// stoppedMsg says that nothing of a session is left, or why something is.
type stoppedMsg struct {
	session *app.Session
	problem error
	ending  *app.Ending // as it is now, or nil if the last entries are still to come
}

const (
	// longestLog is how much the screen keeps. The log of the attempt has everything.
	longestLog = 4 << 20
	// aboutALine is what a line takes without its text.
	aboutALine = 200
	// timeWidth is the width of the time before each line.
	timeWidth = len("15:04:05 ")
)

func (f follow) listen() tea.Cmd {
	session, follower := f.session, f.follower
	return func() tea.Msg {
		entries, ending := follower.Next(context.Background())
		return newsMsg{session, entries, ending}
	}
}

// setNews adds what happened, and asks for more.
func (m model) setNews(msg newsMsg) (model, tea.Cmd) {
	if msg.session != m.follow.session {
		return m, nil
	}
	m.follow = m.follow.add(msg.entries)
	if msg.ending == nil {
		return m, m.follow.listen()
	}
	m.follow = m.follow.end(msg.ending)
	if m.isCovered() {
		return m, nil // the way back reads the status
	}
	return m.read(m.wanted)
}

// logLooks has the mark and the style of each kind of entry. The others have none.
var logLooks = map[app.EntryKind]struct {
	mark  string
	style lipgloss.Style
}{
	app.EntrySession:  {"", bold},
	app.EntryTool:     {"· ", faint},
	app.EntryQuestion: {"? ", accent},
	app.EntryRed:      {"✓ ", good},
	app.EntryAccepted: {"✓ ", good},
	app.EntryWarning:  {"! ", accent},
	app.EntryFailure:  {"✗ ", bad},
	app.EntryMissed:   {"", faint},
	app.EntryLog:      {"", faint},
}

// add puts entries at the end of the log. Who reads the end goes on reading it, and who reads further up stays there.
func (f follow) add(entries []app.Entry) follow {
	atEnd := f.atEnd()
	for _, entry := range entries {
		at := entry.At.Local().Format("15:04:05")
		if entry.Kind == app.EntrySession {
			f.since = at
		}
		f.task, f.stage = entry.Task, entry.Stage
		for i, text := range entry.Lines {
			line := logLine{at: at, mark: logLooks[entry.Kind].mark, text: text, kind: entry.Kind}
			if i > 0 {
				line.at, line.mark = "", strings.Repeat(" ", lipgloss.Width(line.mark))
			}
			f.lines = append(f.lines, line)
			f.size += line.size()
			f.sheet.add(line.draws(f.sheet.width))
		}
	}
	if f.size > 2*longestLog {
		f = f.shorten()
	}
	if atEnd {
		f.offset = f.sheet.lastTop(f.rows())
	}
	return f
}

// shorten takes the first lines away. The one at the top of the screen stays there, if it is still in the log.
func (f follow) shorten() follow {
	gone := 0
	for ; f.size > longestLog; gone++ {
		f.size -= f.lines[gone].size()
	}
	top := f.sheet.at(f.offset) - gone
	if !f.cut {
		top++ // the line that says so
	}
	f.lines, f.cut, f.sheet = slices.Clone(f.lines[gone:]), true, nil
	f = f.arrange()
	f.offset = f.startOf(top)
	return f
}

func (l logLine) size() int { return aboutALine + len(l.text) }

// draws is a line in the sheet: its height, and how it is drawn.
func (l logLine) draws(width int) (height int, draw func(chosen bool) []string) {
	before := timeWidth + lipgloss.Width(l.mark)
	room := max(width-before, 1)
	return len(breaks(l.text, room)) + 1, func(bool) []string {
		lines, style := broken(l.text, room), logLooks[l.kind].style
		for i, line := range lines {
			lines[i] = strings.Repeat(" ", before) + style.Render(line)
			if i == 0 {
				lines[i] = faint.Render(l.at) + strings.Repeat(" ", timeWidth-len(l.at)) + style.Render(l.mark+line)
			}
		}
		return lines
	}
}

func (f follow) end(ending *app.Ending) follow {
	atEnd := f.atEnd()
	f.ending, f.asking = ending, false
	if !f.stopped {
		f.problem = ending.Problem
	}
	f = f.arrange()
	if atEnd {
		f.offset = min(f.next, f.sheet.lastTop(f.rows()))
	}
	return f
}

// setStopped takes the answer to a cancel, which can come before the last entries.
func (f follow) setStopped(msg stoppedMsg) follow {
	if msg.session != f.session {
		return f
	}
	f.stopping, f.stopped, f.problem = false, true, msg.problem
	if f.ending != nil && msg.ending != nil {
		f.ending = msg.ending
	}
	return f.arrange()
}

func (f follow) resize(width, height int) follow {
	f.width, f.height = width, height
	if f.session == nil {
		return f
	}
	atEnd := f.atEnd()
	f = f.arrange()
	if atEnd {
		f.offset = f.sheet.lastTop(f.rows())
	}
	return f
}

// arrange makes the lines again, with the same one at the top.
func (f follow) arrange() follow {
	before := f.sheet
	f.sheet = &sheet{width: max(f.width, narrowest)}
	if f.cut {
		f.sheet.lines(faintLines([]string{"The start of the log is only in the metrics"})...)
	}
	for _, line := range f.lines {
		f.sheet.add(line.draws(f.sheet.width))
	}
	f.next = f.sheet.height
	if f.ending != nil {
		f.addEnding()
	}
	if before != nil && before.width != f.sheet.width {
		f.offset = f.startOf(before.at(f.offset))
	}
	f.offset = min(f.offset, f.sheet.lastTop(f.rows()))
	return f
}

// startOf is the first line of a block in the sheet, which is empty before the first entry.
func (f follow) startOf(block int) int {
	if len(f.sheet.starts) == 0 {
		return 0
	}
	return f.sheet.starts[min(max(block, 0), len(f.sheet.starts)-1)]
}

// addEnding adds what a person can do now.
func (f follow) addEnding() {
	s, width := f.sheet, inner(f.sheet.width)
	s.box("What to do now", func() {
		s.lines(entry(f.outcome(), "", f.ending.Text, width)...)
		if f.problem != nil { // before the steps, which are for when nothing changes files any more
			s.lines(entry(bad, "✗ ", f.problem.Error()+". x ends them", width)...)
		}
		for _, step := range f.ending.Steps {
			s.lines(entry(faint, "- ", step, width)...)
		}
		if f.ending.Missed != nil {
			s.lines(entry(bad, "! ", "This run is not in the metrics, or not all of it: "+f.ending.Missed.Error(), width)...)
		}
	})
}

// outcome is the style for how the session ended.
func (f follow) outcome() lipgloss.Style {
	switch {
	case f.wentWell():
		return good
	case f.ending.Outcome == "CANCELLED":
		return accent
	}
	return bad
}

func (f follow) wentWell() bool { return f.ending.Outcome == "DONE" || f.ending.Outcome == "LIMIT" }

// rows is what the title and the footer leave for the log.
func (f follow) rows() int { return max(f.height-2, 1) }

func (f follow) atEnd() bool { return f.sheet == nil || f.offset >= f.sheet.lastTop(f.rows()) }

// name is what runs, or what ran last.
func (f follow) name() string {
	switch {
	case f.task+f.stage != "":
		return strings.TrimSpace(f.task + " " + f.stage)
	case f.session.IsLoop():
		return "the loop"
	}
	return "the session"
}

// startOfLine is the same with a capital letter.
func (f follow) startOfLine() string { return strings.ToUpper(f.name()[:1]) + f.name()[1:] }

// runs says if something of the session is still there that a cancel can end. After one that could not end it there is
// no point in asking again before the app ends.
func (f follow) runs() bool {
	return f.session != nil && (f.ending == nil || f.problem != nil && !f.stopped)
}

// canCancel is the same for the key that cancels, which can try it again.
func (f follow) canCancel() bool {
	return f.session != nil && !f.stopping && (f.ending == nil && !f.stopped || f.problem != nil)
}

// state is one line about the session.
func (f follow) state() (mark, text string, style lipgloss.Style) {
	switch {
	case f.stopping:
		return "● ", "Cancelling " + f.name() + "…", accent
	case f.ending == nil && f.since == "":
		return "● ", f.startOfLine() + " starts", accent
	case f.ending == nil:
		return "● ", f.startOfLine() + " is running since " + f.since, accent
	case f.wentWell():
		return "✓ ", f.ending.Text, good
	}
	return "✗ ", f.ending.Text, f.outcome()
}

// press handles a key. It returns false for one that leaves the screen.
func (f follow) press(msg tea.KeyPressMsg) (next follow, stays bool) {
	switch {
	case key.Matches(msg, backKey):
		return f, false
	case key.Matches(msg, cancelKey) && f.canCancel():
		f.asking = true
	default:
		f.offset = f.sheet.scrolled(f.offset, f.rows(), msg)
	}
	return f, true
}

func (f follow) view() string {
	mark, text, style := f.state()
	title := ansi.Truncate(style.Render(mark)+bold.Render(text), max(f.width, narrowest), "…")
	if len(f.lines) == 0 && f.ending == nil {
		return title + strings.Repeat("\n", f.rows())
	}
	return title + "\n" + f.sheet.view(f.offset, f.rows(), none)
}

// questionAbout is the footer while the app asks if it should cancel something.
func questionAbout(name string, width int) string {
	asks := "Cancel " + name + "? "
	return bold.Render(asks) + footerOf([]key.Binding{hint("y", "cancel it"), hint("n", "go on")}, width-lipgloss.Width(asks))
}

// about is what the home screen says about the session, in one line and with the key for its log.
func (f follow) about(width int) []string {
	mark, text, style := f.state()
	const shows = " • l log"
	text = ansi.Truncate(text, max(width-lipgloss.Width(mark+shows), 0), "…")
	return []string{style.Render(mark) + text + faint.Render(" • ") + bold.Render("l") + faint.Render(" log")}
}

// hints fit in 60 columns with those for the help and to quit.
func (f follow) hints() []key.Binding {
	var hints []key.Binding
	if f.canCancel() {
		hints = append(hints, cancelHint)
	}
	return append(hints, hint("↑/↓", "scroll"), hint("esc", "back"))
}

// answer handles a key while the question is on the screen. Only two of them answer it, whatever else a person types.
func (m model) answer(msg tea.KeyPressMsg) (model, tea.Cmd) {
	yes := key.Matches(msg, yesKey)
	switch {
	case !yes && !key.Matches(msg, noKey):
	case m.step.asking:
		return m.answerStep(yes)
	case m.talk.asking:
		return m.answerTalk(yes)
	case !yes:
		m.follow.asking = false
	default:
		return m.cancel()
	}
	return m, nil
}

// cancel ends the session, and shows how it ends.
func (m model) cancel() (model, tea.Cmd) {
	m.follow.asking, m.follow.stopping = false, true
	m.following, m.help, m.offset = true, false, 0
	session, follower := m.follow.session, m.follow.follower
	return m, func() tea.Msg { return stoppedMsg{session, session.Stop(), follower.Again(context.Background())} }
}

// leave ends the app, unless a session runs or starts, or a turn of the conversation. Then it asks first if that should be cancelled,
// and otherwise stays.
func (m model) leave() (model, tea.Cmd) {
	switch {
	case m.stopped != nil:
	case m.step.launch != nil:
		m.step.asking = !m.step.stopping
		return m, nil
	case m.follow.runs():
		m.follow.asking = !m.follow.stopping
		return m, nil
	case m.talk.canCancel():
		m.talk = m.talk.ask()
		return m, nil
	}
	return m, tea.Quit
}

// stop ends the session if the app has ended with it. It returns once nothing of it is left, and says what the person has
// not seen.
func (f follow) stop() error {
	if !f.runs() && !f.stopping {
		return nil
	}
	problem := f.session.Stop()
	ending := f.follower.Again(context.Background())
	for ending == nil {
		f.follower.Next(context.Background())
		ending = f.follower.Again(context.Background())
	}
	return errors.Join(errors.New(strings.Join(append([]string{ending.Text}, ending.Steps...), "\n")), problem)
}
