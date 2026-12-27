package route_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
)

// Four open tasks, one that is done, and one with a route of its own.
const someTasks = `# Tasks

- [x] T01 — Done

  Risk: High

- [ ] T02 — Next

  Risk: Medium

- [ ] T03 — With a route

  Risk: Medium
  Route: task-tool, task-model, task-effort; one, -, high

- [ ] T04 — Without a risk

- [ ] FIX-001 — A fix

  Risk: Low
`

// ruled is a route with who chose each part of it, and "-" for what the tool itself decides.
func ruled(candidates []route.Route) string {
	var all []string
	part := func(value, rule string) string {
		if value == "" && rule == "" {
			return "-"
		}
		return value + " (" + rule + ")"
	}
	for _, one := range candidates {
		all = append(all, strings.Join([]string{part(one.Tool, one.Rule), part(one.Model, one.ModelRule),
			part(one.Effort, one.EffortRule)}, ", "))
	}
	return strings.Join(all, "; ")
}

// files reads a RUN.md with these rules, and the settings of a person with this default if it is not empty.
func files(t *testing.T, rules, user string) (route.RunFile, route.UserConfig) {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, runFile), routing+rules)
	t.Setenv("HOME", home)
	if user != "" {
		write(t, filepath.Join(home, ".config/spl/config.toml"), "[route]\ndefault = \""+user+"\"\n")
	}
	run, err := route.ReadRun(root)
	if err != nil {
		t.Fatal(err)
	}
	config, err := route.ReadUser()
	if err != nil {
		t.Fatal(err)
	}
	return run, config
}

func TestResolve(t *testing.T) {
	const (
		risk     = "- Risk Medium: risk-tool, risk-model, risk-effort\n"
		stage    = "- Stage 2-test: stage-tool, stage-model, stage-effort\n- Stage 4-review: stage-tool, -, low\n"
		user     = "user-tool, user-model, user-effort"
		planning = "- Planning: plan-tool, plan-model, plan-effort\n"

		fromRisk  = "risk-tool (risk Medium), risk-model (risk Medium), risk-effort (risk Medium)"
		fromStage = "stage-tool (stage 2-test), stage-model (stage 2-test), stage-effort (stage 2-test)"
		fromUser  = "user-tool (user default), user-model (user default), user-effort (user default)"
		fromPlan  = "plan-tool (planning), plan-model (planning), plan-effort (planning)"
	)
	for name, test := range map[string]struct {
		task, stage string // "2-test" if it is empty
		rules, user string
		tasks       string // someTasks if it is empty
		want        string
	}{
		// The levels, each with all those below it.
		"the task": {task: "T03", rules: risk + stage, user: user,
			want: "task-tool (task T03), task-model (task T03), task-effort (task T03); one (task T03), -, high (task T03)"},
		"the risk":         {task: "T02", rules: stage + risk, user: user, want: fromRisk},
		"the stage":        {task: "T02", rules: stage, user: user, want: fromStage},
		"the user default": {task: "T02", user: user, want: fromUser},
		"nothing":          {task: "T02"},
		// Rules that do not apply.
		"the risk of others":           {task: "FIX-001", stage: "6-fix-execution", rules: risk, user: user, want: fromUser},
		"the route of another task":    {task: "T02", user: user, want: fromUser},
		"another stage":                {task: "T02", stage: "3-build", rules: stage + planning, user: user, want: fromUser},
		"a task without a risk":        {task: "T04", rules: risk + stage, want: fromStage},
		"a rule for a risk without it": {task: "T04", rules: risk},
		// A stage without a task.
		"the highest risk of the open tasks": {
			stage: "4-review", rules: "- Risk High: one, -, -\n- Risk Low: two, -, -\n" + stage + risk, want: fromRisk},
		"no open task": {stage: "4-review", rules: risk + stage, tasks: "- [x] T01 — Done\n\n  Risk: Medium\n",
			want: "stage-tool (stage 4-review), -, low (stage 4-review)"},
		"no task at all":                {stage: "1-plan", rules: risk + planning, tasks: "\n", want: fromPlan},
		"the route of a task, not here": {stage: "4-review", user: user, want: fromUser},
		"stage 0":                       {stage: "0-requirements", rules: planning, want: fromPlan},
		"a risk before planning":        {stage: "1-plan", rules: planning + risk, want: fromRisk},
		"both stages of the conversation": {stage: "1-plan", rules: "- Stage 0-requirements: one, a, b\n- Stage 1-plan: one, a, b\n",
			want: "one (stage 1-plan), a (stage 1-plan), b (stage 1-plan)"},
		"planning and its stages": {stage: "1-plan", want: fromPlan,
			rules: "- Stage 1-plan: plan-tool, plan-model, plan-effort\n" + planning},
		"the discovery": {stage: "project-discovery", rules: risk + stage + planning, user: user, want: fromUser},
		// A "-" goes to the next rule with the same tool.
		"the next rule": {task: "T02", rules: "- Risk Medium: one, -, high\n- Stage 2-test: one, big, low\n",
			want: "one (risk Medium), big (stage 2-test), high (risk Medium)"},
		"the next rule has another tool": {task: "T02", rules: "- Risk Medium: one, -, high\n- Stage 2-test: two, big, low\n",
			want: "one (risk Medium), -, high (risk Medium)"},
		"the one after another tool": {task: "T02", rules: "- Risk Medium: one, -, -\n- Stage 2-test: two, big, low\n",
			user: "one, small, -", want: "one (risk Medium), small (user default), -"},
		"each value from another rule": {task: "T02", rules: "- Risk Medium: one, -, -\n- Stage 2-test: one, -, low\n",
			user: "one, small, high", want: "one (risk Medium), small (user default), low (stage 2-test)"},
		"nobody has it": {task: "T02", rules: "- Risk Medium: one, -, -\n- Stage 2-test: one, -, -\n", user: "one, -, -",
			want: "one (risk Medium), -, -"},
		"from the task down": {task: "T05", tasks: "- [ ] T05 — One\n\n  Route: one, -, -\n", rules: "- Stage 2-test: one, big, -\n",
			user: "one, small, low", want: "one (task T05), big (stage 2-test), low (user default)"},
		"no rule above it counts": {task: "T02", rules: "- Stage 2-test: one, -, -\n- Risk Medium: two, big, high\n",
			want: "two (risk Medium), big (risk Medium), high (risk Medium)"},
		// Fallback candidates.
		"a fallback keeps its place and takes its own values": {
			task: "T02", rules: "- Risk Medium: one, a, b; two, -, -; three, -, x\n- Stage 2-test: two, big, -; one, c, d\n",
			user: "two, small, low",
			want: "one (risk Medium), a (risk Medium), b (risk Medium); two (risk Medium), big (stage 2-test), low (user default); " +
				"three (risk Medium), -, x (risk Medium)"},
		"a fallback of the next rule with the same tool": {task: "T02",
			rules: "- Risk Medium: one, -, -\n- Stage 2-test: two, big, high; one, small, low; one, other, other\n",
			want:  "one (risk Medium), small (stage 2-test), low (stage 2-test)"},
		"never a value of the same rule": {task: "T02", rules: "- Risk Medium: one, -, -; one, big, high\n",
			want: "one (risk Medium), -, -; one (risk Medium), big (risk Medium), high (risk Medium)"},
	} {
		t.Run(name, func(t *testing.T) {
			run, config := files(t, test.rules, test.user)
			if test.stage == "" {
				test.stage = "2-test"
			}
			if test.tasks == "" {
				test.tasks = someTasks
			}
			session := route.Session{Stage: test.stage, Task: test.task, Tasks: artifacts.TasksIn("TASKS.md", test.tasks)}
			before := rules(run.Rules...) + text(config.Default)
			found, err := route.Resolve(session, run, config)
			if err != nil {
				t.Fatal(err)
			}
			same(t, "candidates", ruled(found), test.want)
			same(t, "the rules after it", rules(run.Rules...)+text(config.Default), before)
		})
	}
}

func TestResolveRefuses(t *testing.T) {
	const wrongRisk = "- [x] T01 — One\n\n  Risk: huge\n\n- [ ] T02 — Two\n\n  Risk: high\n"
	for name, test := range map[string]struct{ stage, task, tasks, rules, want string }{
		"an unknown stage": {stage: "2-tests", want: "there is no stage 2-tests: use project-discovery, 0-requirements, 1-plan, "},
		"no stage":         {want: "there is no stage : use "},
		"a stage without its task": {stage: "2-test",
			want: "2-test needs a task, such as T01"},
		"a fix without its task":  {stage: "6-fix-execution", want: "6-fix-execution needs a task, such as FIX-001"},
		"a task for a review":     {stage: "4-review", task: "T02", want: "4-review has no task"},
		"a task for a discovery":  {stage: "project-discovery", task: "T02", want: "project-discovery has no task"},
		"a fix in the tests":      {stage: "2-test", task: "FIX-001", want: "FIX-001 has no 2-test"},
		"a task among the fixes":  {stage: "6-fix-execution", task: "T02", want: "T02 has no 6-fix-execution"},
		"a task that is not here": {stage: "2-test", task: "T09", want: "there is no task T09"},
		"a malformed route": {stage: "2-test", task: "T01", tasks: "- [ ] T01 — One\n\n  Route: one\n",
			want: "TASKS.md:3: Task T01 has a malformed route: "},
		"a wrong risk": {stage: "2-test", task: "T02", tasks: wrongRisk, rules: "- Risk High: one, big, high\n",
			want: "TASKS.md:7: the Risk of T02 is high: use High, Medium or Low"},
		"a wrong risk for a review": {stage: "4-review", tasks: wrongRisk, rules: "- Risk Low: one, big, high\n",
			want: "TASKS.md:7: the Risk of T02 is high: use High, Medium or Low"},
	} {
		t.Run(name, func(t *testing.T) {
			run, config := files(t, test.rules, "")
			if test.tasks == "" {
				test.tasks = someTasks
			}
			found, err := route.Resolve(route.Session{Stage: test.stage, Task: test.task,
				Tasks: artifacts.TasksIn("TASKS.md", test.tasks)}, run, config)
			if err == nil || !strings.HasPrefix(err.Error(), test.want) {
				t.Errorf("found %s and the error %v, want %s", ruled(found), err, test.want)
			}
		})
	}
}

// Without a rule for a risk nobody asks for it, and a task can have any text there.
func TestResolveAsksForARiskOnlyIfARuleDoes(t *testing.T) {
	run, config := files(t, "- Stage 2-test: one, big, high\n", "")
	tasks := artifacts.TasksIn("TASKS.md", "- [ ] T01 — One\n\n  Risk: <High / Medium / Low>\n")
	found, err := route.Resolve(route.Session{Stage: "2-test", Task: "T01", Tasks: tasks}, run, config)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "candidates", ruled(found), "one (stage 2-test), big (stage 2-test), high (stage 2-test)")
}

// The stages that have a task are those whose prompt names one.
func TestTheStagesWithATaskAreThoseOfTheFramework(t *testing.T) {
	for _, stage := range route.Stages {
		prompt, err := os.ReadFile(filepath.Join(framework, "prompts", stage+".md"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = route.Resolve(route.Session{Stage: stage}, route.RunFile{}, route.UserConfig{})
		if needs := strings.Contains(string(prompt), "[TASK_ID]"); needs != (err != nil) {
			t.Errorf("%s: the prompt needs a task: %v, and the error is %v", stage, needs, err)
		}
	}
}

func failsWith(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("the error %v, want %s", err, want)
	}
}

func TestChoose(t *testing.T) {
	routed := func(tool, model, effort string) []route.Route {
		one := route.Route{Tool: tool, Model: model, Effort: effort, Rule: "risk High"}
		if model != "" {
			one.ModelRule = "stage 2-test"
		}
		if effort != "" {
			one.EffortRule = "user default"
		}
		return []route.Route{one, {Tool: "other", Rule: "risk High"}}
	}
	const other = "; other (risk High), -, -"
	for name, test := range map[string]struct {
		line     route.CommandLine
		sessions [][]route.Route
		want     string // a line for each session
		problem  string
	}{
		"nothing": {sessions: [][]route.Route{nil}, want: "claude (default), -, -"},
		"the variable": {line: route.CommandLine{Variable: "one"}, sessions: [][]route.Route{nil},
			want: "one ($PRODUCTION_LINE_AGENT), -, -"},
		"a route before the variable": {line: route.CommandLine{Variable: "one"},
			sessions: [][]route.Route{routed("two", "big", "high"), nil},
			want:     "two (risk High), big (stage 2-test), high (user default)" + other + "\none ($PRODUCTION_LINE_AGENT), -, -"},
		"--agent before everything": {line: route.CommandLine{Agent: "./tools/one.sh", Variable: "three", Args: []string{"--model", "x"}},
			sessions: [][]route.Route{routed("claude", "big", "high"), nil, routed("two", "", "")},
			want:     "./tools/one.sh (--agent), -, -\n./tools/one.sh (--agent), -, -\n./tools/one.sh (--agent), -, -"},
		"arguments without a route": {line: route.CommandLine{Args: []string{"--model", "x"}}, sessions: [][]route.Route{nil, nil},
			want: "claude (default), -, -\nclaude (default), -, -"},
		"arguments for one tool": {line: route.CommandLine{Args: []string{"--verbose"}},
			sessions: [][]route.Route{routed("claude", "big", "high"), nil, routed("claude", "", "")},
			want: "claude (risk High), big (stage 2-test), high (user default)" + other + "\nclaude (default), -, -\n" +
				"claude (risk High), -, -" + other},
		"arguments for two tools": {line: route.CommandLine{Args: []string{"--verbose"}},
			sessions: [][]route.Route{routed("claude", "", ""), routed("codex", "", "")},
			problem:  "the arguments after -- are for one tool, and the routes need claude and codex"},
		"arguments for a route and the variable": {line: route.CommandLine{Variable: "codex", Args: []string{"--verbose"}},
			sessions: [][]route.Route{routed("claude", "", ""), nil},
			problem:  "the arguments after -- are for one tool, and the routes need claude and codex"},
		"two tools without arguments": {sessions: [][]route.Route{routed("one", "", ""), routed("two", "", "")},
			want: "one (risk High), -, -" + other + "\ntwo (risk High), -, -" + other},
		"the model twice": {line: route.CommandLine{Args: []string{"--model", "x"}}, sessions: [][]route.Route{routed("claude", "big", "")},
			problem: "the arguments after -- set the model of claude, and so does stage 2-test"},
		"the effort twice": {line: route.CommandLine{Args: []string{"-c", "model_reasoning_effort=low"}},
			sessions: [][]route.Route{nil, routed("codex", "", "high")}, problem: "the arguments after -- are for one tool"},
		"the effort of the second session twice": {line: route.CommandLine{Args: []string{"-c", "model_reasoning_effort=low"}},
			sessions: [][]route.Route{routed("codex", "big", ""), routed("codex", "", "high")},
			problem:  "the arguments after -- set the effort of codex, and so does user default"},
		"the model beside an effort": {line: route.CommandLine{Args: []string{"--model=x"}},
			sessions: [][]route.Route{routed("claude", "", "high")}, want: "claude (risk High), -, high (user default)" + other},
	} {
		t.Run(name, func(t *testing.T) {
			found, err := test.line.Choose(test.sessions...)
			if test.problem != "" {
				failsWith(t, err, test.problem)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, one := range found {
				lines = append(lines, ruled(one))
			}
			same(t, "sessions", strings.Join(lines, "\n"), test.want)
		})
	}
}
