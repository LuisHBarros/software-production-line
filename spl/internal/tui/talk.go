package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// talk is the screen with the conversation in which an agent works out the requirements and the plan of a feature.
type talk struct {
	width, height int

	conversation *app.Conversation // nil until it is open
	about        app.AboutConversation
	now          app.Standing
	err          error // of opening it

	busy   string    // what spl does now, or empty
	launch *launch   // of the last turn, or nil
	turn   *app.Turn // the one that runs, or nil
	tool   string    // what the agent uses now, or empty
	sent   string    // what the person wrote for this turn

	asking   bool // the question if the agent should be cancelled is on the screen
	stopping bool // the answer was yes, and the turn is not over yet

	said   []app.Said // in all turns, also by the person and by spl
	wished bool       // the request is one of these
	sheet  *sheet
	offset int // the first line of the sheet on the screen

	text   textarea.Model
	writes bool // the person types there

	// The number of the last conversation. An answer about an earlier one comes too late.
	asked int
}

// talkMsg is what comes of something that spl did for the conversation with this number.
type talkMsg struct {
	asked int
	does  func(m model) (model, tea.Cmd)
}

// launching starts a turn or a session, unless somebody has cancelled that before or spl has ended.
type launching[T interface{ *app.Turn | *app.Session }] struct {
	start  func() (T, error)
	cancel func() // ends start before there is one, or nil if nothing does

	lock sync.Mutex
	over bool
	turn T // nil if it could not start
}

type launch = launching[*app.Turn]

func (l *launching[T]) do() (T, error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	if l.over {
		return nil, errCancelled
	}
	var err error
	l.turn, err = l.start()
	return l.turn, err
}

// errCancelled says that the turn was stopped before it started.
var errCancelled = errors.New("the agent was cancelled before it started")

// stop ends the turn. If it is starting at this moment, it waits for that. The error says what is still there.
func (l *launching[T]) stop() error {
	if l.cancel != nil {
		l.cancel()
	}
	l.lock.Lock()
	defer l.lock.Unlock()
	if l.over = true; l.turn != nil {
		return any(l.turn).(interface{ Stop() error }).Stop()
	}
	return nil
}

// noted is what spl itself says in a conversation.
const noted app.Speaker = "spl"

func (t talk) open(directory, feature string) (talk, tea.Cmd) {
	t = talk{width: t.width, height: t.height, asked: t.asked + 1, busy: "Reading the project…", text: newText()}
	return t, t.after(func() func(m model) (model, tea.Cmd) {
		conversation, err := app.OpenConversation(context.Background(), directory, app.ConversationStart{Feature: feature, Spl: ownProgram()})
		var now app.Standing
		if err == nil {
			now, err = conversation.Look(context.Background())
		}
		return func(m model) (model, tea.Cmd) {
			m.talk = m.talk.opened(conversation, now, err)
			return m, nil
		}
	})
}

// ownProgram is what an adapter starts for app.RunSession. If it is empty, nobody can read what a real agent says, and its
// session fails with a reason.
func ownProgram() string {
	spl, err := os.Executable()
	if err != nil {
		return ""
	}
	return spl
}

// after does something without stopping the app. What that returns changes the model.
func (t talk) after(do func() func(m model) (model, tea.Cmd)) tea.Cmd {
	asked := t.asked
	return func() tea.Msg { return talkMsg{asked, do()} }
}

func (m model) setTalk(msg talkMsg) (model, tea.Cmd) {
	if msg.asked != m.talk.asked {
		return m, nil
	}
	return msg.does(m)
}

func newText() textarea.Model {
	text := textarea.New()
	text.Prompt, text.ShowLineNumbers, text.MaxHeight = "┃ ", false, 0
	text.SetStyles(textarea.Styles{})
	text.Focus()
	return text
}

func (t talk) opened(conversation *app.Conversation, now app.Standing, err error) talk {
	t.busy, t.err = "", err
	if err != nil {
		return t
	}
	t.conversation, t.about, t.now, t.writes = conversation, conversation.About(), now, now.NeedsRequest
	return t.arrange()
}

func (t talk) ready() bool  { return t.err == nil && t.conversation != nil }
func (t talk) typing() bool { return t.ready() && t.writes }

// runs says if the agent works.
func (t talk) runs() bool { return t.turn != nil }

// works says if the agent has something to do, or gets it now.
func (t talk) works() bool { return t.ready() && (t.runs() || t.launch != nil && t.busy != "") }

// startingIt is what spl does until the agent works.
const startingIt = "Starting the agent…"

// canCancel says if there is a turn to cancel. While spl only looks at the files after one, there is none.
func (t talk) canCancel() bool { return t.runs() || t.busy == startingIt }

// isFree says if the person can do the next thing. The conversation does only one at a time.
func (t talk) isFree() bool { return t.ready() && t.busy == "" && !t.runs() }

// stop ends the turn that runs, because nobody would hear what comes of it once spl has ended.
func (t talk) stop() error {
	if t.launch == nil {
		return nil
	}
	return t.launch.stop()
}

// ask puts the question if the agent should be cancelled on the screen, unless that happens already.
func (t talk) ask() talk {
	t.asking = !t.stopping
	return t
}

// answerTalk handles the answer to that. The person sees on the screen with the conversation how it ends, but a decision
// stays, because they can have typed something there.
func (m model) answerTalk(yes bool) (model, tea.Cmd) {
	m.talk.asking = false
	if !yes {
		return m, nil
	}
	m.talk.stopping = true
	if !m.deciding {
		m.talking, m.following, m.help, m.offset = true, false, false, 0
	}
	t := m.talk.arrange()
	m.talk = t
	return m, t.after(func() func(m model) (model, tea.Cmd) {
		problem := t.stop()
		return func(m model) (model, tea.Cmd) {
			if problem != nil {
				m.talk = m.talk.adds(app.Said{By: app.Problem, Text: problem.Error() + ". spl tries to end that again when you quit"})
			}
			return m, nil
		}
	})
}

// cancelled says so, and what the person can do now.
func (t talk) cancelled() talk {
	text := "You cancelled the agent. "
	if t.sent != "" && t.text.Value() == t.sent {
		text += "Nobody knows if it has read what you wrote, so your message is still there to send it again."
	} else {
		text += "It goes on once you send something or press enter."
	}
	return t.adds(app.Said{By: noted, Text: text})
}

// look asks where the conversation is now. If the agent has to know a decision, goes lets it go on at once.
func (t talk) look(goes bool) (talk, tea.Cmd) {
	t.busy = "Looking at the files…"
	conversation := t.conversation
	return t, t.after(func() func(m model) (model, tea.Cmd) {
		now, err := conversation.Look(context.Background())
		return func(m model) (model, tea.Cmd) { return m.setStanding(now, err, goes) }
	})
}

// setStanding also leaves the conversation once the plan is approved.
func (m model) setStanding(now app.Standing, err error, goes bool) (model, tea.Cmd) {
	t := m.talk
	t.busy = ""
	if err != nil {
		m.talk = t.adds(app.Said{By: app.Problem, Text: err.Error()})
		return m, nil
	}
	requested := t.now.NeedsRequest && !now.NeedsRequest
	t.now = now
	if requested { // it is in the file, also if the turn could not start
		t.text.Reset()
		t.sent, t.writes = "", false
	}
	if m.talk = t.arrange(); now.Stage == "" {
		return m.endTalk()
	}
	if goes && now.Due && !t.about.Screen {
		var cmd tea.Cmd
		m.talk, cmd = m.talk.send("")
		return m, cmd
	}
	if !m.isCovered() { // the turn is over, and the home screen has the next action
		return m.read(m.wanted)
	}
	return m, nil
}

func (m model) endTalk() (model, tea.Cmd) {
	shown := m.talking && !m.deciding
	m.talk, m.talking = talk{width: m.talk.width, height: m.talk.height, asked: m.talk.asked + 1}, false
	if !shown {
		return m, nil
	}
	m.offset = 0
	return m.read(m.wanted)
}

// send starts the next turn. With a screen of its own the agent has the terminal until its end.
func (t talk) send(text string) (talk, tea.Cmd) {
	t.busy, t.sent, t.writes = startingIt, text, false
	conversation, asked := t.conversation, t.asked
	next := &launch{start: func() (*app.Turn, error) { return conversation.Send(context.Background(), text) }}
	t.launch = next
	if t = t.arrange(); t.about.Screen {
		return t, tea.Exec(ownScreen{next}, func(err error) tea.Msg {
			return talkMsg{asked, func(m model) (model, tea.Cmd) { return m.setTurn(next.turn, err) }}
		})
	}
	return t, t.after(func() func(m model) (model, tea.Cmd) {
		turn, err := next.do()
		return func(m model) (model, tea.Cmd) { return m.setTurn(turn, err) }
	})
}

func (m model) setTurn(turn *app.Turn, err error) (model, tea.Cmd) {
	var cmd tea.Cmd
	t := m.talk
	t.busy = ""
	if turn == nil {
		t.asking, t.stopping = false, false
		t.writes = t.sent != "" // it is still there, so the person can send it again
		if errors.Is(err, errCancelled) {
			t = t.cancelled()
		} else {
			t = t.adds(app.Said{By: app.Problem, Text: fmt.Sprint(err)})
		}
		m.talk, cmd = t.look(false)
		return m, cmd
	}
	if t.turn = turn; t.sent != "" {
		t = t.adds(app.Said{By: app.Person, Text: t.sent})
		t.text.Reset()
	} else {
		t = t.adds(app.Said{By: noted, Text: "The agent goes on with " + t.now.Stage})
	}
	if t.now.NeedsRequest {
		t.sent, t.wished = "", true // it is in the file
	}
	t.now.NeedsRequest = false
	m.talk = t.arrange()
	return m, m.talk.listen()
}

// listen waits for what is said next.
func (t talk) listen() tea.Cmd {
	turn := t.turn
	return t.after(func() func(m model) (model, tea.Cmd) {
		said, goesOn := turn.Next(context.Background())
		heard := goesOn || turn.Heard()
		return func(m model) (model, tea.Cmd) {
			m.talk = m.talk.hears(said)
			if goesOn {
				return m, m.talk.listen()
			}
			var cmd tea.Cmd
			m.talk, cmd = m.talk.over(heard)
			return m, cmd
		}
	})
}

func (t talk) hears(said []app.Said) talk {
	for _, one := range said {
		if one.By == app.Tool {
			t.tool = one.Text
			continue
		}
		t.tool = ""
		t = t.adds(one)
	}
	return t
}

// over ends the turn. If nobody knows whether the agent has read the message, the person can send it again.
func (t talk) over(heard bool) (talk, tea.Cmd) {
	stopped := t.stopping && !heard
	t.turn, t.tool, t.asking, t.stopping = nil, "", false, false
	if !heard && !t.hasText() {
		t.text.SetValue(t.sent)
	}
	if t.sheet != nil && len(t.sheet.boxes) > 0 { // a long answer is read from its start
		t.offset = min(t.sheet.boxes[len(t.sheet.boxes)-1], t.sheet.lastTop(t.rows()))
	}
	if stopped {
		t = t.cancelled()
	}
	return t.look(false)
}

// adds shows a text at the end, and goes there.
func (t talk) adds(one app.Said) talk {
	t.said = append(slices.Clip(t.said), one)
	t = t.arrange()
	if t.sheet != nil {
		t.offset = t.sheet.lastTop(t.rows())
	}
	return t
}

func (t talk) resize(width, height int) talk {
	t.width, t.height = width, height
	return t.arrange()
}

// arrange makes the lines again, with the same block at the top.
func (t talk) arrange() talk {
	if !t.ready() {
		return t
	}
	t.text.SetWidth(max(t.width, narrowest))
	t.text.SetHeight(min(max(t.height/4, 1), 8))
	before := t.sheet
	t.sheet = t.newSheet()
	if before != nil && before.width != t.sheet.width {
		t.offset = t.sheet.starts[min(before.at(t.offset), len(t.sheet.starts)-1)]
	}
	t.offset = min(t.offset, t.sheet.lastTop(t.rows()))
	return t
}

func (t talk) newSheet() *sheet {
	s := &sheet{width: max(t.width, narrowest)}
	width := inner(s.width)
	s.box("The agent", func() {
		s.lines(app.Wrap(t.about.Route, width)...)
		for _, one := range t.about.Fallbacks {
			s.lines(entry(faint, "fallback ", one, width)...)
		}
		for _, one := range t.about.Warnings {
			s.lines(entry(bad, "✗ ", one, width)...)
		}
		if t.about.Screen {
			s.lines(app.Wrap(t.about.Tool+" does not work turn by turn, so it gets the whole terminal. spl is back once you leave it.", width)...)
		}
	})
	if t.now.Request != "" && !t.wished {
		s.box("Your request", func() { s.long(linesOf(t.now.Request)) })
	}
	for _, one := range t.said {
		switch one.By {
		case app.Person:
			s.box("You", func() { s.long(linesOf(one.Text)) })
		case app.Agent:
			s.box(app.Visible(t.about.Tool), func() { s.long(linesOf(one.Text)) })
		case app.Problem:
			s.box("Problem", func() { s.lines(entry(bad, "✗ ", one.Text, width)...) })
		default:
			s.box("spl", func() { s.lines(app.Wrap(one.Text, width)...) })
		}
	}
	return s
}

func linesOf(text string) []string { return strings.Split(app.VisibleLines(text), "\n") }

const cancellingIt = "Cancelling the agent…"

// standing says what the conversation waits for, in lines that fit.
func (t talk) standing() []string {
	width := max(t.width, narrowest)
	const most = 3 // lines, so that the messages have room
	text := t.now.Missing
	switch {
	case t.stopping:
		text = cancellingIt
	case t.runs():
		text = "The agent works…"
		if t.tool != "" {
			text = "The agent works with " + t.tool + "…"
		}
	case t.busy != "":
		text = t.busy
	case t.now.NeedsRequest:
		text = "What should be built? Your words get into REQUIREMENTS.md, and no agent may change them."
	case t.now.File != "":
		text = path.Base(t.now.File) + " is there. Read it and decide, or write what is missing."
		if t.about.Screen { // there is nowhere to write
			text = path.Base(t.now.File) + " is there. Read it and decide. You can also ask for changes there."
		}
	}
	lines := app.Wrap(text, width)
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = ansi.Truncate(lines[most-1], width-1, "") + "…"
	}
	return styled(bold, lines)
}

// rows is what everything else leaves for the messages.
func (t talk) rows() int {
	rows := t.height - 2 - len(t.standing())
	if t.typing() {
		rows -= t.text.Height()
	}
	return max(rows, 1)
}

func (t talk) title() string {
	return app.Visible(strings.Join([]string{path.Base(t.about.Feature), t.now.Stage, t.about.Tool}, dot))
}

func (t talk) view() string {
	if !t.ready() {
		return ""
	}
	text := bold.Render(ansi.Truncate(t.title(), max(t.width, narrowest), "…")) + "\n" +
		t.sheet.view(t.offset, t.rows(), none) + "\n" + strings.Join(t.standing(), "\n")
	if t.typing() {
		text += "\n" + t.text.View()
	}
	return text
}

// body is the screen while there is no conversation.
func (t talk) body(width int) []string {
	if t.err != nil {
		return errorPanel(t.err, inner(width)).draw(width)
	}
	return []string{faint.Render(cmp.Or(t.busy, "There is no conversation"))}
}

// panel tells on the home screen that the agent works, or waits for the person.
func (t talk) panel(width int) panel {
	text := "The agent works on " + t.about.Feature + ". enter shows it."
	if !t.works() {
		text = "The one about " + t.about.Feature + " is still open. enter goes back to it."
	}
	return panel{"Conversation", app.Wrap(text, width)}
}

// hints fit in 60 columns with those for the help and to quit.
func (t talk) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case t.typing():
		return []key.Binding{hint(sendKeys, "send"), hint("enter", "new line"), back}
	case !t.ready():
		return append(scrollHint(overflows), back, helpHint, quitHint)
	}
	var hints []key.Binding
	if t.canCancel() && !t.stopping {
		hints = append(hints, cancelHint)
	}
	if does := t.goesOn(); does != "" {
		hints = append(hints, hint("enter", does))
	}
	if !t.about.Screen {
		hints = append(hints, hint("w", "write"))
	}
	if t.width >= widest {
		hints = append(hints, hint("↑/↓", "scroll"), hint("tab", "message"))
	}
	return append(hints, back, helpHint, quitHint)
}

// goesOn is what enter does, or empty.
func (t talk) goesOn() string {
	switch {
	case !t.isFree():
		return ""
	case t.now.File != "":
		return "decide"
	case t.now.NeedsRequest:
		return "request"
	case t.now.Due && !t.hasText():
		return "go on"
	}
	return "answer"
}

// isOpen says if there is a conversation about this feature that is not over, whatever comes next for the feature.
func (t talk) isOpen(feature string) bool {
	return t.works() || t.ready() && t.about.Feature == feature
}

// showsTalk says if the person sees the conversation now.
func (m model) showsTalk() bool { return m.talking && !m.deciding && !m.following && !m.help }

// goesBack says if enter on the home screen leads back to the conversation. What is to decide is decided there, because
// only the conversation knows what the agent did to the files.
func (m model) goesBack() bool {
	return !m.help && m.err == nil && m.status != nil && m.status.Next != nil && m.talk.isOpen(m.status.Feature)
}

// canTalk says if an agent works out the next thing with the person.
func (m model) canTalk() bool {
	return !m.help && m.err == nil && m.status != nil && m.status.Next != nil && m.status.Next.IsConversation()
}

// openTalk shows the conversation about the feature, or starts one. One in which the agent works comes first, because only
// one can.
func (m model) openTalk() (model, tea.Cmd) {
	var cmd tea.Cmd
	m.talking, m.offset = true, 0
	switch {
	case m.talk.ready() && !m.talk.isFree():
	case m.talk.ready() && m.talk.about.Feature == m.status.Feature:
		m.talk, cmd = m.talk.look(false)
	default:
		m.talk, cmd = m.talk.open(m.directory, m.status.Feature)
	}
	return m, cmd
}

// pressTalk handles a key on the screen with the conversation.
func (m model) pressTalk(msg tea.KeyPressMsg) (model, tea.Cmd) {
	var cmd tea.Cmd
	t := m.talk
	switch {
	case t.typing():
		m.talk, cmd = t.pressTyping(msg)
		return m, cmd
	case key.Matches(msg, backKey):
		m.talking = false
	case !t.ready():
	case key.Matches(msg, cancelKey) && t.canCancel():
		m.talk = t.ask()
	case key.Matches(msg, writeKey) && !t.about.Screen:
		m.talk = t.write()
	case !key.Matches(msg, openKey):
		m.talk = t.scroll(msg)
	case !t.isFree():
	case t.now.File != "":
		m.deciding = true
		m.decision, cmd = m.decision.open(m.directory, t.now.File, t.now.Of)
		return m.fit(), cmd
	case t.now.Due && !t.hasText():
		if m.last.repeat { // it can be the enter that opened the conversation, and the agent costs something
			return m, nil
		}
		m.talk, cmd = t.send("")
	default:
		m.talk = t.write()
	}
	return m, cmd
}

// hasText says if there is something that the person has not sent, or that may not have reached the agent.
func (t talk) hasText() bool { return strings.TrimSpace(t.text.Value()) != "" }

func (t talk) write() talk {
	t.writes = true
	return t.arrange()
}

func (t talk) pressTyping(msg tea.KeyPressMsg) (talk, tea.Cmd) {
	switch {
	case key.Matches(msg, commitKey) && t.isFree() && t.hasText():
		return t.send(t.text.Value())
	case key.Matches(msg, commitKey):
		return t, nil
	case key.Matches(msg, backKey):
		t.writes = false
		return t.arrange(), nil
	}
	return t.typed(msg)
}

// typed passes on a key or what the person pastes, which goes nowhere else.
func (t talk) typed(msg tea.Msg) (talk, tea.Cmd) {
	if !t.typing() {
		return t, nil
	}
	var cmd tea.Cmd
	t.text, cmd = t.text.Update(msg)
	return t, cmd
}

func (t talk) scroll(msg tea.KeyPressMsg) talk {
	t.offset = t.sheet.scrolled(t.offset, t.rows(), msg)
	return t
}

// goOnTalking tells the agent what the person decided. After a rejection they say if it goes on.
func (m model) goOnTalking(value string) (model, tea.Cmd) {
	var cmd tea.Cmd
	t := m.talk.adds(app.Said{By: noted, Text: m.decided.text})
	if m.decided.problem != "" {
		t = t.adds(app.Said{By: app.Problem, Text: m.decided.problem})
	}
	m.talk, cmd = t.look(value != app.Rejected)
	return m, cmd
}

// ownScreen runs a turn of an agent that has the terminal.
type ownScreen struct{ *launch }

func (o ownScreen) Run() error {
	turn, err := o.do()
	if err == nil {
		turn.OnScreen()
	}
	return err
}

// The session opens the terminal itself.

func (ownScreen) SetStdin(io.Reader) {
	// see above
}

func (ownScreen) SetStdout(io.Writer) {
	// see above
}

func (ownScreen) SetStderr(io.Writer) {
	// see above
}
