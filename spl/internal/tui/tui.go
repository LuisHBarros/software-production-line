// Package tui is the terminal interface of spl. It only shows what internal/app says, and has no rule
// of the workflow.
package tui

import (
	"context"
	"errors"
	"os"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// model is the home screen, and the findings, the metrics, the diff, the conversation, the decision, the name of a new feature,
// the next session and the log of one that can be over it.
type model struct {
	directory     string
	width, height int

	status *app.Status // the last one that could be read, or nil
	err    error       // of the last request. The screen shows it instead of the status
	wanted string      // the feature that was asked for. Without one the branch says which it is
	// The number of the last request. An answer to an earlier one comes too late.
	asked int
	// features is the status that had the features to choose from, for the way back to them.
	features *app.Status
	cursor   int // the chosen one of the features

	help   bool
	offset int // the first line on the screen, if not all of them fit

	reviewing bool // the screen is the findings, unless the diff is over them
	findings  findings
	measuring bool // the screen is the metrics, unless the diff is over them
	metrics   metrics
	comparing bool // the screen is the diff
	diff      diff
	talking   bool // the screen is the conversation with an agent, unless the decision is over it
	talk      talk // it goes on also if the screen is another one
	deciding  bool // the screen is a decision
	decision  decision
	alone     bool // there is only that one, and the app ends after it
	decided   done // the last decision, until the person goes on
	beginning bool // the screen asks for the name of a new feature
	begin     beginning
	following bool // the screen is the log of the session, over all others
	follow    follow
	stepping  bool // the screen is the session that is next
	step      step
	atOnce    bool    // the app does the next action as soon as it knows one
	last      held    // the last key
	first     tea.Cmd // what the app does at its start beside reading the status, or nil

	stopped os.Signal // what ends the app, or nil
}

// New is the app for the project that has this directory.
func New(directory string) tea.Model { return model{directory: directory} }

func (m model) Init() tea.Cmd {
	if m.alone {
		return m.decision.request()
	}
	return tea.Batch(m.request(), m.first)
}

type statusMsg struct {
	asked  int
	status *app.Status
	err    error
}

// request asks for the status without stopping the app.
func (m model) request() tea.Cmd {
	asked, directory, feature := m.asked, m.directory, m.wanted
	return func() tea.Msg {
		status, err := app.ReadStatus(context.Background(), directory, feature)
		return statusMsg{asked, status, err}
	}
}

// read asks for the status of a feature. What is on the screen stays until the answer is there.
func (m model) read(feature string) (model, tea.Cmd) {
	m.asked++
	m.wanted = feature
	return m, m.request()
}

// set takes the answer. If it is an error, the keys for the feature still work with the status before it.
func (m model) set(msg statusMsg) model {
	if msg.asked != m.asked {
		return m
	}
	before := m.content()
	if m.err = msg.err; m.err == nil {
		m.status = msg.status
		if m.status.Next == nil {
			m = m.setFeatures()
		}
	}
	if m.help || m.isCovered() { // the offset is the one of that screen
		return m
	}
	if m.content() != before {
		m.offset = 0
	}
	return m.scroll(0)
}

// content says what the home screen is about.
func (m model) content() string {
	switch {
	case m.err != nil:
		return "error"
	case m.status == nil:
		return ""
	}
	return "status of " + m.status.Feature
}

// setFeatures keeps the chosen feature if the new list has it.
func (m model) setFeatures() model {
	features := m.status.Features
	if m.features != nil && m.cursor < len(m.features.Features) {
		if place := slices.Index(features, m.features.Features[m.cursor]); place != none {
			m.cursor = place
		}
	}
	m.cursor = max(min(m.cursor, len(features)-1), 0)
	m.features = m.status
	return m
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.diff, _ = m.diff.update(msg)
		m.metrics = m.metrics.resize(msg.Width, msg.Height)
		m.follow = m.follow.resize(msg.Width, msg.Height)
		m.talk = m.talk.resize(msg.Width, msg.Height)
		m.step = m.step.resize(msg.Width, msg.Height)
		m = m.fit().scroll(0)
	case statusMsg:
		if m = m.set(msg); m.atOnce && msg.asked == m.asked && m.err == nil && m.status.Next != nil {
			m.atOnce = false
			return m.goesOn()
		}
	case reviewMsg:
		m.findings = m.findings.setReview(msg)
	case laterPointsMsg:
		m.findings = m.findings.setPoints(msg)
	case metricsMsg:
		m.metrics = m.metrics.set(msg)
	case attemptMsg:
		m.metrics.attempt = m.metrics.attempt.set(msg)
	case questionMsg:
		return m.setQuestion(msg)
	case decidedMsg:
		return m.setDecided(msg)
	case stepMsg:
		return m.setStep(msg)
	case openMsg:
		m.step = m.step.setOpen(msg)
	case startedMsg:
		return m.setStarted(msg)
	case newsMsg:
		return m.setNews(msg)
	case stoppedMsg:
		m.follow = m.follow.setStopped(msg)
	case talkMsg:
		return m.setTalk(msg)
	case planMsg:
		m.begin = m.begin.set(msg)
	case madeMsg:
		return m.setMade(msg)
	case stopMsg:
		m.stopped = msg.signal
		return m.quit()
	case tea.KeyPressMsg:
		return m.press(msg)
	default:
		var cmd tea.Cmd
		if m.deciding {
			m.decision, cmd = m.decision.typed(msg)
			return m, cmd
		}
		if m.talking {
			m.talk, cmd = m.talk.typed(msg)
			return m, cmd
		}
		if m.beginning {
			m.begin, cmd = m.begin.typed(msg)
			return m, cmd
		}
		m.diff, cmd = m.diff.update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) press(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	typing := m.comparing && m.diff.search.typing || m.deciding && m.decision.typing() ||
		m.talking && !m.deciding && m.talk.typing() || m.beginning && m.begin.typing()
	m.last = m.last.press(msg)
	switch {
	case key.Matches(msg, stopKey):
		return m.quit()
	case m.decision.writing != nil, m.begin.making != nil: // no other key does something now
		return m, nil
	case m.follow.asking, m.talk.asking, m.step.asking:
		return m.answer(msg)
	case key.Matches(msg, quitKey) && !typing:
		return m.leave()
	case key.Matches(msg, helpKey) && !typing, m.help && key.Matches(msg, backKey):
		m.help, m.offset = !m.help, 0
	case !m.help && m.isCovered() && !m.scrollsLines(msg):
		return m.pressCover(msg)
	case key.Matches(msg, upKey):
		return m.move(-1), nil
	case key.Matches(msg, downKey):
		return m.move(1), nil
	case !m.help && !m.isCovered():
		return m.pressHome(msg)
	}
	return m, nil
}

// isCovered says if another screen is over the home screen.
func (m model) isCovered() bool {
	return m.comparing || m.reviewing || m.measuring || m.deciding || m.talking || m.beginning || m.stepping || m.following
}

// pressCover handles a key on the screen that is over the home screen. The way back reads the status
// again, because it can be old by now.
func (m model) pressCover(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.offset = 0
	m, cmd := m.pressTop(msg)
	switch {
	case m.isCovered():
		return m, cmd
	case m.alone:
		return m, tea.Quit
	}
	return m.read(m.wanted)
}

// pressTop handles a key on the one of these screens that the person sees.
func (m model) pressTop(msg tea.KeyPressMsg) (model, tea.Cmd) {
	switch {
	case m.following:
		m.follow, m.following = m.follow.press(msg)
		return m, nil
	case m.deciding:
		var cmd tea.Cmd
		m.decision, cmd, m.deciding = m.decision.press(msg)
		if !m.deciding {
			m = m.fit()
		}
		return m, cmd
	case m.talking:
		return m.pressTalk(msg)
	case m.beginning:
		var cmd tea.Cmd
		m.begin, cmd, m.beginning = m.begin.press(msg)
		return m, cmd
	case m.stepping:
		return m.pressStep(msg)
	case m.comparing:
		return m.pressDiff(msg)
	case m.reviewing:
		return m.pressFindings(msg)
	}
	return m.pressMetrics(msg)
}

func (m model) pressHome(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.decided = done{}
	m.atOnce = m.atOnce && key.Matches(msg, openKey)
	switch {
	case key.Matches(msg, openKey) && m.choosing():
		feature := m.status.Features[m.cursor]
		m.status, m.offset = nil, 0
		return m.read(feature)
	case key.Matches(msg, openKey):
		return m.goesOn()
	case key.Matches(msg, againKey):
		return m.read(m.wanted)
	case key.Matches(msg, newKey) && m.canBegin():
		return m.openBeginning()
	case key.Matches(msg, logKey) && m.follow.session != nil:
		m.following, m.offset = true, 0
	case key.Matches(msg, diffKey) && m.canCompare():
		m.comparing, m.offset = true, 0
		m.diff, cmd = m.diff.open(m.directory, m.status.Feature)
	case key.Matches(msg, findingsKey) && m.canCompare():
		m.reviewing, m.offset = true, 0
		m.findings, cmd = m.findings.open(m.directory, m.status.Feature)
	case key.Matches(msg, metricsKey) && m.canMeasure():
		m.measuring, m.offset = true, 0
		m.metrics, cmd = m.metrics.open(m.directory, m.status.Feature)
	case key.Matches(msg, backKey) && m.canGoBack():
		m.status, m.err, m.offset = m.features, nil, 0
		return m.read("")
	}
	return m, cmd
}

// pressMetrics handles a key on the screen with the metrics. The diff of an attempt is over it.
func (m model) pressMetrics(msg tea.KeyPressMsg) (model, tea.Cmd) {
	var cmd tea.Cmd
	if one := m.metrics.attempt; m.metrics.inside && one.canCompare() && key.Matches(msg, diffKey) {
		m.comparing = true
		m.diff, cmd = m.diff.openPoints(m.directory, one.about.Feature, one.record.Before, one.record.After)
		return m, cmd
	}
	m.metrics, cmd, m.measuring = m.metrics.press(msg)
	return m, cmd
}

// pressFindings handles a key on the screen with the findings. The diff of one of them is over it.
func (m model) pressFindings(msg tea.KeyPressMsg) (model, tea.Cmd) {
	var cmd tea.Cmd
	if finding := m.findings.chosen(); finding != nil && key.Matches(msg, openKey) {
		m.comparing = true
		m.findings.asked++ // points that are still being read would hide the findings later
		m.diff, cmd = m.diff.openFinding(m.directory, m.findings.feature, *m.findings.review, *finding)
		var question tea.Cmd
		m.decision, question = m.decision.open(m.directory, m.findings.review.File, finding.ID)
		m.decision.finding = finding
		return m.fit(), tea.Batch(cmd, question)
	}
	m.findings, cmd, m.reviewing = m.findings.press(msg)
	return m, cmd
}

// pressDiff handles a key on the screen with the diff. If it is the one of a finding, some keys are for the decision
// about that: those that decide, while the finding is on the screen too, and the one that shows all of it.
func (m model) pressDiff(msg tea.KeyPressMsg) (model, tea.Cmd) {
	var cmd tea.Cmd
	if m.diff.finding != nil && m.diff.ready() && !m.diff.search.typing {
		onScreen := m.diff.below() > 0
		switch {
		case onScreen && (m.decision.takes(msg) || m.decision.unseen && key.Matches(msg, openKey)):
			m.diff.pointsAsked++ // points that are still being read would hide what becomes of the decision
			m.decision, cmd, _ = m.decision.press(msg)
			return m, cmd
		case key.Matches(msg, openKey):
			m.diff.pointsAsked++
			m.deciding = true
			return m.fit(), nil
		}
	}
	m.diff, cmd, m.comparing = m.diff.press(msg)
	return m, cmd
}

// setQuestion also reads the findings again if one has the ID of another by now, for the way back to them.
func (m model) setQuestion(msg questionMsg) (model, tea.Cmd) {
	if m.talking && msg.question != nil {
		msg.question.InConversation()
	}
	m.decision = m.decision.set(msg)
	if msg.asked != m.decision.asked || !errors.Is(m.decision.err, errAnother) {
		return m, nil
	}
	var cmd tea.Cmd
	m.findings, cmd = m.findings.readReview()
	return m, cmd
}

// fit gives the decision its room: the whole screen, or what the diff leaves for a finding.
func (m model) fit() model {
	below := m.diff.below()
	if m.decision.small = m.comparing && !m.deciding && below > 0; m.decision.small {
		m.decision = m.decision.resize(m.width, below+1).home()
		return m
	}
	m.decision = m.decision.resize(m.width, m.height)
	return m
}

// move goes to another feature, or scrolls if there is none to choose.
func (m model) move(by int) model {
	if !m.choosing() {
		return m.scroll(by)
	}
	m.cursor = min(max(m.cursor+by, 0), len(m.status.Features)-1)
	return m
}

// scrollsLines says if the arrows scroll an error of the screen over the home screen, as they do there.
func (m model) scrollsLines(msg tea.KeyPressMsg) bool {
	var err error
	switch {
	case m.following:
	case m.deciding:
		err = m.decision.err
	case m.talking:
		err = m.talk.err
	case m.beginning:
		err = m.begin.err
	case m.stepping:
		err = m.step.err
	case m.comparing && m.diff.picker == nil:
		err = m.diff.err
	case m.comparing:
	case m.measuring:
		err = m.metrics.problem()
	case m.findings.picker == nil:
		err = m.findings.err
	}
	return err != nil && (key.Matches(msg, upKey) || key.Matches(msg, downKey))
}

func (m model) scroll(by int) model {
	lines, _ := m.body()
	m.offset = min(max(m.offset+by, 0), max(len(lines)-m.rows(), 0))
	return m
}

// choosing says if the arrows choose a feature.
func (m model) choosing() bool {
	return !m.help && !m.isCovered() && m.err == nil &&
		m.status != nil && m.status.Next == nil && len(m.status.Features) > 0
}

// canGoBack says if there are features to go back to, from one of them or from an error.
func (m model) canGoBack() bool {
	return !m.help && m.wanted != "" && (m.err != nil || m.status != nil)
}

// canCompare says if there is a feature with points to compare.
func (m model) canCompare() bool {
	return !m.help && m.status != nil && m.status.Next != nil && m.status.Feature != ""
}

// canMeasure says if there is a project with metrics, which needs no feature.
func (m model) canMeasure() bool { return !m.help && m.status != nil }
