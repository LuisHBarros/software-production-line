package tui

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// NewIn is the app with the conversation about a feature that has only its directory yet, so it asks for the request.
func NewIn(directory, feature string) tea.Model {
	m := model{directory: directory, talking: true}
	m.talk, m.first = m.talk.open(directory, feature)
	return m
}

// beginning is the screen on which a person names a new feature.
type beginning struct {
	directory string
	plan      *app.NewFeature // nil until it is read
	err       error           // of reading it: why no feature can start
	name      textinput.Model
	refused   error
	making    *making // the feature that spl makes now, or nil

	// The number of the last request. An answer to an earlier one comes too late.
	asked int
}

// making is a feature on its way into the project. It goes on when the app ends, so somebody has to wait for it.
type making struct {
	done chan struct{}
	made *app.MadeFeature
	err  error
}

type planMsg struct {
	asked int
	plan  *app.NewFeature
	err   error
}

type madeMsg struct{ *making }

func (b beginning) open(directory string) (beginning, tea.Cmd) {
	name := newInput()
	name.Prompt = ""
	name.Focus()
	b = beginning{directory: directory, name: name, asked: b.asked + 1}
	return b, func() tea.Msg {
		plan, err := app.PlanFeature(context.Background(), directory)
		return planMsg{b.asked, plan, err}
	}
}

func (b beginning) set(msg planMsg) beginning {
	if msg.asked == b.asked {
		b.plan, b.err = msg.plan, msg.err
	}
	return b
}

func (b beginning) typing() bool { return b.plan != nil && b.making == nil }

// press handles a key. It returns false for one that leaves the screen.
func (b beginning) press(msg tea.KeyPressMsg) (next beginning, cmd tea.Cmd, stays bool) {
	switch {
	case key.Matches(msg, backKey):
		return b, nil, false
	case b.plan == nil:
		return b, nil, true
	case key.Matches(msg, openKey):
		next, cmd = b.make()
		return next, cmd, true
	}
	next, cmd = b.typed(msg)
	return next, cmd, true
}

// typed passes on a key or what the person pastes, which goes nowhere else.
func (b beginning) typed(msg tea.Msg) (beginning, tea.Cmd) {
	if !b.typing() {
		return b, nil
	}
	var cmd tea.Cmd
	b.name, cmd = b.name.Update(msg)
	b.refused = nil
	return b, cmd
}

func (b beginning) make() (beginning, tea.Cmd) {
	now, plan, name := &making{done: make(chan struct{})}, b.plan, b.name.Value()
	b.making, b.refused = now, nil
	// The app runs a command only as long as it is there itself.
	go func() {
		defer close(now.done)
		now.made, now.err = plan.Make(context.Background(), name)
	}()
	return b, func() tea.Msg {
		<-now.done
		return madeMsg{now}
	}
}

// wait waits until the project has the branch and the directory, or none of them. It says which, because the app has ended
// before the person could see it, and is nil if spl makes no feature.
func (b beginning) wait() error {
	if b.making == nil {
		return nil
	}
	<-b.making.done
	if b.making.err != nil {
		return fmt.Errorf("there is no new feature: %w", b.making.err)
	}
	return fmt.Errorf("the new feature is there: the branch %s, and the directory %s", b.making.made.Branch, b.making.made.Directory)
}

// openBeginning asks for the name of a new feature.
func (m model) openBeginning() (model, tea.Cmd) {
	var cmd tea.Cmd
	m.beginning, m.offset = true, 0
	m.begin, cmd = m.begin.open(m.directory)
	what := ""
	switch { // spl may not have started that session yet
	case m.talk.works():
		what = "an agent works on " + m.talk.about.Feature
	case m.follow.runs():
		what = m.follow.name() + " is still running"
	default:
		return m, cmd
	}
	m.begin.asked++
	m.begin.err = errors.New(what + ". A new feature needs another branch, so wait for its end")
	return m, nil
}

// canBegin says if there is a project that can have features.
func (m model) canBegin() bool {
	return !m.help && m.status != nil && (m.status.Next == nil || m.status.Next.Stage != app.Discovery)
}

// setMade goes on with the conversation about the new feature.
func (m model) setMade(msg madeMsg) (model, tea.Cmd) {
	m.begin.making = nil
	if msg.err != nil {
		m.begin.refused = msg.err
		return m, nil
	}
	m.beginning, m.talking, m.offset = false, true, 0
	var status, talk tea.Cmd
	m, status = m.read("") // the branch names it
	m.talk, talk = m.talk.open(m.directory, msg.made.Directory)
	return m, tea.Batch(status, talk)
}

// body has the line with the name, and what it is for.
func (b beginning) body(width int) (lines []string, chosen int) {
	width = max(width, narrowest)
	switch {
	case b.err != nil:
		return errorPanel(b.err, inner(width)).draw(width), 0
	case b.plan == nil:
		return []string{faint.Render("Reading the project…")}, 0
	}
	text := []string{bold.Render("Name: ") + b.shown(inner(width)-len("Name: ")), ""}
	name := b.name.Value()
	if name == "" {
		name = "split-a-bill"
		text = append(text, app.Wrap("Small letters, digits and hyphens, like "+name+". With that name spl makes", inner(width))...)
	} else {
		text = append(text, app.Wrap("spl makes", inner(width))...)
	}
	made := b.plan.Named(name)
	text = append(text, entry(faint, "the branch    ", made.Branch, inner(width))...)
	text = append(text, entry(faint, "the directory ", made.Directory, inner(width))...)
	text = append(text, entry(faint, "from          ", b.from(), inner(width))...)
	text = append(text, "")
	text = append(text, app.Wrap("Then it asks for your request.", inner(width))...)
	if b.refused != nil {
		text = append(text, entry(bad, "✗ ", b.refused.Error(), inner(width))...)
	}
	return panel{"New feature", text}.draw(width), 0
}

// shown is the end of the name, with the place where the next character goes.
func (b beginning) shown(width int) string {
	b.name.SetWidth(max(width-1, 1))
	return b.name.View()
}

// from warns about the commits of another feature.
func (b beginning) from() string {
	if b.plan.From == b.plan.Base {
		return b.plan.From
	}
	return b.plan.From + ", with all its commits, and not from " + b.plan.Base
}

func (b beginning) hints(overflows bool) []key.Binding {
	back := hint("esc", "back")
	switch {
	case b.making != nil:
		return nil
	case b.typing():
		return []key.Binding{hint("enter", "make it and go on"), back}
	}
	return append(scrollHint(overflows), back, helpHint, quitHint)
}
