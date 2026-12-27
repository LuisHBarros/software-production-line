package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// How the sessions of a loop get their routes. The loop knows only one adapter, adapters/route.sh. For each session
// that one asks for the route with ResolveRoute, and then becomes the adapter of the tool.

const (
	// routeAdapter is the name of the adapter that asks for the route.
	routeAdapter = "route"
	// agentVariable names the adapter of a session if nothing else does.
	agentVariable = "PRODUCTION_LINE_AGENT"
)

// adapterPath is the path of an adapter, which is a name or a path from this directory, as ralph.sh finds it.
func adapterPath(framework, directory, adapter string) string {
	switch {
	case !strings.Contains(adapter, "/"):
		return filepath.Join(framework, "adapters", adapter+".sh")
	case !filepath.IsAbs(adapter):
		return filepath.Join(directory, adapter)
	}
	return adapter
}

// asksForRoute says if the adapter with this path is the one of the framework that asks for the route, or a copy of it.
// A person can have another one with the same name.
func asksForRoute(framework, path string) bool {
	own := adapterPath(framework, "", routeAdapter)
	if path == own {
		return true
	}
	text, err := os.ReadFile(own)
	if err != nil {
		return false
	}
	info, err := os.Stat(path) // reading something else than a file could wait for ever
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(text)) {
		return false
	}
	found, err := os.ReadFile(path)
	return err == nil && bytes.Equal(found, text)
}

// StartedRoute is how a session starts that an adapter has asked for.
type StartedRoute struct {
	Adapter       string   // the path of the adapter of the tool
	Model, Effort string   // for that adapter, and empty if a rule does not say it
	About         string   // the session and its route with the rules, for a person and without secrets
	Warnings      []string // about the files with the rules
}

// ResolveRoute has the route of the session that an adapter is about to start in this directory, with these arguments
// for the agent. PL_STAGE and PL_TASK name the session. It checks the adapters as PreviewRoute does, and writes the
// route down for spl loop if that wants it.
func ResolveRoute(ctx context.Context, directory string, args []string) (*StartedRoute, error) {
	secrets := redact.New(os.Environ())
	found, err := resolveRoute(ctx, directory, args, secrets)
	if err != nil {
		return nil, errors.New(secrets.Text(err.Error()))
	}
	found.About = secrets.Text(found.About)
	return found, nil
}

func resolveRoute(ctx context.Context, directory string, args []string, secrets *redact.Secrets) (*StartedRoute, error) {
	question := RouteQuestion{Stage: os.Getenv("PL_STAGE"), Task: os.Getenv("PL_TASK"), Args: args}
	if question.Stage == "" {
		return nil, errors.New("PL_STAGE is not set: only the adapter route.sh asks for the route of its session")
	}
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	framework, err := FrameworkDir()
	if err != nil {
		return nil, err
	}
	if err := committedRules(root); err != nil {
		return nil, err
	}
	if question.Feature, err = startedFeature(root, question); err != nil {
		return nil, err
	}
	preview, err := resolve(root, question)
	if err != nil {
		return nil, err
	}
	about := dryRun{framework: framework, directory: directory, root: root, question: question, secrets: secrets}
	if _, err := about.all(ctx, preview.Candidates); err != nil {
		return nil, err
	}
	first := preview.Candidates[0]
	asked := withArguments(first, args)
	found := &StartedRoute{Model: first.Model, Effort: first.Effort, Warnings: preview.Warnings,
		About: fmt.Sprintf("%s %s runs with %s", question.Task, question.Stage, RouteText(asked))}
	if found.Adapter, err = about.adapter(first); err != nil {
		return nil, err
	}
	if strings.Contains(found.Adapter, "\n") { // each value has one line
		return nil, fmt.Errorf("the path of the adapter %q has a line break", found.Adapter)
	}
	if file := os.Getenv(loop.RouteVariable); file != "" {
		line := loop.SessionRoute{Task: question.Task, Stage: question.Stage, Tool: agents.Tool(first.Tool),
			Model: asked.Model, Effort: asked.Effort, Rule: first.Rule}
		if err := line.AppendTo(file); err != nil {
			found.Warnings = append(found.Warnings, fmt.Sprintf("the route of this session is not recorded: %v", err))
		}
	}
	return found, nil
}

// startedFeature is the feature of the session that an adapter is about to start. spl loop says it, and ralph.sh alone
// has it in a file. It is empty without a loop, and then the branch says it.
func startedFeature(root string, question RouteQuestion) (string, error) {
	if feature := os.Getenv(loop.FeatureVariable); feature != "" {
		return feature, nil
	}
	running, err := gitx.Repository{Root: root}.RunningSession()
	if err != nil || running["stage"] != question.Stage || running["task"] != question.Task {
		return "", err
	}
	return running["feature"], nil
}

// step is a session that the loop can start.
type step struct{ task, stage string }

// steps are the sessions for the next open tasks, at most this many. The first stage of a task can be done already.
func (r rules) steps(tasks int) []step {
	var found []step
	for _, task := range r.tasks {
		if task.Done {
			continue
		}
		if tasks--; tasks < 0 {
			break
		}
		if strings.HasPrefix(task.ID, "FIX-") {
			found = append(found, step{task.ID, workflow.FixExecution})
		} else {
			found = append(found, step{task.ID, workflow.Test}, step{task.ID, workflow.Build})
		}
	}
	return found
}

// routed says if the sessions of a loop get their routes from the rules: if one applies to them, or if the person asked
// for it with the adapter route. It is an error if one of the sessions could not start, so that none does. What else is
// wrong with the arguments or with the project is for the loop to say.
func routed(ctx context.Context, directory, framework string, typed loopArguments) (bool, error) {
	asked := asksForRoute(framework, adapterPath(framework, directory, typed.adapter))
	if typed.named && !asked {
		return false, nil
	}
	root, err := git(directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return asked, nil
	}
	feature, err := inside(root, typed.feature)
	if err != nil || typed.feature == "" {
		return asked, nil
	}
	if err := committedRules(root); err != nil {
		return false, err
	}
	question := RouteQuestion{Feature: feature, Args: typed.forAgent}
	found, err := readRules(root, question)
	if err != nil {
		return false, err
	}
	var sessions [][]Route
	steps := found.steps(typed.tasks)
	for _, one := range steps {
		candidates, err := found.candidates(one.stage, one.task)
		if err != nil {
			return false, err
		}
		asked = asked || len(candidates) > 0
		sessions = append(sessions, candidates)
	}
	if !asked {
		return false, nil
	}
	if sessions, err = found.line.Choose(sessions...); err != nil {
		return false, err
	}
	about := dryRun{framework: framework, directory: directory, root: root, question: question, secrets: redact.New(os.Environ())}
	return true, about.every(ctx, steps, sessions)
}

// every checks the adapters of all sessions, but the same route only once.
func (d dryRun) every(ctx context.Context, steps []step, sessions [][]Route) error {
	checked := map[string]bool{}
	for i, candidates := range sessions {
		var texts []string
		for _, one := range candidates {
			texts = append(texts, RouteText(one))
		}
		route := strings.Join(texts, "; ")
		if checked[route] {
			continue
		}
		checked[route] = true
		d.question.Task, d.question.Stage = steps[i].task, steps[i].stage
		if _, err := d.all(ctx, candidates); err != nil {
			return fmt.Errorf("%s %s: %w", steps[i].task, steps[i].stage, err)
		}
	}
	return nil
}

// routingVariables are those that route.sh needs beside the ones of the loop. It runs in the root of the project, so a path
// that the person gave from this directory has to be complete.
func routingVariables(directory string) ([]string, error) {
	adapter := os.Getenv(agentVariable)
	if !strings.Contains(adapter, "/") || filepath.IsAbs(adapter) {
		return nil, nil
	}
	path, err := filepath.Abs(filepath.Join(directory, adapter))
	return []string{agentVariable + "=" + path}, err
}
