package app

import (
	"fmt"
	"strings"
)

// FigureNames is the width of the column with the names of the figures.
const FigureNames = 11

const dot = " · "

// Figure is one line of the figures: what it is about, and what is known. A line without a name goes on with the one
// before it. The text can have what somebody typed as a filter, so print it with Wrap or Visible.
type Figure struct{ Name, Text string }

// Figures has a name and what is known for each of them, with the number of attempts or tasks behind it. The screen and
// spl metrics show these.
func Figures(found *Metrics) []Figure {
	var all []Figure
	add := func(name string, parts ...string) { all = append(all, Figure{name, strings.Join(parts, dot)}) }
	add("Filter", filters(found.Filter)...)
	add("Attempts", fmt.Sprint(len(found.Attempts)), count(found.Retries, "retry", "retries"))
	if len(found.Attempts) > 0 {
		add("", outcomes(found.Outcomes)...)
	}
	add("First pass", firstPass(found.FirstPass)...)
	add("Duration", durations(found.Durations)...)
	add("Per task", perTask(found.Cost)...)
	add("Cost", totalCost(found.Cost)...)
	if sources := costSources(found.Cost); len(sources) > 0 {
		add("", sources...)
	}
	add("Decisions", fmt.Sprint(len(found.Decisions))+" explicit")
	add("Inferred", count(len(found.Inferred), "intervention", "interventions"))
	return all
}

// filters has the feature, and of the others only those that leave something out.
func filters(filter MetricsFilter) []string {
	all := FilterTexts(filter)
	parts := all[:1]
	for i, value := range FilterValues(&filter)[1:] {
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

func outcomes(all Outcomes) []string {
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

func firstPass(first FirstPass) []string {
	parts := []string{"unknown"}
	switch {
	case first.Rate != nil:
		parts = []string{Percent(*first.Rate),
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

func durations(all Durations) []string {
	parts := []string{"unknown"}
	if all.Median != nil && all.P95 != nil {
		parts = []string{"median " + Took(*all.Median), "p95 " + Took(*all.P95)}
	}
	return append(parts, sample(all.Attempts, all.Unknown))
}

// sample says for how many of the attempts the value is known.
func sample(known, unknown int) string {
	return fmt.Sprintf("%d of %s", known, count(known+unknown, "attempt", "attempts"))
}

func perTask(cost Cost) []string {
	parts := []string{"unknown cost"}
	if cost.PerTask != nil {
		parts = append([]string{Dollars(*cost.PerTask)}, marks(cost)...)
	}
	return leftOut(append(parts, count(cost.Tasks, "task", "tasks")), cost.Imported, "task with an imported session",
		"tasks with an imported session")
}

// totalCost leaves it to costSources to say what is estimated.
func totalCost(cost Cost) []string {
	total := []string{"unknown"}
	if cost.Total != nil {
		total = []string{Dollars(*cost.Total)}
	}
	if cost.Partial {
		total = append(total, partial)
	}
	return append(total, sample(cost.Attempts, cost.Unknown))
}

// partial marks a cost that leaves out attempts without one, so it was more.
const partial = "partial"

// marks say why the cost for each task is not exactly what was charged.
func marks(cost Cost) []string {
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

func costSources(cost Cost) []string {
	var parts []string
	for _, one := range []struct {
		Amount
		source string
	}{{cost.Reported, "reported"}, {cost.Estimated, "estimated"}} {
		if one.Attempts == 0 {
			continue
		}
		dollars := "unknown"
		if one.NanoUSD != nil {
			dollars = Dollars(*one.NanoUSD)
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", one.Attempts, one.source, dollars))
	}
	return parts
}
