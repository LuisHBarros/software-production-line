package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// Continue is the app that goes to the next action of a feature at once, as enter on the home screen does. The feature is
// its directory, or empty if the branch says which one it is.
func Continue(directory, feature string) tea.Model {
	return model{directory: directory, wanted: feature, atOnce: true}
}

// step is the screen with the session that is next, before a person says yes to it.
type step struct {
	width, height int
	directory     string
	feature       string        // as it was asked for
	plan          *app.NextStep // nil until it is read
	err           error         // of reading it

	refused string // why the last yes started nothing, or empty
	unseen  bool   // the person has not looked at what is next since then
	open    bool   // the person had the time to read what y starts
	tooSoon int    // how often that time began again, because they pressed y in it

	launch   *launching[*app.Session] // of a session that has not started yet, or nil
	asking   bool                     // the question if that should be cancelled is on the screen
	stopping bool                     // the answer was yes

	sheet  *sheet
	offset int // the first line of the sheet on the screen

	// The number of the last request. An answer to an earlier one comes too late.
	asked int
}

// stepMsg has what is next.
type stepMsg struct {
	asked int
	plan  *app.NextStep
	err   error
}

// openMsg says that the time to read is over, if nobody has pressed y since then.
type openMsg struct{ asked, tooSoon int }

// startedMsg has the session that this launch started, or why there is none.
type startedMsg struct {
	launch  *launching[*app.Session]
	session *app.Session
	err     error
}

// goesOn does the next action, whatever that is. What runs already comes first, because there can be only one session.
func (m model) goesOn() (model, tea.Cmd) {
	switch {
	case m.goesBack():
		return m.openTalk()
	case m.follow.runs():
		m.following, m.offset = true, 0
	case m.canDecide():
		return m.openDecision()
	case m.canTalk():
		return m.openTalk()
	case m.canStart():
		return m.openStep()
	}
	return m, nil
}

// canStart says if a session of an agent is next that needs only a yes.
func (m model) canStart() bool {
	return !m.help && m.err == nil && m.status != nil && m.status.Next != nil && m.status.Next.IsSession()
}

func (m model) openStep() (model, tea.Cmd) {
	var cmd tea.Cmd
	m.stepping, m.offset = true, 0
	m.step, cmd = step{width: m.step.width, height: m.step.height, asked: m.step.asked, directory: m.directory, feature: m.status.Feature}.read()
	return m, cmd
}

// read asks for what is next, without stopping the app.
func (s step) read() (step, tea.Cmd) {
	s.asked++
	s.plan, s.err, s.sheet, s.offset, s.open = nil, nil, nil, 0, false
	return s, func() tea.Msg {
		plan, err := app.PlanNext(context.Background(), s.directory, s.feature)
		return stepMsg{s.asked, plan, err}
	}
}

// setStep shows what is next. The home screen can have been old, and then it is something else than a session. After a yes
// that started nothing the person sees that first.
func (m model) setStep(msg stepMsg) (model, tea.Cmd) {
	if msg.asked != m.step.asked || !m.stepping {
		return m, nil
	}
	if m.step.plan, m.step.err = msg.plan, msg.err; msg.err != nil {
		return m, nil
	}
	m.step = m.step.arrange()
	m.status, m.err = msg.plan.Status, nil
	if m.status.Next == nil {
		m = m.setFeatures()
	}
	if m.step.refused != "" || m.status.Next != nil && m.status.Next.IsSession() {
		return m, m.step.opens()
	}
	if m.help { // the next screen would open below it
		m.step.unseen = true
		return m, nil
	}
	return m.leaveStep()
}

// leaveStep goes on with what is next now that it is no session.
func (m model) leaveStep() (model, tea.Cmd) {
	m.stepping, m.step.asked = false, m.step.asked+1
	return m.goesOn()
}

func (s step) ready() bool { return s.err == nil && s.plan != nil }

// canStart says if y starts something.
func (s step) canStart() bool { return s.offers() && s.open }

// offers says if there is something on the screen that a person can start.
func (s step) offers() bool {
	return s.ready() && s.launch == nil && !s.unseen && len(s.plan.Sessions) > 0
}

// opens lets y start something after a pause. The screen can come while the person types, or while they hold a key down.
func (s step) opens() tea.Cmd {
	if !s.offers() {
		return nil
	}
	now := openMsg{s.asked, s.tooSoon}
	return tea.Tick(longestPause, func(time.Time) tea.Msg { return now })
}

func (s step) setOpen(msg openMsg) step {
	s.open = s.open || msg == openMsg{s.asked, s.tooSoon}
	return s
}

// name is the session that starts first.
func (s step) name() string {
	if next := s.next(); next != nil {
		return strings.TrimSpace(next.Task + " " + next.Stage)
	}
	return ""
}

func (s step) next() *app.Next {
	if s.plan == nil {
		return nil
	}
	return s.plan.Status.Next
}

// pressStep handles a key on this screen. Only y starts something, and not at once, so a key that is held down does not.
func (m model) pressStep(msg tea.KeyPressMsg) (model, tea.Cmd) {
	s := m.step
	switch {
	case s.launch != nil:
		if key.Matches(msg, cancelKey) {
			m.step.asking = !s.stopping
			return m, nil
		}
	case key.Matches(msg, noKey):
		m.stepping, m.step.asked = false, s.asked+1
		return m, nil
	case key.Matches(msg, againKey) && (s.err != nil || s.ready()):
		var cmd tea.Cmd
		m.step, cmd = s.read()
		return m, cmd
	case key.Matches(msg, openKey) && s.ready() && s.unseen:
		if m.step.refused, m.step.unseen = "", false; !m.canStart() {
			return m.leaveStep()
		}
		m.step.offset = 0
		m.step = m.step.arrange()
		return m, m.step.opens()
	case key.Matches(msg, yesKey) && s.canStart():
		return m.start()
	case key.Matches(msg, yesKey) && s.offers():
		m.step.tooSoon++
		return m, m.step.opens()
	}
	if s.ready() {
		m.step.offset = s.sheet.scrolled(s.offset, s.rows(), msg)
	}
	return m, nil
}

// start starts what is on the screen. The app can cancel that also before there is a session.
func (m model) start() (model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	plan := m.step.plan
	now := &launching[*app.Session]{cancel: cancel, start: func() (*app.Session, error) {
		one, err := plan.Start(ctx, ownProgram())
		if err != nil && ctx.Err() != nil {
			err = errNotStarted
		}
		return one, err
	}}
	m.step.launch, m.step.asking, m.step.stopping = now, false, false
	return m, func() tea.Msg {
		one, err := now.do()
		return startedMsg{now, one, err}
	}
}

// errNotStarted says the same as errCancelled about a session.
var errNotStarted = errors.New("the session was cancelled before it started")

// setStarted opens the log of the session, or says why there is none. A question that is still on the screen is about the
// session from then on.
func (m model) setStarted(msg startedMsg) (model, tea.Cmd) {
	if msg.launch != m.step.launch {
		return m, nil
	}
	s := m.step
	m.step.launch, m.step.asking, m.step.stopping = nil, false, false
	if msg.err != nil {
		if errors.Is(msg.err, errCancelled) {
			msg.err = errNotStarted
		}
		var cmd tea.Cmd
		m.step.refused, m.step.unseen = msg.err.Error(), true
		m.step, cmd = m.step.read()
		return m, cmd
	}
	feature := s.plan.Status.Feature
	m.stepping, m.help = false, false
	m, listens := m.watch(feature, msg.session)
	m.follow.asking = s.asking
	if !s.stopping {
		return m, listens
	}
	m, stops := m.cancel()
	return m, tea.Batch(listens, stops)
}

// answerStep handles the answer to the question if the start should be cancelled.
func (m model) answerStep(yes bool) (model, tea.Cmd) {
	m.step.asking = false
	if !yes {
		return m, nil
	}
	m.step.stopping = true
	launch := m.step.launch
	return m, func() tea.Msg {
		launch.stop() // the log says what is still there, if the session has started all the same
		return nil
	}
}

// stop ends a session that has just started, or keeps it from starting, because the app has ended.
func (s step) stop(directory string) error {
	if s.launch == nil {
		return nil
	}
	problem := s.launch.stop()
	if s.launch.turn == nil {
		return errNotStarted
	}
	one := follow{session: s.launch.turn, follower: app.Follow(directory, s.plan.Status.Feature, s.launch.turn)}
	return errors.Join(one.stop(), problem)
}

func (s step) resize(width, height int) step {
	s.width, s.height = width, height
	return s.arrange()
}

// arrange makes the lines again.
func (s step) arrange() step {
	if !s.ready() {
		return s
	}
	s.sheet = s.newSheet()
	s.offset = min(s.offset, s.sheet.lastTop(s.rows()))
	return s
}

func (s step) newSheet() *sheet {
	all := &sheet{width: max(s.width, narrowest)}
	width := inner(all.width)
	box := func(title string, style lipgloss.Style, mark string, texts ...string) {
		if len(texts) == 0 {
			return
		}
		all.box(title, func() {
			for _, text := range texts {
				all.lines(entry(style, mark, text, width)...)
			}
		})
	}
	if s.refused != "" {
		box("Nothing was started", bad, "✗ ", s.refused)
	}
	next := s.next()
	if next == nil {
		return all
	}
	all.box("Next action", func() { all.lines(app.Wrap(next.Reason, width)...) })
	var blockers []string
	for _, blocker := range next.Blockers {
		blockers = append(blockers, blocker.Kind+": "+blocker.Reason)
	}
	box("What stops it", bad, "✗ ", blockers...)
	box("Before you start it", accent, "! ", s.plan.Warnings...)
	for _, one := range s.plan.Sessions {
		all.box(app.Visible(one.Session), func() { all.lines(agentsOf(one, width)...) })
	}
	return all
}

// agentsOf has the route of a session, and then its fallbacks.
func agentsOf(session app.RoutePreview, width int) (lines []string) {
	mark := "agent    "
	for _, route := range session.Candidates {
		lines = append(lines, entry(faint, mark, app.RouteText(route), width)...)
		mark = "fallback "
	}
	return lines
}

// rows is what the title and the footer leave.
func (s step) rows() int { return max(s.height-2, 1) }

func (s step) title() string {
	switch {
	case s.stopping:
		return "Cancelling " + s.name() + "…"
	case s.launch != nil:
		return "Starting " + s.name() + "…"
	case s.name() == "":
		return "Next: nothing is left"
	}
	return "Next: " + s.name()
}

func (s step) view() string {
	if !s.ready() {
		return ""
	}
	return bold.Render(ansi.Truncate(app.Visible(s.title()), max(s.width, narrowest), "…")) + "\n" + s.sheet.view(s.offset, s.rows(), none)
}

// body is the screen while there is no plan.
func (s step) body(width int) []string {
	if s.err != nil {
		return errorPanel(s.err, inner(width)).draw(width)
	}
	return []string{faint.Render("Reading the project…")}
}

// hints fit in 60 columns with those for the help and to quit.
func (s step) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case s.err != nil:
		return append(scrollHint(overflows), hint("r", "refresh"), back)
	case !s.ready():
		return []key.Binding{back}
	case s.stopping:
		return nil
	case s.launch != nil:
		return []key.Binding{cancelHint}
	}
	var hints []key.Binding
	switch {
	case s.unseen:
		hints = append(hints, hint("enter", "go on with this one"))
	case s.canStart():
		hints = append(hints, hint("y", "start it"))
	case s.offers():
	default:
		hints = append(hints, hint("r", "refresh"))
	}
	if s.width >= widest || !s.unseen {
		hints = append(hints, scrollHint(s.sheet.lastTop(s.rows()) > 0)...)
	}
	return append(hints, back)
}

// held is the last key that a person pressed, to know if they still hold it down.
type held struct {
	name   string
	at     time.Time
	repeat bool // it is the same as the one before, and nobody let it go in between
}

// longestPause is longer than a terminal waits before it repeats a key, and between two of these. Few terminals say that a
// key is a repeated one.
const longestPause = 700 * time.Millisecond

func (h held) press(msg tea.KeyPressMsg) held {
	now := time.Now()
	return held{msg.String(), now, msg.IsRepeat || h.name == msg.String() && now.Sub(h.at) < longestPause}
}
