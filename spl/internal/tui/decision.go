package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// Decide is the app with only the screen for one decision. A key gives this value, and it ends after that.
func Decide(directory, file, of, value string) tea.Model {
	m := model{directory: directory, deciding: true, alone: true}
	m.decision.directory, m.decision.file, m.decision.of, m.decision.only = directory, file, of, value
	return m
}

// Decided says what the person decided there, or is empty.
func Decided(ended tea.Model) string {
	if m, ok := ended.(model); ok {
		return m.decided.text
	}
	return ""
}

// decision is the screen with what a person decides: the files, as they will be committed, and a key for each value.
type decision struct {
	directory, file, of string
	only                string       // the one value of spl decide, or empty
	finding             *app.Finding // the one that the diff beside it shows, or nil

	width, height int
	question      *app.Question // nil until it is read
	err           error         // of reading it
	notice        string        // why the last key decided nothing
	// The files are not as they were when the person looked. No key decides until they have seen that.
	unseen bool

	sheet  *sheet
	start  int  // the line of the sheet where the part with the decision starts
	end    int  // and the one after its text
	small  bool // it is under a diff, and shows only that part
	offset int  // the first line of the sheet on the screen

	value   string // the one that the person gives a reason for, or empty
	reason  textarea.Model
	missing bool // they wanted to go on without one

	writing  *writing // the decision that spl writes now, or nil
	quitting bool     // after that
	half     error    // of the last decision, if it could not be taken back completely
	last     *made    // the decision before, if the person still sees the same files after it

	// The number of the last request. An answer to an earlier one comes too late.
	asked int
}

// errAnother means that the ID of a finding is the one of another by now.
var errAnother = errors.New("go back to the findings and choose again")

type questionMsg struct {
	asked    int
	question *app.Question
	err      error
}

type decidedMsg struct {
	decided *app.Decided
	err     error
}

// writing is a decision on its way into Git. It goes on when the app ends, so somebody has to wait for it.
type writing struct {
	stop   context.CancelFunc // takes it back, if that is still possible
	done   chan struct{}
	answer decidedMsg
}

func (w *writing) wait() decidedMsg {
	<-w.done
	return w.answer
}

// done is the last decision, and what went wrong after its commit.
type done struct{ text, problem string }

// made is a decision about the finding that is on the screen.
type made struct {
	done
	value string
}

// choice is a value with its key.
type choice struct {
	key        key.Binding
	name, does string
	asks       string // for the reason
}

var choices = map[string]choice{
	app.Approved: {bind("a"), "a", "approve", ""},
	app.Proposed: {bind("c"), "c", "revise", "What has to change?"},
	app.Rejected: {bind("r"), "r", "reject", "Why not?"},
	app.Deferred: {bind("d"), "d", "defer", ""},
}

func (d decision) open(directory, file, of string) (decision, tea.Cmd) {
	return decision{directory: directory, file: file, of: of, width: d.width, height: d.height, asked: d.asked}.read()
}

func (d decision) read() (decision, tea.Cmd) {
	d.asked++
	return d, d.request()
}

func (d decision) request() tea.Cmd {
	asked, directory, file, of := d.asked, d.directory, d.file, d.of
	return func() tea.Msg {
		question, err := app.ReadQuestion(context.Background(), directory, file, of)
		return questionMsg{asked, question, err}
	}
}

func (d decision) set(msg questionMsg) decision {
	if msg.asked != d.asked {
		return d
	}
	before := d.question
	d.question, d.err = msg.question, msg.err
	if d.err != nil {
		return d
	}
	d.sheet = nil
	if d.finding != nil && d.finding.Title != d.question.Title {
		d.err = fmt.Errorf("%s has another finding %s now, %q: %w", d.file, d.of, d.question.Title, errAnother)
		return d
	}
	d.unseen = before != nil && !d.question.SameAs(before)
	return d.arrange().home()
}

// home goes to what the decision is about, or to what the person has to know before that.
func (d decision) home() decision {
	if d.sheet == nil {
		return d
	}
	d.offset = 0
	if d.notice == "" && d.question.Note == "" && d.problem() == "" && len(d.question.Settings) == 0 {
		d.offset = d.start
		if !d.small {
			d.offset = min(d.offset, d.sheet.lastTop(d.rows()))
		}
	}
	return d
}

// problem is what went wrong after the commit of the last decision, or empty.
func (d decision) problem() string {
	if d.last == nil {
		return ""
	}
	return d.last.problem
}

func (d decision) resize(width, height int) decision {
	d.width, d.height = width, height
	return d.arrange()
}

// arrange makes the lines again, with the same block at the top.
func (d decision) arrange() decision {
	if d.value != "" {
		d.reason.SetWidth(max(d.width, narrowest))
		d.reason.SetHeight(min(max(d.height/4, 1), 8))
	}
	if d.question == nil {
		return d
	}
	before := d.sheet
	d.sheet, d.start, d.end = d.newSheet()
	if before != nil && before.width != d.sheet.width {
		d.offset = d.sheet.starts[before.at(d.offset)]
	}
	d.offset = min(d.offset, d.sheet.lastTop(d.rows()))
	return d
}

// addSettings puts the settings of a PROJECT.md first, if it is about one.
func (d decision) addSettings(s *sheet) {
	if len(d.question.Settings) == 0 {
		return
	}
	s.box("What the sessions may run, and may not change", func() {
		for _, one := range d.question.Settings {
			s.lines(entry(bold, fmt.Sprintf("%-*s", settingNames, one.Name), cmp.Or(one.Value, "missing"), inner(s.width))...)
		}
	})
}

// settingNames is the width of the longest name of a setting that is shown first, with a space.
const settingNames = len("Allowed commands ")

func (d decision) newSheet() (s *sheet, start, end int) {
	s = &sheet{width: max(d.width, narrowest)}
	width := inner(s.width)
	if d.notice != "" {
		s.box("Nothing was decided", func() { s.lines(entry(bad, "✗ ", d.notice, width)...) })
	}
	if problem := d.problem(); problem != "" {
		s.box("Decided", func() { s.lines(entry(bad, "✗ ", problem, width)...) })
	}
	d.addSettings(s)
	if d.question.Note != "" {
		s.box("Before you approve", func() { s.lines(app.Wrap(d.question.Note, width)...) })
	}
	for _, one := range d.question.Since {
		s.box(one.Title, func() { s.changes(one.Hunks) })
	}
	for i, file := range d.question.Files {
		s.box(file.Name, func() {
			if len(d.question.Changes) > 0 {
				s.changes(d.question.Changes)
				return
			}
			lines := file.Lines()
			if i == 0 {
				s.long(lines[:file.Start-1])
				if start = s.height; file.Start == 1 {
					start-- // with the name of the file
				}
				s.long(lines[file.Start-1 : file.Line-1])
				s.lines(styled(accent, app.Wrap(lines[file.Line-1], width))...)
				last := cmp.Or(file.End, len(lines))
				s.long(lines[file.Line:last])
				end, lines = s.height, lines[last:]
			}
			s.long(lines)
		})
	}
	return s, start, end
}

func styled(style lipgloss.Style, lines []string) []string {
	for i, line := range lines {
		lines[i] = style.Render(line)
	}
	return lines
}

func (d decision) ready() bool { return d.err == nil && d.question != nil }

func (d decision) typing() bool { return d.ready() && d.value != "" && d.writing == nil }

// rows is what the title, the reason and the footer leave for the files.
func (d decision) rows() int {
	rows := d.height - 2
	if d.besides() {
		rows--
	}
	if d.typing() {
		rows -= d.reason.Height() + 1
	}
	return max(rows, 1)
}

// values are the ones that a key gives now. The last one is not among them, so a key that is held down decides once.
func (d decision) values() []app.Choice {
	if !d.ready() || d.unseen || d.writing != nil {
		return nil
	}
	again := d.last != nil && d.last.value == d.question.Value
	return slices.DeleteFunc(slices.Clone(d.question.Choices), func(one app.Choice) bool {
		return d.only != "" && one.Value != d.only || again && one.Value == d.last.value
	})
}

// takes says if a key decides now.
func (d decision) takes(msg tea.KeyPressMsg) bool {
	return slices.ContainsFunc(d.values(), func(one app.Choice) bool { return key.Matches(msg, choices[one.Value].key) })
}

// press handles a key. It returns false for one that leaves the screen.
func (d decision) press(msg tea.KeyPressMsg) (next decision, cmd tea.Cmd, stays bool) {
	switch {
	case d.typing():
		next, cmd = d.pressTyping(msg)
		return next, cmd, true
	case key.Matches(msg, backKey):
		return d, nil, false
	case !d.ready():
		return d, nil, true
	case d.unseen && key.Matches(msg, openKey):
		d.unseen, d.notice = false, ""
		return d.arrange().home(), nil, true
	}
	for _, one := range d.values() {
		if !key.Matches(msg, choices[one.Value].key) {
			continue
		}
		if one.NeedsReason {
			return d.ask(one.Value), nil, true
		}
		next, cmd = d.decide(one.Value)
		return next, cmd, true
	}
	return d.scroll(msg), nil, true
}

func (d decision) scroll(msg tea.KeyPressMsg) decision {
	d.offset = d.sheet.scrolled(d.offset, d.rows(), msg)
	return d
}

// ask lets the person type the reason. What they typed before is still there, also if it was refused.
func (d decision) ask(value string) decision {
	text := d.reason.Value()
	d.reason = textarea.New()
	d.reason.Prompt, d.reason.ShowLineNumbers = "┃ ", false
	d.reason.SetStyles(textarea.Styles{})
	d.reason.Focus()
	d.reason.SetValue(text)
	d.value, d.notice, d.missing = value, "", false
	return d.arrange()
}

func (d decision) pressTyping(msg tea.KeyPressMsg) (decision, tea.Cmd) {
	switch {
	case key.Matches(msg, commitKey) && strings.TrimSpace(d.reason.Value()) == "":
		d.missing = true
		return d, nil
	case key.Matches(msg, commitKey):
		return d.decide(d.value)
	case key.Matches(msg, backKey):
		d.value = ""
		return d.arrange(), nil
	}
	return d.typed(msg)
}

// typed passes on a key or what the person pastes, which goes nowhere else.
func (d decision) typed(msg tea.Msg) (decision, tea.Cmd) {
	if !d.typing() {
		return d, nil
	}
	var cmd tea.Cmd
	d.reason, cmd = d.reason.Update(msg)
	d.missing = false
	return d, cmd
}

func (d decision) decide(value string) (decision, tea.Cmd) {
	reason := ""
	if d.value != "" {
		reason = d.reason.Value()
	}
	ctx, stop := context.WithCancel(context.Background())
	now := &writing{stop: stop, done: make(chan struct{})}
	d.writing, d.notice, d.half, d.last = now, "", nil, nil
	question := d.question
	// The app runs a command only as long as it is there itself.
	go func() {
		defer close(now.done)
		defer stop()
		now.answer.decided, now.answer.err = question.Decide(ctx, value, reason)
	}()
	return d, func() tea.Msg { return now.wait() }
}

// refused shows why nothing was decided, and the files as they are now.
func (d decision) refused(err error) (decision, tea.Cmd) {
	d.writing, d.value, d.notice = nil, "", err.Error()
	if errors.Is(err, app.ErrHalf) {
		d.half = err
	}
	return d.read()
}

// after shows the files again as they are after a decision about a part of them.
func (d decision) after(last made) (decision, tea.Cmd) {
	d.writing, d.question, d.sheet, d.last = nil, nil, nil, &last
	return d.read()
}

func (d decision) title() string {
	switch {
	case d.writing != nil:
		return "Writing the decision…"
	case d.last != nil:
		return "✓ " + d.last.text
	case d.ready():
		return app.Visible(d.question.What + dot + "now " + known(&d.question.Value, ""))
	}
	return "The finding"
}

// besides says if the commit has something else too. That has a line of its own above the files.
func (d decision) besides() bool { return d.ready() && d.question.Besides != "" }

// text is the files with that line.
func (d decision) text() string {
	text := d.sheet.view(d.offset, d.rows(), none)
	if !d.besides() {
		return text
	}
	return ansi.Truncate(bad.Render("Also commits: ")+app.Visible(d.question.Besides), max(d.width, narrowest), "…") + "\n" + text
}

// panel is the finding under its diff: a line that says what it is about, and the rows that fit.
func (d decision) panel() string {
	width := max(d.width, narrowest)
	if d.ready() {
		return d.rule(width, d.offset+d.rows() < d.end) + "\n" + d.text()
	}
	lines := d.body(width)
	shown := lines[:min(len(lines), d.rows())]
	return d.rule(width, len(shown) < len(lines)) + "\n" + strings.Join(shown, "\n") + strings.Repeat("\n", d.rows()-len(shown))
}

// rule is the first line of the panel. If something does not fit below it, it names the key that shows all.
func (d decision) rule(width int, goesOn bool) string {
	end := ""
	switch {
	case goesOn && d.unseen: // enter has another meaning until the person has seen the new version
		end = " more ─"
	case goesOn:
		end = " enter: more ─"
	}
	rest := width - lipgloss.Width(end)
	title := ansi.Truncate("── "+d.title()+" ", rest, "…")
	line := strings.Repeat("─", max(rest-lipgloss.Width(title), 0))
	return bold.Render(title) + faint.Render(line) + bold.Render(end)
}

func (d decision) view() string {
	title := ansi.Truncate(d.title(), max(d.width, narrowest), "…")
	text := bold.Render(title) + "\n" + d.text()
	if d.typing() {
		asks := bold.Render(choices[d.value].asks)
		if d.missing {
			asks += bad.Render(" It needs a reason")
		}
		text += "\n" + asks + "\n" + d.reason.View()
	}
	return text
}

// body is the screen while there is nothing to decide.
func (d decision) body(width int) []string {
	if d.err != nil {
		return errorPanel(d.err, inner(width)).draw(width)
	}
	return []string{faint.Render("Reading the files…")}
}

// hints fit in 60 columns with those for the help and to quit.
func (d decision) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case d.writing != nil:
		return []key.Binding{hint("ctrl+c", "take it back and quit")}
	case d.typing():
		return []key.Binding{hint(sendKeys, "commit"), hint("enter", "new line"), hint("esc", "back")}
	case !d.ready():
		return append(scrollHint(overflows), back, helpHint, quitHint)
	case d.unseen:
		return []key.Binding{hint("enter", "decide on the new version"), back, quitHint}
	}
	hints := d.valueHints()
	if d.width >= widest {
		hints = append(hints, hint("↑/↓", "scroll"), hint("tab", "file"))
	}
	return append(hints, back, helpHint, quitHint)
}

func (d decision) valueHints() []key.Binding {
	var hints []key.Binding
	for _, one := range d.values() {
		hints = append(hints, hint(choices[one.Value].name, choices[one.Value].does))
	}
	return hints
}

// openDecision opens the decision that comes next.
func (m model) openDecision() (model, tea.Cmd) {
	var cmd tea.Cmd
	m.deciding, m.offset = true, 0
	m.decision, cmd = m.decision.open(m.directory, m.status.Next.File, m.status.Next.Of)
	return m.fit(), cmd
}

// canDecide says if the next action is a decision that has a screen.
func (m model) canDecide() bool {
	return !m.help && m.err == nil && m.status != nil && m.status.Next != nil && m.status.Next.File != ""
}

// quit ends the app. While spl writes a decision, it takes that back first, because half of it would be left.
func (m model) quit() (tea.Model, tea.Cmd) {
	if m.decision.writing == nil {
		return m.leave()
	}
	m.decision.writing.stop()
	m.decision.quitting = true
	return m, nil
}

func (m model) setDecided(msg decidedMsg) (tea.Model, tea.Cmd) {
	quitting := m.decision.quitting
	var cmd tea.Cmd
	if msg.err != nil {
		m.decision, cmd = m.decision.refused(msg.err)
	} else {
		m.decided = done{fmt.Sprintf("docs: %s (%.10s)", msg.decided.What, msg.decided.SHA), msg.decided.Problem}
		m, cmd = m.goOn(msg.decided.Value)
		quitting = quitting || m.alone
	}
	if !quitting {
		return m, cmd
	}
	m, ends := m.leave()
	if ends != nil {
		return m, ends
	}
	m.decision.quitting = false // a session keeps the app here, so the person goes on with the screen as it is now
	return m, cmd
}

// goOn goes back to the screen under the decision, and reads it again. The diff of a finding stays as it is.
func (m model) goOn(value string) (model, tea.Cmd) {
	m.deciding, m.decision.writing = false, nil
	if m.talking {
		return m.goOnTalking(value)
	}
	if !m.comparing {
		return m.read(m.wanted)
	}
	var question, review tea.Cmd
	m.decision, question = m.decision.after(made{m.decided, value})
	m.findings, review = m.findings.readReview()
	return m.fit(), tea.Batch(question, review)
}
