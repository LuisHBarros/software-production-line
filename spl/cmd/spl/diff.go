package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// diff runs spl diff with the arguments after that word.
func diff(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] == "" || args[1] == "" {
		return usage(stderr)
	}
	points, err := app.FindPoints(context.Background(), ".", args...)
	if err != nil {
		return failed(stderr, err)
	}
	from, to := points[0], points[1]
	files, err := app.Compare(context.Background(), ".", from, to, false)
	if err != nil {
		return failed(stderr, err)
	}
	text := differences(files)
	if len(files) == 0 {
		text = fmt.Sprintf("Nothing differs between %s and %s\n", app.Visible(from.Label), app.Visible(to.Label))
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return failed(stderr, err)
	}
	return 0
}

// differences has the files, hunks and lines as git diff prints them, with a title of one line for each
// file. It is for a person: git apply cannot read it.
func differences(files []app.File) string {
	var out strings.Builder
	for i, file := range files {
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(file.Heading() + "\n")
		for _, hunk := range file.Hunks {
			out.WriteString(hunk.Heading() + "\n")
			for _, line := range hunk.Lines {
				out.WriteString(line.Sign + line.Text + line.End() + "\n")
			}
		}
	}
	return out.String()
}
