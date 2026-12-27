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
)

// RunLoop runs scripts/ralph.sh of the framework in a directory with these arguments, and records the
// run. It returns the exit code of the loop. Without --agent, a route that RUN.md, a task or the person has for one of the
// sessions counts, and it is an error if one of them could not start. The loop runs also if the run cannot be recorded, and missed
// then says why. An error means that the loop could not start. spl is the path of a program that does RunSession for
// the command usage: an adapter starts it.
func RunLoop(directory string, args []string, spl string, stdin, stdout, stderr *os.File) (code int, missed, err error) {
	framework, err := FrameworkDir()
	if err != nil {
		return 0, nil, err
	}
	typed := readLoopArguments(args)
	started := loop.Loop{Script: filepath.Join(framework, "scripts", "ralph.sh"), Directory: directory, Args: args, Spl: spl,
		Stdin: stdin, Stdout: stdout, Stderr: stderr}
	if started.Routed, err = routed(context.Background(), directory, framework, typed); err != nil {
		return 0, nil, errors.New(redact.New(os.Environ()).Text(err.Error()))
	}
	if started.Routed {
		if started.Variables, err = routingVariables(directory); err != nil {
			return 0, nil, err
		}
		started.Feature = typed.featureIn(directory)
		if !typed.named {
			typed.adapter = routeAdapter
			started.Args = append([]string{agentOption, routeAdapter}, args...)
		}
	}
	recorder, unknown := newRecorder(directory, framework, args, typed, started.Routed)
	code, missed, err = started.Run(recorder)
	if unknown != nil {
		missed = unknown
	}
	return code, missed, err
}

func newRecorder(directory, framework string, args []string, typed loopArguments, routed bool) (*loop.Recorder, error) {
	root, err := git(directory, "rev-parse", "--show-toplevel")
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
	root, err := git(directory, "rev-parse", "--show-toplevel")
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
