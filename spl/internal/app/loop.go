package app

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
)

// RunLoop runs scripts/ralph.sh of the framework in a directory with these arguments, and records the
// run. It returns the exit code of the loop. The loop runs also if the run cannot be recorded, and missed
// then says why. An error means that the loop could not start. spl is the path of a program that does RunSession for
// the command usage: an adapter starts it.
func RunLoop(directory string, args []string, spl string, stdin, stdout, stderr *os.File) (code int, missed, err error) {
	framework, err := FrameworkDir()
	if err != nil {
		return 0, nil, err
	}
	recorder, unknown := newRecorder(directory, framework, args)
	started := loop.Loop{Script: filepath.Join(framework, "scripts", "ralph.sh"), Directory: directory, Args: args, Spl: spl,
		Stdin: stdin, Stdout: stdout, Stderr: stderr}
	code, missed, err = started.Run(recorder)
	if unknown != nil {
		missed = unknown
	}
	return code, missed, err
}

func newRecorder(directory, framework string, args []string) (*loop.Recorder, error) {
	root, err := git(directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	about := loop.About{Root: root, Framework: framework, Args: args}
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

// RunSession runs an agent for its adapter, which has this name, and appends the tokens and the cost, and what the
// session does, to the files that the environment names. It returns the exit code of the agent, and does not
// return if a signal ended the agent: Bash tells a person about that.
func RunSession(tool string, command []string, stdin, stdout, stderr *os.File) (code int, err error) {
	end, err := agents.Session{Tool: tool, Command: command, Task: os.Getenv("PL_TASK"), Stage: os.Getenv("PL_STAGE"),
		File: os.Getenv(agents.FileVariable), Events: os.Getenv(agents.EventsVariable),
		Stdin: stdin, Stdout: stdout, Stderr: stderr}.Run()
	switch end.Signal {
	case syscall.SIGKILL, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP: // Go would explain itself after others
		signal.Reset(end.Signal)
		if syscall.Kill(os.Getpid(), end.Signal) == nil {
			time.Sleep(time.Second) // until it comes
		}
	}
	return end.Code, err
}
