package app

import (
	"bytes"
	"cmp"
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
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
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
	if preview.Command, err = about.all(ctx, preview.Candidates); err != nil {
		return nil, err
	}
	preview.Candidates[0] = withArguments(preview.Candidates[0], args)
	return preview, nil
}

// withArguments is a route with the model and the effort that the arguments after -- set. Only a person sees that one:
// the arguments themselves go to the adapter.
func withArguments(one Route, args []string) Route {
	model, effort := agents.Settings(agents.Tool(one.Tool), args)
	const rule = "the arguments after --"
	if model != nil {
		one.Model, one.ModelRule = *model, rule
	}
	if effort != nil {
		one.Effort, one.EffortRule = *effort, rule
	}
	return one
}

// resolve has the candidates for a session, and the warnings about the files that they come from.
func resolve(root string, question RouteQuestion) (*RoutePreview, error) {
	rules, err := readRules(root, question)
	if err != nil {
		return nil, err
	}
	candidates, err := rules.candidates(question.Stage, question.Task)
	if err != nil {
		return nil, err
	}
	chosen, err := rules.line.Choose(candidates)
	if err != nil {
		return nil, err
	}
	return &RoutePreview{Candidates: chosen[0], Warnings: rules.warnings}, nil
}

// rules are all that the route of a session of a feature comes from.
type rules struct {
	run      route.RunFile
	user     route.UserConfig
	tasks    []artifacts.Task
	line     route.CommandLine
	warnings []string // about the files
}

// readRules reads the rules. With --agent none counts, so the settings of the person and the risk of a task can have
// mistakes then. A mistake in RUN.md stops the loop also then.
func readRules(root string, question RouteQuestion) (found rules, err error) {
	if found.run, err = route.ReadRun(root); err != nil {
		return found, err
	}
	if question.Agent != "" {
		found.run = route.RunFile{}
	} else if found.user, found.warnings, err = readSettings(root); err != nil {
		return found, err
	}
	found.line = route.CommandLine{Agent: question.Agent, Variable: os.Getenv(agentVariable), Args: question.Args}
	found.tasks, err = tasksFor(root, question)
	return found, err
}

// candidates are the ones that the rules have for a session. There is none if no rule applies.
func (r rules) candidates(stage, task string) ([]Route, error) {
	return route.Resolve(route.Session{Stage: stage, Task: task, Tasks: r.tasks}, r.run, r.user)
}

// readSettings has the settings of the person, and the warnings about them and about RUN.md.
func readSettings(root string) (user route.UserConfig, warnings []string, err error) {
	if user, err = route.ReadUser(); err != nil {
		return user, nil, err
	}
	for _, warning := range user.Warnings {
		warnings = append(warnings, route.Problems{warning}.Error())
	}
	err = committedRules(root)
	if errors.Is(err, errNotCommitted) || errors.Is(err, errLinked) {
		warnings, err = append(warnings, err.Error()), nil
	}
	return user, warnings, err
}

var (
	errNotCommitted = errors.New(route.File + " is not as in the last commit. Commit it before you start a session")
	errLinked       = errors.New(route.File + " is behind a link or in a submodule. It has to be a regular file of this repository")
)

// committedRules is an error if the RUN.md is not the one of the last commit: a regular file at that path, with the same
// content. Git status would not say it, for example for a file behind a link or with a mark in the index.
func committedRules(root string) error {
	committed, inHead, err := gitx.Repository{Root: root}.File("HEAD", route.File)
	if err != nil {
		return err
	}
	path := filepath.Join(root, route.File)
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !inHead:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return errNotCommitted
	case err != nil:
		return err
	case !info.Mode().IsRegular() || isElsewhere(filepath.Dir(path)):
		return errLinked
	case !inHead:
		return errNotCommitted
	}
	text, err := os.ReadFile(path)
	if err != nil || string(text) == committed {
		return err
	}
	// Git can write a file in another way than it has it, for example with other line ends.
	found, err := git(root, "hash-object", "--path="+route.File, "--", route.File)
	if err != nil {
		return err
	}
	if want, err := git(root, "rev-parse", "HEAD:"+route.File); err != nil || found != want {
		return cmp.Or(err, errNotCommitted)
	}
	return nil
}

// isElsewhere says if what a directory of the project has is not in its commits: it is a link or another repository.
func isElsewhere(directory string) bool {
	info, err := os.Lstat(directory)
	_, other := os.Lstat(filepath.Join(directory, ".git"))
	return err != nil || !info.IsDir() || other == nil
}

// featureOf is the directory of the feature from the root, which the question or the branch names. Only
// project-discovery has none.
func featureOf(root string, question RouteQuestion) (string, error) {
	feature := question.Feature
	if question.Stage == route.Discovery {
		if feature != "" {
			return "", fmt.Errorf("%s is about the whole project, and not about %s", question.Stage, feature)
		}
		return "", nil
	}
	if feature == "" {
		found, err := project.Find(root)
		if err != nil {
			return "", err
		}
		branch, err := branchOf(root)
		if err != nil {
			return "", err
		}
		var features []string
		if feature, features, err = choose(root, found, branch); err != nil {
			return "", err
		}
		if feature == "" && len(features) == 0 {
			return "", errors.New("there is no feature yet")
		}
		if feature == "" {
			return "", fmt.Errorf("the branch names no feature. Add its directory: %s", strings.Join(features, ", "))
		}
	}
	return inside(root, feature)
}

// tasksFor has the tasks of the feature. Before there is a PROJECT.md there is none.
func tasksFor(root string, question RouteQuestion) ([]artifacts.Task, error) {
	if question.Stage == route.Discovery {
		return nil, nil
	}
	feature, err := featureOf(root, question)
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

// allowedCommands is what allowed_commands in scripts/loop/prompt.sh gives a session. The stages outside the loop also
// check their own artifacts. Only project-discovery can do without the commands of the project, because it writes the
// PROJECT.md, and then only those count that a person approved.
func allowedCommands(framework, root, stage string) (string, error) {
	var commands []string
	found, err := project.Find(root)
	if err == nil {
		commands, err = found.List("Allowed commands")
	}
	if err != nil && stage != route.Discovery {
		return "", err
	}
	if _, approved, _ := about(found); stage == route.Discovery && !approved {
		commands = nil
	}
	scripts := []string{"check.sh", "test-report.sh"}
	if !slices.Contains([]string{workflow.Test, workflow.Build, workflow.FixExecution}, stage) {
		scripts = append([]string{"artifacts.sh"}, scripts...)
	}
	for _, script := range scripts {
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
	secrets                    *redact.Secrets
	commands                   string // that the session may run. all sets it
	conversation               bool   // it is one turn, and goes on with this one if that is not empty
	resume                     string
}

// all checks the adapter of each candidate, and has the command of the first one.
func (d dryRun) all(ctx context.Context, candidates []Route) (first string, err error) {
	if d.commands, err = allowedCommands(d.framework, d.root, d.question.Stage); err != nil {
		return "", err
	}
	for i, candidate := range candidates {
		if i > 0 {
			d.question.Args = nil // they are for the tool that runs
		}
		command, err := d.of(ctx, candidate)
		if err != nil {
			return "", err
		}
		if i == 0 {
			first = command
		}
	}
	return first, nil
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
		if d.conversation {
			return "", fmt.Errorf("the adapter %s has no conversations, because it does not have the line %q", one.Tool, contract)
		}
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
	if d.conversation {
		cmd.Env = append(cmd.Env, "PL_INTERACTIVE=turn", "PL_RESUME="+d.resume)
	}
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
	path, err := filepath.Abs(adapterPath(d.framework, d.directory, one.Tool))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if asksForRoute(d.framework, path) {
		return "", fmt.Errorf("the tool %s (%s) would start itself: it is the adapter that asks for the route",
			one.Tool, one.Rule)
	}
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
