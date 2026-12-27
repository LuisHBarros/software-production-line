package main

import (
	"context"
	"errors"
	"os"
	"slices"

	tea "charm.land/bubbletea/v2"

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
	ended, err := tea.NewProgram(tui.Decide(".", file, of, value)).Run()
	if err != nil {
		return failed(stderr, err)
	}
	decided := tui.Decided(ended)
	if decided == "" {
		return failed(stderr, errors.New("nothing was decided"))
	}
	if err := show(stdout, "%s\n", decided); err != nil {
		return failed(stderr, err)
	}
	return 0
}
