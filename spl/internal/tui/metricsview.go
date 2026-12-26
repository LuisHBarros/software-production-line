package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

const dot = " · "

// view is the screen without the footer.
func (m metrics) view() string {
	if m.inside {
		return m.attempt.view()
	}
	chosen := none
	if len(m.items) > 0 {
		chosen = m.items[m.cursor]
	}
	return m.sheet.view(m.offset, m.rows(), chosen)
}

// body is the screen while there are no figures: all lines, and the one with the chosen filter.
func (m metrics) body(width int) (lines []string, chosen int) {
	switch {
	case m.inside:
		return m.attempt.body(width), 0
	case m.picker != nil:
		panel, chosen := m.picker.panel(inner(width))
		return panel.draw(width), chosen
	case m.err != nil:
		return errorPanel(m.err, inner(width)).draw(width), 0
	}
	return []string{faint.Render("Reading the metrics…")}, 0
}

// addLists adds the figures, and a box for each list behind them.
func (m *metrics) addLists() {
	width := inner(m.sheet.width)
	m.sheet.box("Metrics", func() { m.sheet.lines(figures(m.found, width)...) })

	count := len(m.found.Attempts)
	m.addList("Attempts", count, "", func(i int) (int, func(bool) []string) {
		one := m.found.Attempts[i]
		draw := func(chosen bool) []string { return m.attemptRow(one, chosen, width) }
		if m.filter.Feature == nil {
			return 3, draw
		}
		return 2, draw
	})
	note := ""
	if m.filter.Risk != nil || m.filter.Stage != nil || m.filter.Model != nil {
		note = "The filters for risk, stage and model do not count here."
	}
	m.addInterventions("Explicit decisions", m.found.Decisions, note)
	m.addInterventions("Inferred interventions", m.found.Inferred,
		strings.TrimSpace("A program can have done these too. "+note))
}

func (m *metrics) addInterventions(title string, all []app.Intervention, note string) {
	m.addList(title, len(all), note, func(i int) (int, func(bool) []string) {
		draw := func(chosen bool) []string { return m.interventionRow(all[i], chosen, inner(m.sheet.width)) }
		return len(draw(false)), draw
	})
}

// addList adds a box with a note and its items. Each has a height and what draws it.
func (m *metrics) addList(title string, count int, note string, item func(i int) (int, func(bool) []string)) {
	m.sheet.box(title+dot+fmt.Sprint(count), func() {
		if count == 0 {
			m.sheet.lines("none")
			return
		}
		m.lists = append(m.lists, list{len(m.items), m.sheet.boxes[len(m.sheet.boxes)-1]})
		if note != "" {
			m.sheet.lines(faintLines(app.Wrap(note, inner(m.sheet.width)))...)
		}
		for i := range count {
			m.items = append(m.items, m.sheet.item(item(i)))
		}
	})
}

func markOf(chosen bool) string {
	if chosen {
		return "> "
	}
	return "  "
}

func faintLines(lines []string) []string {
	for i, line := range lines {
		lines[i] = faint.Render(line)
	}
	return lines
}

// attemptRow has always the same number of lines, so that a long list needs no time.
func (m metrics) attemptRow(one app.Attempt, chosen bool, width int) []string {
	lines := []string{accent.Render(markOf(chosen)) + strings.Join([]string{
		fmt.Sprintf("%s #%d", stepOf(one), one.Number), outcomeStyle(one).Render(app.Visible(app.Outcome(one))),
		known(one.Risk, " risk")}, dot)}
	if m.filter.Feature == nil {
		lines = append(lines, "    "+faint.Render(shorten(known(&one.Feature, " feature"), width-4)))
	}
	lines = append(lines, "    "+faint.Render(strings.Join([]string{one.StartedAt.Local().Format("Jan _2 15:04"),
		tookOf(one.Duration, " time"), costOf(one, " cost"), known(one.Model, " model")}, dot)))
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return lines
}

// stepOf is the task and the stage of an attempt.
func stepOf(one app.Attempt) string {
	if one.Task == nil {
		return app.Visible(one.Stage)
	}
	return app.Visible(*one.Task + " " + one.Stage)
}

func outcomeStyle(one app.Attempt) lipgloss.Style {
	switch {
	case one.Worked:
		return good
	case one.Outcome == nil:
		return faint
	}
	return bad
}

// known is a value, and says what is unknown if nobody knows it.
func known(value *string, what string) string {
	if value == nil || *value == "" {
		return "unknown" + what
	}
	return app.Visible(*value)
}

func tookOf(duration *time.Duration, what string) string {
	if duration == nil {
		return "unknown" + what
	}
	return app.Took(*duration)
}

func costOf(one app.Attempt, what string) string {
	if one.CostNanoUSD == nil || one.CostSource == nil {
		return "unknown" + what
	}
	return app.Visible(app.Dollars(*one.CostNanoUSD) + " " + string(*one.CostSource))
}

func (m metrics) interventionRow(one app.Intervention, chosen bool, width int) []string {
	about := strings.ReplaceAll(string(one.Kind), "_", " ") + dot + one.At.Local().Format("Jan _2 15:04")
	if m.filter.Feature == nil {
		about += dot + known(&one.Feature, " feature")
	}
	lines := entry(accent, markOf(chosen), about, width)
	return append(lines, faintLines(entry(faint, "    ", strings.ReplaceAll(one.Evidence, "\n", " "), width))...)
}

// figures has a name and what is known for each of them, with the number of attempts or tasks behind it.
func figures(found *app.Metrics, width int) []string {
	var lines []string
	row := func(name string, parts ...string) {
		lines = append(lines, entry(faint, fmt.Sprintf("%-11s", name), strings.Join(parts, dot), width)...)
	}
	row("Filter", filters(found.Filter)...)
	row("Attempts", fmt.Sprint(len(found.Attempts)), count(found.Retries, "retry", "retries"))
	if len(found.Attempts) > 0 {
		row("", outcomes(found.Outcomes)...)
	}
	row("First pass", firstPass(found.FirstPass)...)
	row("Duration", durations(found.Durations)...)
	row("Per task", perTask(found.Cost)...)
	row("Cost", totalCost(found.Cost)...)
	if sources := costSources(found.Cost); len(sources) > 0 {
		row("", sources...)
	}
	row("Decisions", fmt.Sprint(len(found.Decisions))+" explicit")
	row("Inferred", count(len(found.Inferred), "intervention", "interventions"))
	return lines
}

// filters has the feature, and of the others only those that leave something out.
func filters(filter app.MetricsFilter) []string {
	all := filterTexts(filter)
	parts := all[:1]
	for i, value := range valuesOf(&filter)[1:] {
		if *value != nil {
			parts = append(parts, all[i+1])
		}
	}
	return parts
}

func count(number int, one, more string) string {
	if number == 1 {
		return "1 " + one
	}
	return fmt.Sprint(number) + " " + more
}

func outcomes(all app.Outcomes) []string {
	var parts []string
	for _, one := range []struct {
		number int
		name   string
	}{
		{all.Accepted, "accepted"}, {all.ExpectedRed, "expected Red"}, {all.RejectedRed, "rejected Red"},
		{all.Failed, "failed"}, {all.TimedOut, "timed out"}, {all.Cancelled, "cancelled"}, {all.Unknown, "unknown"},
	} {
		if one.number > 0 {
			parts = append(parts, fmt.Sprint(one.number)+" "+one.name)
		}
	}
	return parts
}

func firstPass(first app.FirstPass) []string {
	parts := []string{"unknown"}
	switch {
	case first.Rate != nil:
		parts = []string{app.Percent(*first.Rate),
			fmt.Sprintf("%d of %s", first.Passed, count(first.Finished, "finished task", "finished tasks"))}
	case first.Imported == 0:
		parts = append(parts, "no finished task")
	}
	if first.PartlyImported > 0 {
		parts = append(parts, fmt.Sprintf("%d partly imported, so not passed", first.PartlyImported))
	}
	return leftOut(parts, first.Imported, "imported task", "imported tasks")
}

// leftOut adds how many tasks a figure is not about.
func leftOut(parts []string, number int, one, more string) []string {
	if number == 0 {
		return parts
	}
	return append(parts, count(number, one, more)+", left out")
}

func durations(all app.Durations) []string {
	parts := []string{"unknown"}
	if all.Median != nil && all.P95 != nil {
		parts = []string{"median " + app.Took(*all.Median), "p95 " + app.Took(*all.P95)}
	}
	return append(parts, sample(all.Attempts, all.Unknown))
}

// sample says for how many of the attempts the value is known.
func sample(known, unknown int) string {
	return fmt.Sprintf("%d of %s", known, count(known+unknown, "attempt", "attempts"))
}

func perTask(cost app.Cost) []string {
	parts := []string{"unknown cost"}
	if cost.PerTask != nil {
		parts = append([]string{app.Dollars(*cost.PerTask)}, marks(cost)...)
	}
	return leftOut(append(parts, count(cost.Tasks, "task", "tasks")), cost.Imported, "task with an imported session",
		"tasks with an imported session")
}

// totalCost leaves it to costSources to say what is estimated.
func totalCost(cost app.Cost) []string {
	total := []string{"unknown"}
	if cost.Total != nil {
		total = []string{app.Dollars(*cost.Total)}
	}
	if cost.Partial {
		total = append(total, partial)
	}
	return append(total, sample(cost.Attempts, cost.Unknown))
}

// partial marks a cost that leaves out attempts without one, so it was more.
const partial = "partial"

// marks say why the cost for each task is not exactly what was charged.
func marks(cost app.Cost) []string {
	var marks []string
	if cost.PerTaskPartial {
		marks = append(marks, partial)
	}
	switch {
	case cost.Estimated.Attempts == 0:
	case cost.Reported.Attempts == 0:
		marks = append(marks, "estimated")
	default:
		marks = append(marks, "partly estimated")
	}
	return marks
}

func costSources(cost app.Cost) []string {
	var parts []string
	for _, one := range []struct {
		app.Amount
		source string
	}{{cost.Reported, "reported"}, {cost.Estimated, "estimated"}} {
		if one.Attempts == 0 {
			continue
		}
		dollars := "unknown"
		if one.NanoUSD != nil {
			dollars = app.Dollars(*one.NanoUSD)
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", one.Attempts, one.source, dollars))
	}
	return parts
}
