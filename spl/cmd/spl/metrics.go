package main

import (
	"context"
	"errors"
	"flag"
	"io"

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
	if options.Parse(args) != nil || options.NArg() > 0 || format == nil || *format != "json" && *format != "csv" {
		return usage(stderr)
	}
	out, err := app.ExportMetrics(context.Background(), ".", filter, *format)
	if err == nil {
		_, err = stdout.Write(out)
	}
	if err != nil {
		return failed(stderr, err)
	}
	return 0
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
