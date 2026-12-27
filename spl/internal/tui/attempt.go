package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// attempt is the screen with the evidence of one attempt.
type attempt struct {
	directory     string
	width, height int

	about  app.Attempt
	record *app.Record // nil until it is read
	err    error

	// The number of the last request. An answer to an earlier one comes too late.
	asked int

	sheet  *sheet
	offset int // the first line on the screen
}

type attemptMsg struct {
	asked  int
	record *app.Record
	err    error
}

func (a attempt) open(directory string, about app.Attempt) (attempt, tea.Cmd) {
	opened := attempt{directory: directory, width: a.width, height: a.height, about: about, asked: a.asked + 1}
	asked := opened.asked
	return opened, func() tea.Msg {
		record, err := app.ReadAttempt(context.Background(), directory, about)
		return attemptMsg{asked, record, err}
	}
}

func (a attempt) set(msg attemptMsg) attempt {
	if msg.asked != a.asked {
		return a
	}
	a.record, a.err = msg.record, msg.err
	return a.arrange()
}

func (a attempt) resize(width, height int) attempt {
	a.width, a.height = width, height
	return a.arrange()
}

// arrange makes the lines again for another width, with the same block at the top.
func (a attempt) arrange() attempt {
	if a.record == nil {
		return a
	}
	before := a.sheet
	a.sheet = a.newSheet()
	if before != nil && before.width != a.sheet.width {
		a.offset = a.sheet.starts[before.at(a.offset)]
	}
	a.offset = min(a.offset, a.sheet.lastTop(a.rows()))
	return a
}

func (a attempt) ready() bool { return a.err == nil && a.record != nil }

// rows is what the footer leaves.
func (a attempt) rows() int { return max(a.height-1, 1) }

// canCompare says if Git has the commits before and after the session.
func (a attempt) canCompare() bool {
	return a.ready() && a.record.Before.Problem == "" && a.record.After.Problem == ""
}

// press handles a key. It returns false for one that leaves the screen.
func (a attempt) press(msg tea.KeyPressMsg) (next attempt, stays bool) {
	if key.Matches(msg, backKey) {
		return a, false
	}
	if !a.ready() {
		return a, true
	}
	last := a.sheet.lastTop(a.rows())
	switch {
	case key.Matches(msg, upKey):
		a.offset--
	case key.Matches(msg, downKey):
		a.offset++
	case key.Matches(msg, pageUpKey):
		a.offset -= a.rows()
	case key.Matches(msg, pageDownKey):
		a.offset += a.rows()
	case key.Matches(msg, startKey):
		a.offset = 0
	case key.Matches(msg, endKey):
		a.offset = last
	case key.Matches(msg, nextHunkKey):
		a.offset = a.sheet.nextBox(a.offset)
	case key.Matches(msg, lastHunkKey):
		a.offset = a.sheet.lastBox(a.offset)
	}
	a.offset = min(max(a.offset, 0), last)
	return a, true
}

func (a attempt) view() string { return a.sheet.view(a.offset, a.rows(), none) }

// body is the screen while there is no evidence to show.
func (a attempt) body(width int) []string {
	if a.err != nil {
		return errorPanel(a.err, inner(width)).draw(width)
	}
	return []string{faint.Render("Reading the attempt…")}
}

func (a attempt) newSheet() *sheet {
	s := &sheet{width: max(a.width, narrowest)}
	s.box(fmt.Sprintf("%s #%d", stepOf(a.about), a.about.Number), func() { a.addAbout(s) })
	s.box("Events"+dot+fmt.Sprint(len(a.record.Events)), func() { a.addEvents(s) })
	s.box("Red evidence", func() { a.addVerdict(s) })
	s.box("Log", func() { a.addLog(s) })
	return s
}

// addAbout adds what the database has about the attempt itself.
func (a attempt) addAbout(s *sheet) {
	one, width := a.about, inner(s.width)
	row := func(name, value string) { s.lines(entry(faint, fmt.Sprintf("%-9s", name), value, width)...) }
	outcome := app.Outcome(one)
	if one.Reason != nil {
		outcome += ": " + *one.Reason
	}
	row("Outcome", outcome)
	if one.Imported {
		row("Imported", "from the commits, without its time or cost")
	}
	row("Feature", known(&one.Feature, ""))
	row("Risk", known(one.Risk, ""))
	row("Started", one.StartedAt.Local().Format("2006-01-02 15:04:05"))
	row("Duration", tookOf(one.Duration, ""))
	row("Cost", costOf(one, ""))
	row("Tokens", tokens(one.TokensIn)+" in"+dot+tokens(one.TokensOut)+" out")
	row("Agent", strings.Join([]string{known(one.Tool, " tool"), known(one.UsedModel(), " model"), known(one.Effort, " effort")}, dot))
	if one.Model != nil && *one.Model != *one.UsedModel() {
		row("Asked", *one.Model)
	}
	if one.RouteRule != nil {
		row("Route", *one.RouteRule)
	}
	if one.Retry {
		row("Retry", "the attempt before it did not work")
	}
	row("Before", commitOf(a.record.Before))
	after := commitOf(a.record.After)
	if a.record.After.SHA != "" && a.record.After.SHA == a.record.Before.SHA {
		after += ", so there is no new commit"
	}
	row("After", after)
}

// commitOf is the commit of a point, or why it cannot be compared.
func commitOf(point app.Point) string {
	if point.Problem != "" {
		return point.Problem
	}
	return shortSHA(point)
}

func tokens(number *int64) string {
	if number == nil {
		return "unknown"
	}
	return fmt.Sprint(*number)
}

func (a attempt) addEvents(s *sheet) {
	if len(a.record.Events) == 0 {
		s.lines("none")
	}
	for _, one := range a.record.Events {
		at := one.At.Local().Format("15:04:05 ")
		s.lines(entry(faint, at, one.Kind+": "+strings.ReplaceAll(one.Text, "\n", " "), inner(s.width))...)
	}
}

func (a attempt) addVerdict(s *sheet) {
	verdict := a.record.Verdict
	switch {
	case verdict == nil:
		s.lines("none")
		return
	case verdict.Valid:
		s.lines(good.Render("valid"))
	default:
		s.lines(bad.Render("not valid"))
		s.long(verdict.Reasons)
	}
	s.lines("")
	s.long(verdict.Evidence)
}

func (a attempt) addLog(s *sheet) {
	log, width := a.record.Log, inner(s.width)
	if log.Path == "" {
		s.lines("none")
		return
	}
	s.lines(faintLines(app.Wrap(log.Path, width))...)
	switch {
	case log.Problem != "":
		s.lines(entry(bad, "✗ ", log.Problem, width)...)
	case len(log.Lines) == 0:
		s.lines("It is empty")
	case log.LeftOut > 0:
		s.lines(app.Wrap(fmt.Sprintf("Only its end is here, without the first %d bytes", log.LeftOut), width)...)
	}
	s.lines("")
	s.long(log.Lines)
}
