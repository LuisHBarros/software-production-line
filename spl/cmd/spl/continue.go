package main

import (
	"context"
	"os"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// goOn opens the app with the next action of a feature: the decision, the conversation, or the session that a key of the
// person starts. Without a directory the branch says which feature it is.
func goOn(args []string, stderr *os.File) int {
	feature := strings.Join(args, "")
	if len(args) > 1 || len(args) == 1 && (feature == "" || strings.HasPrefix(feature, "-")) {
		return usage(stderr)
	}
	if err := canDecide(); err != nil {
		return failed(stderr, err)
	}
	if _, err := app.ReadStatus(context.Background(), ".", feature); err != nil { // a wrong directory, for example
		return failed(stderr, err)
	}
	decided, err := tui.Run(tui.Continue(".", feature))
	return ended(decided, err, stderr)
}
