package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// findings is the screen with what the review of a feature found.
type findings struct {
	directory, feature string

	to     *app.Point // what the findings are compared with, and nil for HEAD
	review *app.Review
	read   bool // the review is nil if it is not read yet, or if there is none
	err    error
	cursor int
	picker *picker // nil if no point is being chosen

	// The number of the last request. An answer to an earlier one comes too late.
	asked int
}

type reviewMsg struct {
	asked  int
	review *app.Review
	err    error
}

type laterPointsMsg pointsMsg

func (f findings) open(directory, feature string) (findings, tea.Cmd) {
	return findings{directory: directory, feature: feature, asked: f.asked}.readReview()
}

func (f findings) readReview() (findings, tea.Cmd) {
	f.asked++
	f.read, f.err = false, nil
	asked, directory, feature, to := f.asked, f.directory, f.feature, f.to
	return f, func() tea.Msg {
		review, err := app.ReadReview(context.Background(), directory, feature, to)
		return reviewMsg{asked, review, err}
	}
}

func (f findings) readPoints() (findings, tea.Cmd) {
	f.asked++
	asked, directory, feature := f.asked, f.directory, f.feature
	return f, func() tea.Msg {
		points, err := app.ReadPoints(context.Background(), directory, feature)
		return laterPointsMsg{asked, points, err}
	}
}

func (f findings) setReview(msg reviewMsg) findings {
	if msg.asked != f.asked {
		return f
	}
	f.review, f.err, f.read = msg.review, msg.err, true
	if f.review != nil {
		f.cursor = max(min(f.cursor, len(f.review.Findings)-1), 0)
	}
	return f
}

// setPoints lets the person choose from the points that can be later than the review.
func (f findings) setPoints(msg laterPointsMsg) findings {
	if msg.asked != f.asked {
		return f
	}
	if f.err = msg.err; f.err != nil {
		return f
	}
	reviewed := slices.IndexFunc(msg.points, func(p app.Point) bool { return p.Name == f.review.Reviewed.Name })
	if reviewed != none && msg.points[reviewed].Problem == "" {
		f.picker = newPicker(msg.points[reviewed:], nil, &f.review.To)
		f.picker.from, f.picker.cursor = 0, f.picker.to
	}
	return f
}

// ready says if there are findings to choose from, and nothing over them.
func (f findings) ready() bool {
	return f.read && f.err == nil && f.picker == nil && f.review != nil && len(f.review.Findings) > 0
}

// chosen is the finding that enter opens, and nil if there is none.
func (f findings) chosen() *app.Finding {
	if !f.ready() || f.review.Findings[f.cursor].Place.Path == "" {
		return nil
	}
	return &f.review.Findings[f.cursor]
}

// press handles a key. It returns false for one that leaves the screen.
func (f findings) press(msg tea.KeyPressMsg) (next findings, cmd tea.Cmd, stays bool) {
	switch {
	case f.picker != nil:
		next, cmd = f.pick(msg)
		return next, cmd, true
	case key.Matches(msg, backKey):
		return f, nil, false
	case !f.ready():
	case key.Matches(msg, upKey):
		f.cursor = max(f.cursor-1, 0)
	case key.Matches(msg, downKey):
		f.cursor = min(f.cursor+1, len(f.review.Findings)-1)
	case key.Matches(msg, pointsKey):
		next, cmd = f.readPoints()
		return next, cmd, true
	}
	return f, nil, true
}

func (f findings) pick(msg tea.KeyPressMsg) (findings, tea.Cmd) {
	switch {
	case key.Matches(msg, upKey):
		f.picker = f.picker.move(-1)
	case key.Matches(msg, downKey):
		f.picker = f.picker.move(1)
	case key.Matches(msg, openKey):
		f.to, f.picker = &f.picker.points[f.picker.cursor], nil
		return f.readReview()
	case key.Matches(msg, backKey):
		f.picker = nil
	}
	return f, nil
}

// body has all lines of the screen, and the one where the chosen finding or point ends.
func (f findings) body(width int) (lines []string, chosen int) {
	switch {
	case f.picker != nil:
		panel, chosen := f.picker.panel(inner(width))
		return panel.draw(width), chosen
	case !f.read:
		return []string{faint.Render("Reading the findings…")}, 0
	case f.err != nil:
		return errorPanel(f.err, inner(width)).draw(width), 0
	}
	panel, chosen := f.panel(inner(width))
	return panel.draw(width), chosen
}

func (f findings) panel(width int) (panel, int) {
	const title, stale = "Findings", "stale: "
	if f.review == nil {
		return panel{title, []string{"There is no review yet"}}, 0
	}
	lines := app.Wrap(nameOf(f.review.Reviewed)+" → "+nameOf(f.review.To), width)
	if problem := f.review.Reviewed.Problem; problem != "" {
		lines = append(lines, entry(bad, "✗ ", problem, width)...)
	}
	lines = append(lines, "")
	if len(f.review.Findings) == 0 {
		return panel{title, append(lines, "The review has no findings")}, 0
	}
	chosen := 0
	for i, finding := range f.review.Findings {
		mark := "  "
		if i == f.cursor {
			mark = "> "
		}
		lines = append(lines, entry(accent, mark, finding.ID+" — "+finding.Title, width)...)
		about := strings.Join([]string{cmp.Or(finding.Severity, "no severity"),
			cmp.Or(finding.Decision, "no decision"), cmp.Or(finding.File, "no file")}, " · ")
		for _, line := range entry(faint, "    ", about, width) {
			lines = append(lines, faint.Render(line))
		}
		if finding.Stale != "" {
			reason := entry(bad, "    ", stale+finding.Stale, width)
			reason[0] = strings.Replace(reason[0], stale, bad.Render(stale), 1)
			lines = append(lines, reason...)
		}
		if i == f.cursor {
			chosen = len(lines)
		}
	}
	return panel{title, lines}, chosen
}
