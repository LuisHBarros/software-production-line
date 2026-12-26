package app

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
)

// RunLoop runs scripts/ralph.sh of the framework in a directory with these arguments, and records the
// run. It returns the exit code of the loop. The loop runs also if the run cannot be recorded, and missed
// then says why. An error means that the loop could not start.
func RunLoop(directory string, args []string, stdin, stdout, stderr *os.File) (code int, missed, err error) {
	framework, err := FrameworkDir()
	if err != nil {
		return 0, nil, err
	}
	recorder, unknown := newRecorder(directory, framework, args, term.IsTerminal(int(stdin.Fd())))
	started := loop.Loop{Script: filepath.Join(framework, "scripts", "ralph.sh"), Directory: directory, Args: args,
		Stdin: stdin, Stdout: stdout, Stderr: stderr}
	code, missed, err = started.Run(recorder)
	if unknown != nil {
		missed = unknown
	}
	return code, missed, err
}

func newRecorder(directory, framework string, args []string, terminal bool) (*loop.Recorder, error) {
	root, err := git(directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	about := loop.About{Root: root, Framework: framework, Args: args, Terminal: terminal}
	about.Feature, about.Adapter, about.AgentArgs = loopArguments(args)
	if feature, err := inside(root, about.Feature); err == nil {
		about.Feature = feature // otherwise the loop refuses it
	}
	return loop.NewRecorder(about)
}

// loopArguments reads the arguments as read_arguments in scripts/ralph.sh does, but leaves it to the loop to
// refuse them.
func loopArguments(args []string) (feature, adapter string, forAgent []string) {
	adapter = os.Getenv("PRODUCTION_LINE_AGENT")
	if adapter == "" {
		adapter = agents.Default
	}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--":
			return feature, adapter, args[i+1:]
		case arg == "--agent" && i+1 < len(args):
			i++
			adapter = args[i]
		case strings.HasPrefix(arg, "-"):
			return feature, adapter, nil
		case feature == "":
			feature = arg
		}
	}
	return feature, adapter, nil
}
