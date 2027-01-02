// Command spl shows where a feature of the production line stands, writes the decisions of a person, and runs its loop.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns the exit code: 1 if the command failed, and 2 if it does not exist. The one of spl loop is the
// one of the loop.
func run(args []string, stdout, stderr *os.File) int {
	switch {
	case len(args) == 0 && inTerminal():
		decided, err := tui.Run(tui.New("."))
		return ended(decided, err, stderr)
	case len(args) == 1 && args[0] == "version":
		return version(stdout, stderr)
	case len(args) == 1 && args[0] == "init":
		return onboard(stdout, stderr)
	case len(args) == 3 && args[0] == "feature" && args[1] == "new" && !strings.HasPrefix(args[2], "-"):
		return newFeature(args[2], stdout, stderr)
	case len(args) > 0 && args[0] == "status":
		return status(args[1:], stdout, stderr)
	case len(args) > 0 && args[0] == "diff":
		return diff(args[1:], stdout, stderr)
	case len(args) > 0 && args[0] == "metrics":
		return metrics(args[1:], stdout, stderr)
	case len(args) == 2 && args[0] == "import" && !strings.HasPrefix(args[1], "-"):
		return history(args[1], stdout, stderr)
	case len(args) > 0 && args[0] == "decide":
		return decide(args[1:], stdout, stderr)
	case len(args) > 1 && args[0] == "route" && args[1] == "preview":
		return preview(args[2:], stdout, stderr)
	case len(args) > 3 && slices.Equal(args[:4], []string{"route", "resolve", "--format", "env"}):
		return resolve(args[4:], stdout, stderr)
	case len(args) > 0 && args[0] == "continue":
		return goOn(args[1:], stderr)
	case len(args) > 0 && args[0] == "loop":
		return loop(args[1:], stdout, stderr)
	case len(args) > 2 && args[0] == "usage":
		return session(args[1:], stdout, stderr)
	}
	return usage(stderr)
}

// inTerminal says if a person can use the app: it draws on stdout and reads keys from stdin.
func inTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// ended is the end of the app, with its last decision.
func ended(decided string, err error, stderr io.Writer) int {
	if err != nil {
		if decided != "" {
			say(stderr, "the last decision is in Git: %s", decided)
		}
		return failed(stderr, err)
	}
	return 0
}

func version(stdout, stderr io.Writer) int {
	show(stdout, "spl %s\n", app.Version())
	directory, err := app.FrameworkDir()
	if err != nil {
		return failed(stderr, err)
	}
	show(stdout, "framework %s\n", app.Visible(directory))
	return 0
}

func usage(stderr io.Writer) int {
	show(stderr, "%s", "usage: spl version\n"+
		"       spl init (in a terminal: an agent writes PROJECT.md if there is none or if it is outdated, and a key of yours approves it)\n"+
		"       spl feature new <slug> (makes the branch and the directory. In a terminal the app asks for the request)\n"+
		"       spl status [--json] [feature-dir]\n"+
		"       spl diff <from> <to>\n"+
		"       spl decide <file> <id> <status> (in a terminal: shows the file, and a key of yours decides)\n"+
		"       spl continue [feature-dir] (in a terminal: opens what is next, and a key of yours starts a session)\n"+
		"       spl loop [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]\n"+
		"       spl route preview --stage <stage> [--task <id>] [--agent <name or path>] [feature-dir] [-- <agent arguments>]\n"+
		"       spl import <feature-dir> (adds the sessions and decisions that only the commits of the branch show)\n"+
		"       spl metrics [--export json|csv] [--feature <dir>] [--risk <risk>] [--stage <stage>] [--model <model>]\n"+
		"           (decisions and interventions follow only --feature)\n"+
		"       spl (in a terminal, to open the app)\n")
	return 2
}

func failed(stderr io.Writer, err error) int {
	say(stderr, "%v", err)
	return 1
}

// say prints an error or a warning of spl.
func say(stderr io.Writer, format string, args ...any) {
	show(stderr, "spl: %s\n", fmt.Sprintf(format, args...))
}

// show prints a text of spl. It can quote files and names of Git, which can have any character, so this makes it safe
// and nothing else may print one. A test reads the code for that.
func show(to io.Writer, format string, args ...any) error {
	_, err := io.WriteString(to, app.VisibleLines(fmt.Sprintf(format, args...)))
	return err
}

// pass prints what a program reads, JSON or CSV, as it is. Its texts are safe already.
func pass(stdout io.Writer, out []byte) error {
	_, err := stdout.Write(out)
	return err
}
