package main

import (
	"context"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// newFeature runs spl feature new <slug>. In a terminal the app goes on with the request.
func newFeature(slug string, stdout, stderr *os.File) int {
	plan, err := app.PlanFeature(context.Background(), ".")
	if err != nil {
		return failed(stderr, err)
	}
	made, err := plan.Make(context.Background(), slug)
	if err != nil {
		return failed(stderr, err)
	}
	show(stdout, "made the branch %s from %s, and the directory %s\n", made.Branch, plan.From, made.Directory)
	if plan.From != plan.Base {
		say(stderr, "warning: it has all commits of %s, and does not start from %s", plan.From, plan.Base)
	}
	if !inTerminal() {
		show(stdout, "Next: write the request. spl asks for it in a terminal\n")
		return 0
	}
	decided, err := tui.Run(tui.NewIn(".", made.Directory))
	return ended(decided, err, stderr)
}
