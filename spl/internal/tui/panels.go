package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// panel is a box with a title. Its lines fit in the width that inner has for the one of the box.
type panel struct {
	title string
	lines []string
}

// inner is the width of the text in a box: without its two borders, and a space beside each.
func inner(width int) int { return width - 4 }

func (p panel) draw(width int) []string {
	lines := []string{topOf(p.title, width)}
	for _, line := range p.lines {
		lines = append(lines, sidesOf(line, width))
	}
	return append(lines, bottomOf(width))
}

var border = lipgloss.RoundedBorder()

func topOf(title string, width int) string {
	title = ansi.Truncate(title, width-5, "…")
	rule := strings.Repeat(border.Top, max(width-lipgloss.Width(title)-5, 0))
	return faint.Render(border.TopLeft+border.Top) + " " + accent.Render(title) + " " + faint.Render(rule+border.TopRight)
}

func sidesOf(line string, width int) string {
	space := strings.Repeat(" ", max(inner(width)-lipgloss.Width(line), 0))
	return faint.Render(border.Left) + " " + line + space + " " + faint.Render(border.Right)
}

func bottomOf(width int) string {
	return faint.Render(border.BottomLeft + strings.Repeat(border.Bottom, width-2) + border.BottomRight)
}

// pair draws two panels beside each other, or below each other on a narrow terminal. The second one
// starts at the line start.
func pair(width int, left, right func(width int) panel) (lines []string, start int) {
	if width < sideBySide {
		lines = left(inner(width)).draw(width)
		return append(lines, right(inner(width)).draw(width)...), len(lines)
	}
	half := (width - 1) / 2
	rest := width - 1 - half
	first, second := left(inner(half)), right(inner(rest))
	for len(first.lines) < len(second.lines) {
		first.lines = append(first.lines, "")
	}
	for len(second.lines) < len(first.lines) {
		second.lines = append(second.lines, "")
	}
	drawn := second.draw(rest)
	for i, line := range first.draw(half) {
		lines = append(lines, line+" "+drawn[i])
	}
	return lines, 0
}

func projectPanel(status *app.Status) func(width int) panel {
	return func(width int) panel {
		var lines []string
		row := func(name, value, otherwise string) {
			if value == "" {
				value = otherwise
			}
			lines = append(lines, entry(faint, name, value, width)...)
		}
		row("Project ", status.Project, "")
		row("Branch  ", status.Branch, "none, HEAD is detached")
		row("Feature ", status.Feature, "none")
		return panel{"Status", lines}
	}
}

// entry has a mark or a name in front of a text, and the lines below it start where the text does.
func entry(style lipgloss.Style, mark, text string, width int) []string {
	indent := lipgloss.Width(mark)
	lines := app.Wrap(text, width-indent)
	for i, line := range lines {
		if i == 0 {
			lines[i] = style.Render(mark) + line
		} else {
			lines[i] = strings.Repeat(" ", indent) + line
		}
	}
	return lines
}

// nextPanel leaves out what enter does if that is not about the next action.
func nextPanel(next *app.Next, other bool) func(width int) panel {
	return func(width int) panel {
		title := "Nothing is left"
		if next.Stage != "" {
			title = strings.TrimSpace(next.Stage + " " + next.Task)
		}
		lines := append([]string{bold.Render(title)}, app.Wrap(next.Reason, width)...)
		switch {
		case other:
		case next.File != "":
			lines = append(lines, bold.Render("enter")+" opens the decision")
		case next.Stage == app.Discovery:
			lines = append(lines, bold.Render("spl init")+" on the command line does that")
		case next.IsConversation():
			lines = append(lines, bold.Render("enter")+" opens the conversation")
		}
		return panel{"Next action", lines}
	}
}

func blockersPanel(blockers []app.Blocker, width int) panel {
	if len(blockers) == 0 {
		return panel{"Blockers", []string{good.Render("none")}}
	}
	var lines []string
	for _, blocker := range blockers {
		lines = append(lines, entry(bad, "✗ ", blocker.Kind+": "+blocker.Reason, width)...)
	}
	return panel{"Blockers", lines}
}

// featuresPanel also says in which line of its box the chosen feature ends.
func featuresPanel(features []string, cursor int) func(width int) (panel, int) {
	return func(width int) (panel, int) {
		if len(features) == 0 {
			return panel{"Features", append([]string{"There is no feature yet"}, app.Wrap("n starts one", width)...)}, 0
		}
		lines := append(app.Wrap("None has the name of the branch. Choose one, or press n for a new one:", width), "")
		chosen := 0
		for i, feature := range features {
			mark := "  "
			if i == cursor {
				mark = "> "
			}
			lines = append(lines, entry(accent, mark, feature, width)...)
			if i == cursor {
				chosen = len(lines)
			}
		}
		return panel{"Features", lines}, chosen
	}
}

func keysPanel(help [][2]string, width int) panel {
	names := 0
	for _, line := range help {
		names = max(names, lipgloss.Width(line[0])+2)
	}
	var lines []string
	for _, line := range help {
		name := line[0] + strings.Repeat(" ", names-lipgloss.Width(line[0]))
		lines = append(lines, entry(bold, name, line[1], width)...)
	}
	return panel{"Keys", lines}
}

// errorPanel keeps the lines of an error, because Git can say more in the next one.
func errorPanel(err error, width int) panel {
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(err.Error(), "\t", "    "), "\n") {
		lines = append(lines, app.Wrap(line, width)...)
	}
	return panel{"Error", lines}
}
