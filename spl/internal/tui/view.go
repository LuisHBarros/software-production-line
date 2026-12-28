package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

const (
	sideBySide = 80 // from this width on, panels are beside each other
	narrowest  = 20 // a terminal that is narrower cuts the lines
)

func (m model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	if m.width == 0 { // the size comes with the first message
		return view
	}
	if text, ok := m.cover(); ok {
		view.SetContent(text + "\n" + m.footer(false))
		return view
	}
	lines, chosen := m.body()
	rows, top := m.rows(), m.offset
	if m.choosing() || !m.help && m.inList() {
		// The line below shows that the list goes on, or its end.
		top = max(chosen+2-rows, 0)
	}
	footer := m.footer(len(lines) > rows)
	lines = lines[min(top, len(lines)):min(top+rows, len(lines))]
	view.SetContent(strings.Join(lines, "\n") + strings.Repeat("\n", rows-len(lines)+1) + footer)
	return view
}

// cover is a screen over the home screen that draws its rows itself. The others, and all of them while there is nothing
// to show, have a body.
func (m model) cover() (text string, ok bool) {
	switch {
	case m.help:
	case m.following:
		return m.follow.view(), true
	case m.deciding:
		if m.decision.ready() {
			return m.decision.view(), true
		}
	case m.talking:
		return m.talk.view(), m.talk.ready()
	case m.stepping:
		return m.step.view(), m.step.ready()
	case m.comparing && m.diff.ready():
		text = m.diff.view()
		if m.diff.below() > 0 {
			text += "\n" + m.decision.panel()
		}
		return text, true
	case m.comparing:
	case m.measuring && m.metrics.ready():
		return m.metrics.view(), true
	}
	return "", false
}

// inList says if the screen over the home screen is a list with a chosen line.
func (m model) inList() bool {
	if m.comparing {
		return m.diff.picker != nil
	}
	if m.measuring {
		return !m.metrics.inside && m.metrics.picker != nil
	}
	return m.reviewing && (m.findings.picker != nil || m.findings.ready())
}

// rows is what the footer leaves.
func (m model) rows() int { return max(m.height-1, 1) }

// body has all lines above the footer, also those that do not fit, and which of them has the chosen
// feature, finding, filter or point.
func (m model) body() (lines []string, chosen int) {
	width := max(m.width, narrowest)
	switch {
	case m.help:
		return keysPanel(m.keys(), inner(width)).draw(width), 0
	case !m.isCovered() && m.follow.session != nil:
		about := m.follow.about(width)
		lines, chosen = m.home(width)
		return append(about, lines...), len(about) + chosen
	case m.deciding:
		return m.decision.body(width), 0
	case m.talking:
		return m.talk.body(width), 0
	case m.beginning:
		return m.begin.body(width)
	case m.stepping:
		return m.step.body(width), 0
	case m.comparing:
		return m.diff.body(width)
	case m.reviewing:
		return m.findings.body(width)
	case m.measuring:
		return m.metrics.body(width)
	}
	return m.home(width)
}

// home is the home screen itself.
func (m model) home(width int) (lines []string, chosen int) {
	switch {
	case m.err != nil:
		return errorPanel(m.err, inner(width)).draw(width), 0
	case m.status == nil:
		return []string{faint.Render("Reading the status…")}, 0
	case m.status.Next == nil:
		features := featuresPanel(m.status.Features, m.cursor)
		lines, start := pair(width, projectPanel(m.status), func(width int) panel {
			panel, line := features(width)
			chosen = line
			return panel
		})
		// Before them, because the list can be longer than the screen.
		decided := m.decidedPanel(width)
		return append(decided, lines...), len(decided) + start + chosen
	}
	lines, _ = pair(width, projectPanel(m.status), nextPanel(m.status.Next, m.goesBack()))
	lines = append(lines, blockersPanel(m.status.Next.Blockers, inner(width)).draw(width)...)
	if m.goesBack() {
		lines = append(lines, m.talk.panel(inner(width)).draw(width)...)
	}
	return append(lines, m.decidedPanel(width)...), 0
}

// decidedPanel has the last decision, if there is one.
func (m model) decidedPanel(width int) []string {
	if m.decided.text == "" {
		return nil
	}
	text := app.Wrap(m.decided.text, inner(width))
	if m.decided.problem != "" {
		text = append(text, entry(bad, "✗ ", m.decided.problem, inner(width))...)
	}
	return panel{"Decided", text}.draw(width)
}

// keys is the help of the screen.
func (m model) keys() [][2]string {
	switch {
	case m.following:
		return followHelp
	case m.deciding:
		return decisionHelp
	case m.talking:
		return talkHelp
	case m.beginning:
		return beginningHelp
	case m.stepping:
		return stepHelp
	case m.comparing && m.diff.finding != nil:
		return findingHelp
	case m.comparing:
		return diffHelp
	case m.reviewing:
		return findingsHelp
	case m.measuring && m.metrics.inside:
		return attemptHelp
	case m.measuring:
		return metricsHelp
	}
	return homeHelp
}
