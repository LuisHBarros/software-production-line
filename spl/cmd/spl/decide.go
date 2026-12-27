package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// decide runs spl decide with the arguments after that word. It only opens the screen for the decision: a person
// decides there, with a key.
func decide(args []string, stdout, stderr *os.File) int {
	if len(args) != 3 || slices.Contains(args, "") {
		return usage(stderr)
	}
	file, of, value := args[0], args[1], args[2]
	err := app.MayDecide()
	if err == nil && !inTerminal() {
		err = errors.New("the output is no terminal, so nobody can see what they decide")
	}
	if err == nil {
		err = app.CanDecide(context.Background(), ".", file, of, value)
	}
	if err != nil {
		return failed(stderr, err)
	}
	decided, err := tui.Run(tui.Decide(".", file, of, value))
	switch {
	case decided == "" && err == nil:
		return failed(stderr, errors.New("nothing was decided"))
	case decided == "":
		return failed(stderr, fmt.Errorf("nothing was decided: %w", err))
	}
	if err := show(stdout, "%s\n", decided); err != nil {
		return failed(stderr, err)
	}
	if err != nil { // the decision is in Git nevertheless
		say(stderr, "warning: %v", err)
	}
	return 0
}
