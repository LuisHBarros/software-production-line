package app

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
)

// sessions are those of this program. The command line and the terminal interface start them in the same way.
var sessions session.Service

// RunLoop runs scripts/ralph.sh as StartLoop does, and waits for its end. It returns the exit code of the loop, and missed
// says why the run is not recorded, or not all of it.
func RunLoop(directory string, args []string, spl string, stdin, stdout, stderr *os.File) (code int, missed, err error) {
	started, err := StartLoop(directory, args, spl, stdin, stdout, stderr)
	if err != nil {
		return 0, nil, err
	}
	end := started.Wait()
	return end.Code, end.Missed, nil
}

// StartLoop starts scripts/ralph.sh of the framework in a directory with these arguments, and records the
// run. Without --agent, a route that RUN.md, a task or the person has for one of the
// sessions counts, and it is an error if one of them could not start. The loop runs also if the run cannot be recorded,
// and the end of the session then says why. An error means that the loop could not start, also because nobody has looked at
// a commit that a conversation left. spl is the path of a program
// that does RunSession for the command usage: an adapter starts it. A stream that is nil is empty.
func StartLoop(directory string, args []string, spl string, stdin, stdout, stderr *os.File) (*session.Session, error) {
	return startLoop(context.Background(), directory, args, spl, stdin, stdout, stderr)
}

// startLoop is StartLoop with a context that ends what comes before the start.
func startLoop(ctx context.Context, directory string, args []string, spl string, stdin, stdout, stderr *os.File) (*session.Session, error) {
	framework, err := FrameworkDir()
	if err != nil {
		return nil, err
	}
	typed := readLoopArguments(args)
	started := loop.Loop{Script: filepath.Join(framework, "scripts", "ralph.sh"), Directory: directory, Args: args, Spl: spl,
		Stdin: stdin, Stdout: stdout, Stderr: stderr}
	if started.Routed, err = routed(ctx, directory, framework, typed); err != nil {
		return nil, errors.New(redact.New(os.Environ()).Text(err.Error()))
	}
	if started.Routed {
		if started.Variables, err = routingVariables(directory); err != nil {
			return nil, err
		}
		started.Feature = typed.featureIn(directory)
		if !typed.named {
			typed.adapter = routeAdapter
			started.Args = append([]string{agentOption, routeAdapter}, args...)
		}
	}
	root, err := topOf(directory)
	if err == nil { // without a repository the loop says so
		if _, err := nothingUnseen(ctx, root); err != nil { // the plan can be approved in that commit
			return nil, err
		}
	}
	recorder, unknown := newRecorder(directory, framework, args, typed, started.Routed)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return sessions.StartLoop(session.Loop{Loop: started, Root: root, Recorder: recorder, Missed: unknown})
}

// topOf is the root of the worktree that has a directory.
func topOf(directory string) (string, error) { return git(directory, "rev-parse", "--show-toplevel") }

func newRecorder(directory, framework string, args []string, typed loopArguments, routed bool) (*loop.Recorder, error) {
	root, err := topOf(directory)
	if err != nil {
		return nil, err
	}
	about := loop.About{Root: root, Framework: framework, Args: args, Feature: cmp.Or(typed.featureIn(directory), typed.feature), Adapter: typed.adapter,
		AgentArgs: typed.forAgent, Routed: routed}
	return loop.NewRecorder(about)
}

const agentOption = "--agent"

// loopArguments are the arguments of the loop.
type loopArguments struct {
	feature  string
	adapter  string
	named    bool // the adapter is the one after --agent
	tasks    int  // that it finishes at most
	forAgent []string
}

// featureIn is the directory of the feature from the root of the project that has this directory. It is empty if there is
// none, and then the loop refuses it.
func (l loopArguments) featureIn(directory string) string {
	root, err := topOf(directory)
	if err != nil || l.feature == "" {
		return ""
	}
	feature, err := inside(root, l.feature)
	if err != nil {
		return ""
	}
	return feature
}

// readLoopArguments reads the arguments as read_arguments in scripts/ralph.sh does, but leaves it to the loop to
// refuse them.
func readLoopArguments(args []string) loopArguments {
	typed := loopArguments{adapter: cmp.Or(os.Getenv(agentVariable), agents.Default), tasks: 10}
	var plain []string
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--":
			typed.forAgent = args[i+1:]
			i = len(args)
		case arg == agentOption && i+1 < len(args):
			i++
			typed.adapter, typed.named = args[i], true
		case strings.HasPrefix(arg, "-"):
			i = len(args)
		default:
			plain = append(plain, arg)
		}
	}
	if len(plain) > 0 {
		typed.feature = plain[0]
	}
	if len(plain) > 1 {
		if tasks, err := strconv.Atoi(plain[1]); err == nil && tasks > 0 {
			typed.tasks = tasks
		}
	}
	return typed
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
