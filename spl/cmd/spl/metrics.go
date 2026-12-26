package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// metrics runs spl metrics with the arguments after that word.
func metrics(args []string, stdout, stderr io.Writer) int {
	var filter app.MetricsFilter
	var format *string
	options := flag.NewFlagSet("metrics", flag.ContinueOnError)
	options.SetOutput(io.Discard)
	for name, value := range map[string]**string{"feature": &filter.Feature, "risk": &filter.Risk, "stage": &filter.Stage,
		"model": &filter.Model, "export": &format} {
		options.Func(name, "", once(value))
	}
	if options.Parse(args) != nil || options.NArg() > 0 || format != nil && *format != "json" && *format != "csv" {
		return usage(stderr)
	}
	found, err := app.ReadMetrics(context.Background(), ".", filter)
	if err != nil {
		return failed(stderr, err)
	}
	if err := printFigures(stdout, found, format); err != nil {
		return failed(stderr, err)
	}
	for _, warning := range app.FilterWarnings(found) {
		say(stderr, "warning: %s", warning)
	}
	return 0
}

// printFigures prints an export in this format, or the figures as text if that is nil.
func printFigures(stdout io.Writer, found *app.Metrics, format *string) error {
	if format == nil {
		return show(stdout, "%s", figures(app.Figures(found)))
	}
	out, err := app.Export(found, *format)
	if err != nil {
		return err
	}
	return pass(stdout, out)
}

// figures has a column with the names, and one with what is known.
func figures(all []app.Figure) string {
	var out strings.Builder
	for _, figure := range all {
		name := figure.Name
		for _, line := range app.Wrap(figure.Text, columns-app.FigureNames) {
			fmt.Fprintf(&out, "%-*s%s\n", app.FigureNames, name, line)
			name = ""
		}
	}
	return out.String()
}

// once sets the value of an option, also to an empty one, and refuses a second value, which would hide the first.
func once(value **string) func(string) error {
	return func(text string) error {
		if *value != nil {
			return errors.New("the option is there twice")
		}
		*value = &text
		return nil
	}
}
