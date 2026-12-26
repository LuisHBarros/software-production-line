package main

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// history runs spl import with the feature after that word.
func history(feature string, stdout, stderr io.Writer) int {
	name, found, err := app.Import(context.Background(), ".", feature)
	if err != nil {
		return failed(stderr, err)
	}
	name, branch := app.Visible(name), app.Visible(cmp.Or(found.Branch, "HEAD"))
	printSessions(stdout, name, branch, found)
	if len(found.Decisions) > 0 {
		decisions := "decisions"
		if len(found.Decisions) == 1 {
			decisions = "decision"
		}
		fmt.Fprintf(stdout, "%d %s of a person added from the commits on %s\n", len(found.Decisions), decisions, branch)
		for _, one := range found.Decisions {
			fmt.Fprintf(stdout, "  %s\n", app.Visible(one.Evidence))
		}
	}
	return 0
}

func printSessions(stdout io.Writer, name, branch string, found *app.Imported) {
	switch {
	case found.Commits == 0 && found.Branch == found.Base:
		fmt.Fprintf(stdout, "%s: no session to add. Commits in %s do not count: switch to the branch of the feature\n", name, branch)
		return
	case found.Commits == 0:
		fmt.Fprintf(stdout, "%s: no session to add. No commit on %s that is not in %s has a trailer of this feature\n",
			name, branch, app.Visible(found.Base))
		return
	case len(found.Attempts) == 0 && len(found.Decisions) > 0:
		fmt.Fprintf(stdout, "%s: no session to add, the database has every one that %s shows\n", name, branch)
		return
	case len(found.Attempts) == 0:
		fmt.Fprintf(stdout, "%s: nothing to add, the database has every session that %s shows\n", name, branch)
		return
	}
	attempts := "attempts"
	if len(found.Attempts) == 1 {
		attempts = "attempt"
	}
	fmt.Fprintf(stdout, "%s: %d %s added from the commits on %s\n", name, len(found.Attempts), attempts, branch)
	for _, one := range found.Attempts {
		outcome := "unknown"
		if one.Outcome != nil {
			outcome = string(*one.Outcome)
		}
		fmt.Fprintf(stdout, "  %s %s, attempt %d: %s\n", *one.Task, one.Stage, one.Number, outcome)
	}
	fmt.Fprintln(stdout, "Git does not say how long they took, which agent it was, what they cost, or which sessions committed nothing.")
}
