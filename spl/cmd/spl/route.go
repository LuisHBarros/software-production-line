package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// preview runs spl route preview with the arguments after these words.
func preview(args []string, stdout, stderr io.Writer) int {
	question, ok := routeQuestion(args)
	if !ok {
		return usage(stderr)
	}
	found, err := app.PreviewRoute(context.Background(), ".", question)
	if err == nil {
		err = show(stdout, "%s", previewText(question, found))
	}
	if err != nil {
		return failed(stderr, err)
	}
	for _, warning := range found.Warnings {
		say(stderr, "warning: %s", warning)
	}
	return 0
}

// routeQuestion reads the arguments. The feature can stand before or after the options.
func routeQuestion(args []string) (question app.RouteQuestion, ok bool) {
	if end := slices.Index(args, "--"); end >= 0 {
		args, question.Args = args[:end], args[end+1:]
	}
	var stage, task, agent *string
	options := flag.NewFlagSet("route preview", flag.ContinueOnError)
	options.SetOutput(io.Discard)
	for name, value := range map[string]**string{"stage": &stage, "task": &task, "agent": &agent} {
		options.Func(name, "", once(value))
	}
	var features []string
	for rest := args; ; {
		if options.Parse(rest) != nil {
			return question, false
		}
		if options.NArg() == 0 {
			break
		}
		features = append(features, options.Arg(0))
		rest = options.Args()[1:]
	}
	if stage == nil || len(features) > 1 || slices.Contains(features, "") {
		return question, false
	}
	for _, option := range []struct{ value, to *string }{{stage, &question.Stage}, {task, &question.Task}, {agent, &question.Agent}} {
		if option.value == nil {
			continue
		}
		if *option.value == "" {
			return question, false
		}
		*option.to = *option.value
	}
	question.Feature = strings.Join(features, "")
	return question, true
}

func previewText(question app.RouteQuestion, found *app.RoutePreview) string {
	var out strings.Builder
	row := func(name, text string) { fmt.Fprintf(&out, "%-*s%s\n", names, name, text) }
	one := found.Candidates[0]
	row("Session", strings.TrimSpace(question.Stage+" "+question.Task))
	row("Tool", app.RoutePart(one.Tool, one.Rule))
	row("Model", app.RoutePart(one.Model, one.ModelRule))
	row("Effort", app.RoutePart(one.Effort, one.EffortRule))
	name := "Fallback"
	for _, fallback := range found.Candidates[1:] {
		row(name, app.RouteText(fallback))
		name = ""
	}
	if len(found.Candidates) == 1 {
		row(name, "none")
	}
	// In one line, so that a person can copy it.
	row("Command", or(found.Command, "unknown: the adapter "+one.Tool+" cannot show it without starting the agent"))
	return out.String()
}
