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
	out, err := measured(filter, format)
	if err == nil {
		_, err = stdout.Write(out)
	}
	if err != nil {
		return failed(stderr, err)
	}
	return 0
}

// measured is what spl metrics prints: an export in this format, or the figures as text if that is nil.
func measured(filter app.MetricsFilter, format *string) ([]byte, error) {
	if format != nil {
		return app.ExportMetrics(context.Background(), ".", filter, *format)
	}
	found, err := app.ReadMetrics(context.Background(), ".", filter)
	if err != nil {
		return nil, err
	}
	return []byte(figures(app.Figures(found))), nil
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
