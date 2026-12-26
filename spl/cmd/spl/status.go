package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// status runs spl status with the arguments after that word.
func status(args []string, stdout, stderr io.Writer) int {
	asJSON, feature := false, ""
	for _, arg := range args {
		switch {
		case arg == "--json":
			asJSON = true
		case arg == "" || strings.HasPrefix(arg, "-") || feature != "":
			return usage(stderr)
		default:
			feature = arg
		}
	}
	found, err := app.ReadStatus(context.Background(), ".", feature)
	if err == nil && asJSON {
		err = writeJSON(stdout, found)
	} else if err == nil {
		_, err = io.WriteString(stdout, text(found))
	}
	if err != nil {
		return failed(stderr, err)
	}
	return 0
}

func writeJSON(stdout io.Writer, found *app.Status) error {
	var text strings.Builder
	out := json.NewEncoder(&text)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	if err := out.Encode(found); err != nil {
		return err
	}
	_, err := io.WriteString(stdout, app.VisibleJSON(text.String()))
	return err
}

// The text has a column with names, and one with what they stand for.
const (
	columns = 80
	names   = 10
)

func text(status *app.Status) string {
	var out strings.Builder
	row := func(name string, lines ...string) {
		for _, line := range lines {
			fmt.Fprintf(&out, "%-*s%s\n", names, name, line)
			name = ""
		}
	}
	row("Project", wrap(status.Project)...)
	row("Branch", wrap(or(status.Branch, "none, HEAD is detached"))...)
	next := status.Next
	switch {
	case next != nil:
		row("Feature", wrap(or(status.Feature, "none"))...)
	case len(status.Features) == 0:
		row("Feature", "none: there is no feature yet")
	default:
		row("Feature", "none matches the branch. Choose one with spl status <feature-dir>:")
		for _, feature := range status.Features {
			row("", wrap(feature)...)
		}
	}
	if next == nil {
		return out.String()
	}
	row("Next", strings.TrimSpace(or(next.Stage, "nothing")+" "+next.Task))
	row("", wrap(next.Reason)...)
	row("Blockers", blockers(next.Blockers)...)
	return out.String()
}

func or(text, otherwise string) string {
	if text == "" {
		return otherwise
	}
	return text
}

func blockers(found []app.Blocker) []string {
	if len(found) == 0 {
		return []string{"none"}
	}
	var lines []string
	for _, blocker := range found {
		mark := "- "
		for _, line := range app.Wrap(blocker.Kind+": "+blocker.Reason, columns-names-len(mark)) {
			lines = append(lines, mark+line)
			mark = "  "
		}
	}
	return lines
}

// wrap breaks a text into the lines of the second column.
func wrap(text string) []string { return app.Wrap(text, columns-names) }
