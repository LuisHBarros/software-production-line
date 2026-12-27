package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
)

// Route is a tool with its model and effort, and the rules that chose them. See route.Route.
type Route = route.Route

// RouteQuestion is a session that has not started, and what a person says for it on the command line.
type RouteQuestion struct {
	Stage   string
	Task    string   // empty if the stage has none
	Feature string   // its directory, or empty if the branch says which one
	Agent   string   // after --agent, or empty
	Args    []string // after --
}

// RoutePreview is how a session would start.
type RoutePreview struct {
	Session    string   // the stage, and its task if it has one
	Candidates []Route  // the first one runs, and the others are the fallbacks in their order
	Command    string   // what the adapter of the first one would run, and empty if it cannot say it
	Warnings   []string // about the files with the rules
}

// PreviewRoute says how a session of the project that has this directory would start, and starts nothing. It is an
// error if an adapter is not there or does not support what its route asks for, also the one of a fallback. Neither the
// preview nor the error has a secret, whatever the person typed.
func PreviewRoute(ctx context.Context, directory string, question RouteQuestion) (*RoutePreview, error) {
	secrets := redact.New(os.Environ())
	preview, err := previewRoute(ctx, directory, question, secrets)
	if err != nil {
		return nil, errors.New(secrets.Text(err.Error()))
	}
	preview.Session = secrets.Text(strings.TrimSpace(question.Stage + " " + question.Task))
	for i := range preview.Candidates {
		one := &preview.Candidates[i]
		one.Tool, one.Model, one.Effort = secrets.Text(one.Tool), secrets.Text(one.Model), secrets.Text(one.Effort)
	}
	return preview, nil
}

func previewRoute(ctx context.Context, directory string, question RouteQuestion, secrets *redact.Secrets) (*RoutePreview, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	framework, err := FrameworkDir()
	if err != nil {
		return nil, err
	}
	// Hidden before the adapter quotes them, because a secret can have characters that look different then.
	args := secrets.Args(question.Args)
	question.Args = args
	preview, err := resolve(root, question)
	if err != nil {
		return nil, err
	}
	about := dryRun{framework: framework, directory: directory, root: root, question: question, secrets: secrets}
	if about.commands, err = allowedCommands(framework, root, question.Stage); err != nil {
		return nil, err
	}
	for i, candidate := range preview.Candidates {
		if i > 0 {
			about.question.Args = nil // they are for the tool that runs
		}
		command, err := about.of(ctx, candidate)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			preview.Command = command
		}
	}
	first := &preview.Candidates[0]
	model, effort := agents.Settings(agents.Tool(first.Tool), args)
	const rule = "the arguments after --"
	if model != nil {
		first.Model, first.ModelRule = *model, rule
	}
	if effort != nil {
		first.Effort, first.EffortRule = *effort, rule
	}
	return preview, nil
}

// resolve has the candidates for a session, and the warnings about the files that they come from. With --agent no rule
// counts, so the settings of the person and the risk of a task can have mistakes then. A mistake in RUN.md stops the
// loop also then.
func resolve(root string, question RouteQuestion) (*RoutePreview, error) {
	run, err := route.ReadRun(root)
	if err != nil {
		return nil, err
	}
	preview := &RoutePreview{}
	var user route.UserConfig
	if question.Agent != "" {
		run = route.RunFile{}
	} else if user, preview.Warnings, err = readSettings(root); err != nil {
		return nil, err
	}
	tasks, err := tasksFor(root, question)
	if err != nil {
		return nil, err
	}
	candidates, err := route.Resolve(route.Session{Stage: question.Stage, Task: question.Task, Tasks: tasks}, run, user)
	if err != nil {
		return nil, err
	}
	line := route.CommandLine{Agent: question.Agent, Variable: os.Getenv("PRODUCTION_LINE_AGENT"), Args: question.Args}
	chosen, err := line.Choose(candidates)
	if err != nil {
		return nil, err
	}
	preview.Candidates = chosen[0]
	return preview, nil
}

// readSettings has the settings of the person, and the warnings about them and about RUN.md.
func readSettings(root string) (user route.UserConfig, warnings []string, err error) {
	if user, err = route.ReadUser(); err != nil {
		return user, nil, err
	}
	for _, warning := range user.Warnings {
		warnings = append(warnings, route.Problems{warning}.Error())
	}
	// Without the first option Git locks the index, and a commit of a session that runs would fail.
	changed, err := git(root, "--no-optional-locks", "status", "--porcelain", "--ignored", "--untracked-files=all", "--", route.File)
	if changed != "" {
		warnings = append(warnings, route.File+" is not as in the last commit. Commit it before you start a session")
	}
	return user, warnings, err
}

// tasksFor has the tasks of the feature. Before there is a PROJECT.md there is none.
func tasksFor(root string, question RouteQuestion) ([]artifacts.Task, error) {
	if question.Stage == route.Discovery {
		return nil, nil
	}
	feature := question.Feature
	if feature == "" {
		found, err := project.Find(root)
		if err != nil {
			return nil, err
		}
		branch, err := branchOf(root)
		if err != nil {
			return nil, err
		}
		var features []string
		if feature, features, err = choose(root, found, branch); err != nil {
			return nil, err
		}
		if feature == "" && len(features) == 0 {
			return nil, errors.New("there is no feature yet")
		}
		if feature == "" {
			return nil, fmt.Errorf("the branch names no feature. Add its directory: %s", strings.Join(features, ", "))
		}
	}
	feature, err := inside(root, feature)
	if err != nil {
		return nil, err
	}
	file := feature + "/TASKS.md"
	text, err := os.ReadFile(filepath.Join(root, file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return artifacts.TasksIn(file, string(text)), err
}

// allowedCommands is what allowed_commands in scripts/loop/prompt.sh gives a session. Only project-discovery can do
// without the ones of the project, because it writes the PROJECT.md.
func allowedCommands(framework, root, stage string) (string, error) {
	var commands []string
	found, err := project.Find(root)
	if err == nil {
		commands, err = found.List("Allowed commands")
	}
	if err != nil && stage != route.Discovery {
		return "", err
	}
	for _, script := range []string{"check.sh", "test-report.sh"} {
		commands = append(commands, filepath.Join(framework, "scripts", script))
	}
	return strings.Join(commands, "\n"), nil
}

// contract is the line of an adapter that knows PL_DRY_RUN.
const contract = "# production-line-adapter: 2"

// unsupported is the exit code of an adapter for an option that its tool does not take.
const unsupported = 64

// dryRun asks adapters what they would run for a session.
type dryRun struct {
	framework, directory, root string
	question                   RouteQuestion
	commands                   string // that the session may run
	secrets                    *redact.Secrets
}

// of is the command for a route. It is empty for an adapter without the contract, which could start the agent.
func (d dryRun) of(ctx context.Context, one Route) (string, error) {
	adapter, err := d.adapter(one)
	if err != nil {
		return "", err
	}
	text, err := os.ReadFile(adapter)
	if err != nil {
		return "", err
	}
	if !slices.Contains(strings.Split(string(text), "\n"), contract) {
		if one.Model != "" || one.Effort != "" {
			return "", fmt.Errorf("the adapter %s takes no model or effort, because it does not have the line %q. The route is %s",
				one.Tool, contract, RouteText(one))
		}
		return "", nil
	}
	cmd := exec.CommandContext(ctx, adapter, d.question.Args...)
	cmd.Dir = d.root
	// Whatever else is in the environment for an adapter is about another session.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "PL_") })
	cmd.Env = append(cmd.Env, "PL_DRY_RUN=1", "PL_MODEL="+one.Model, "PL_EFFORT="+one.Effort,
		"PL_TASK="+d.question.Task, "PL_STAGE="+d.question.Stage, "PL_ALLOWED_COMMANDS="+d.commands)
	var out, problems bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problems
	err = cmd.Run()
	said := strings.TrimSpace(d.secrets.Text(problems.String()))
	command := strings.TrimSpace(d.secrets.Text(out.String()))
	switch {
	case cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == unsupported:
		return "", fmt.Errorf("the adapter %s does not support %s. The route is %s", one.Tool,
			strings.TrimPrefix(said, "unsupported: "), RouteText(one))
	case err != nil:
		return "", fmt.Errorf("the dry run of the adapter %s failed (%w): %s", one.Tool, err, said)
	case command == "":
		return "", fmt.Errorf("the dry run of the adapter %s printed no command", one.Tool)
	}
	return command, nil
}

// adapter is the path of the adapter of a route, as ralph.sh finds it.
func (d dryRun) adapter(one Route) (string, error) {
	path := one.Tool
	switch {
	case !strings.Contains(path, "/"):
		path = filepath.Join(d.framework, "adapters", path+".sh")
	case !filepath.IsAbs(path):
		path = filepath.Join(d.directory, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if path == filepath.Join(d.framework, "adapters", "route.sh") {
		return "", fmt.Errorf("the tool %s (%s) would start itself: it is the adapter that asks for the route",
			one.Tool, one.Rule)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("there is no adapter %s: %s is not a file that can run. The route is %s", one.Tool, path, RouteText(one))
	}
	return path, nil
}

// RouteText has a route in one line, with the rule of each part.
func RouteText(one Route) string {
	return strings.Join([]string{RoutePart(one.Tool, one.Rule), RoutePart(one.Model, one.ModelRule),
		RoutePart(one.Effort, one.EffortRule)}, ", ")
}

// RoutePart is a part of a route with the rule that chose it.
func RoutePart(value, rule string) string {
	if value == "" {
		return "the tool decides"
	}
	return value + " (" + rule + ")"
}
