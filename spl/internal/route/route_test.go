package route_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// framework is the root of this repository.
const framework = "../../.."

const (
	runFile = ".production-line/RUN.md"
	feature = ".production-line/features/tips"
	routing = "# Run\n\n## Routing\n\n" // the first rule is on line 5

	form     = `write "<tool>, <model>, <effort>", with ";" before each fallback candidate and "-" for what another rule decides`
	notARule = `not a rule: write "- <rule>: <tool>, <model>, <effort>", or put it in a comment`
	kinds    = ": use Planning, Risk <risk> or Stage <stage>"
	oneRule  = "They share a conversation: write only the rule Planning"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checked is what scripts/artifacts.sh says about the feature of the project.
func checked(t *testing.T, root string) string {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(framework, "scripts", "artifacts.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script, feature)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if (err != nil) != (len(out) > 0) {
		t.Fatalf("artifacts.sh: %v, and it prints %q", err, out)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// text has the candidates as a file has them.
func text(candidates []route.Route) string {
	var all []string
	for _, one := range candidates {
		words := []string{one.Tool, one.Model, one.Effort}
		for i := range words {
			if words[i] == "" {
				words[i] = "-"
			}
		}
		all = append(all, strings.Join(words, ", "))
	}
	return strings.Join(all, "; ")
}

func rules(all ...route.Rule) string {
	var lines []string
	for _, rule := range all {
		lines = append(lines, fmt.Sprintf("%s:%d: %s: %s", rule.File, rule.Line, rule.Name, text(rule.Candidates)))
	}
	return strings.Join(lines, "\n")
}

// in puts the name of the file before each line that a case wants.
func in(file string, lines ...string) string {
	var all []string
	for _, line := range lines {
		if line != "" {
			all = append(all, file+":"+line)
		}
	}
	return strings.Join(all, "\n")
}

func same(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", what, got, want)
	}
}

func TestReadRunHasTheRules(t *testing.T) {
	root := testrepo.New(t, "go")
	for name, test := range map[string]struct {
		text string
		want []string
	}{
		"every kind of rule": {
			routing + "- Planning: one, big, high\n- Risk High: one, big, high\n- Risk Medium: two, -, medium\n" +
				"- Risk Low: two, small, -\n- Stage 2-test: two, -, -\n- Stage 9-apply-learnings: one, big, low\n",
			[]string{"5: Planning: one, big, high", "6: Risk High: one, big, high", "7: Risk Medium: two, -, medium",
				"8: Risk Low: two, small, -", "9: Stage 2-test: two, -, -", "10: Stage 9-apply-learnings: one, big, low"},
		},
		"fallback candidates in their order": {
			routing + "- Risk High: one, big, high; two, -, high;three,x,y\n",
			[]string{"5: Risk High: one, big, high; two, -, high; three, x, y"},
		},
		"names with other signs": {
			routing + "- Planning: my_tool-2.0, vendor/big-5.1:free[1m], x-high\n- Stage 3-build: one, eu.a@2027+b, high\n",
			[]string{"5: Planning: my_tool-2.0, vendor/big-5.1:free[1m], x-high", "6: Stage 3-build: one, eu.a@2027+b, high"},
		},
		"backticks and spaces": {
			routing + "-  Risk   High :\t`one` ,  `big`,high  \n",
			[]string{"5: Risk High: one, big, high"},
		},
		"Windows line ends": {
			strings.ReplaceAll(routing+"- Risk High: one, big, high\n- Risk Low: one, -, -\n", "\n", "\r\n"),
			[]string{"5: Risk High: one, big, high", "6: Risk Low: one, -, -"},
		},
		"no line end at the end": {routing + "- Risk High: one, big, high", []string{"5: Risk High: one, big, high"}},
		"comments": {
			routing + "<!-- - Risk High: one, big, high -->\n<!--\n- Risk High: broken\n## Other\n-->\n" +
				"- Risk High: two, big, high <!-- because\n of this --> <!-- and that -->\n",
			[]string{"10: Risk High: two, big, high"},
		},
		"other sections": {
			"# Run\n\nSome text.\n\n- Note: this is one\n\n## Routing\n\n- Risk High: one, big, high\n\n" +
				"## Resources\n\n- postgres: 1\nText\n\n## Routing\n\n- Risk Low: one, big, low\n",
			[]string{"9: Risk High: one, big, high", "18: Risk Low: one, big, low"},
		},
		"stages 0 and 1 with the same route": {
			routing + "- Stage 1-plan: one,big,high;two,-,-\n- Stage 0-requirements: one, big, high; two, -, -\n",
			[]string{"5: Stage 1-plan: one, big, high; two, -, -", "6: Stage 0-requirements: one, big, high; two, -, -"},
		},
		"stages 0 and 1 like Planning": {
			routing + "- Stage 0-requirements: one, big, high\n- Planning: one, big, high\n",
			[]string{"5: Stage 0-requirements: one, big, high", "6: Planning: one, big, high"},
		},
		"nothing": {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			write(t, filepath.Join(root, runFile), test.text)
			run, err := route.ReadRun(root)
			if err != nil {
				t.Fatal(err)
			}
			same(t, "rules", rules(run.Rules...), in(runFile, test.want...))
			same(t, "artifacts.sh", checked(t, root), "")
		})
	}
}

// Everybody who starts a tool asks if there is a model, and a "-" is none.
func TestADashIsNoValue(t *testing.T) {
	root := testrepo.New(t, "go")
	write(t, filepath.Join(root, runFile), routing+"- Risk High: one, -, -; two, big, -\n")
	run, err := route.ReadRun(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []route.Route{{Tool: "one"}, {Tool: "two", Model: "big"}}
	if !slices.Equal(run.Rules[0].Candidates, want) {
		t.Errorf("the candidates %+v, want %+v", run.Rules[0].Candidates, want)
	}
}

func TestReadRunWithoutTheFile(t *testing.T) {
	run, err := route.ReadRun(t.TempDir())
	if err != nil || len(run.Rules) > 0 {
		t.Errorf("found %v and %v, want no rule and no error", run, err)
	}
}

func TestReadRunFailsIfItCannotRead(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, runFile, "a file in a directory with its name"), "")
	_, err := route.ReadRun(root)
	if err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("the error %v", err)
	}
}

// The messages are those of scripts/artifacts.sh, so nobody gets two answers about a file.
func TestReadRunHasTheProblemsOfTheScript(t *testing.T) {
	root := testrepo.New(t, "go")
	stages := "0-requirements, 1-plan, 2-test, 3-build, 4-review, 5-fix-planning, 6-fix-execution, 7-verification, " +
		"8-learn, 9-apply-learnings"
	cases := map[string]struct {
		text string
		want []string
	}{
		"an unknown stage": {
			routing + "- Stage 4-reviews: one, big, high\n- Stage 4: one, big, high\n",
			[]string{"5: unknown stage 4-reviews: use " + stages, "6: unknown stage 4: use " + stages},
		},
		"an unknown risk": {
			routing + "- Risk Critical: one, big, high\n- Risk high: one, big, high\n- Risk High Low: one, big, high\n",
			[]string{"5: unknown risk Critical: use High, Medium or Low", "6: unknown risk high: use High, Medium or Low",
				"7: unknown risk High Low: use High, Medium or Low"},
		},
		"an unknown rule": {
			routing + "- Default: one, big, high\n- planning: one, big, high\n- Stage: one, big, high\n- Planning x: one, big, high\n",
			[]string{"5: unknown rule Default" + kinds, "6: unknown rule planning" + kinds, "7: unknown rule Stage" + kinds,
				"8: unknown rule Planning x" + kinds},
		},
		"a rule twice": {
			routing + "- Risk High: one, big, high\n- Risk Low: one, big, low\n- Risk  High: one, big, high\n- Risk High: broken\n",
			[]string{"7: Risk High is already on line 5", "8: Risk High is already on line 5"},
		},
		"a line that is no rule": {
			routing + "* Risk High: one, big, high\n  - Risk High: one, big, high\n- Risk High one, big, high\n" +
				"- Risk Low: one, big, low\n  ; two, big, low\nText\n### More\n",
			[]string{"5: " + notARule, "6: " + notARule, "7: " + notARule, "9: " + notARule, "10: " + notARule, "11: " + notARule},
		},
		"a rule in another section": {
			"# Run\n\n- Planning: one, big, high\n\n## routing\n\n- Risk High: broken\n- Stage 4-review: one, big, high\n- Stage x: 1\n",
			[]string{"3: Planning is not under ## Routing", "7: Risk High is not under ## Routing",
				"8: Stage 4-review is not under ## Routing"},
		},
		"a comment without an end": {
			routing + "- Risk High: one, big, high\n<!-- - Risk Low: one, big, low\n- Risk Medium: one, big, high\n",
			[]string{"6: a comment that does not end"},
		},
		"two routes for stages 0 and 1": {
			routing + "- Stage 1-plan: one, big, high\n- Stage 0-requirements: one, big, high; two, -, -\n",
			[]string{"5: Stage 1-plan has another route than Stage 0-requirements on line 6. " + oneRule},
		},
		"other routes than Planning": {
			routing + "- Stage 0-requirements: one, big, low\n- Planning: one, big, high\n- Stage 1-plan: two, big, high\n",
			[]string{"5: Stage 0-requirements has another route than Planning on line 6. " + oneRule,
				"7: Stage 1-plan has another route than Planning on line 6. " + oneRule},
		},
		"a rule for only one of stages 0 and 1": {
			routing + "- Risk High: one, big, high\n- Stage 1-plan: one, big, high\n",
			[]string{"6: Stage 1-plan has no Stage 0-requirements beside it. " + oneRule},
		},
		"the other one of stages 0 and 1": {
			routing + "- Stage 0-requirements: one, big, high\n",
			[]string{"5: Stage 0-requirements has no Stage 1-plan beside it. " + oneRule},
		},
		// Only the first mistake of a line, and nothing that follows from it.
		"a malformed route of stage 0": {
			routing + "- Stage 0-requirements: one\n- Stage 1-plan: one, big, high\n",
			[]string{"5: Stage 0-requirements has a malformed route: " + form},
		},
		"several mistakes": {
			"- Risk Low: one, big, low\n## Routing\n- Stage 4: one, big, high\n- Risk High: one\n",
			[]string{"1: Risk Low is not under ## Routing", "3: unknown stage 4: use " + stages,
				"4: Risk High has a malformed route: " + form},
		},
	}
	for name, value := range malformed {
		cases["malformed, "+name] = struct {
			text string
			want []string
		}{routing + "- Risk High: " + value + "\n", []string{"5: Risk High has a malformed route: " + form}}
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			write(t, filepath.Join(root, runFile), test.text)
			_, err := route.ReadRun(root)
			var problems route.Problems
			if !errors.As(err, &problems) {
				t.Fatalf("the error %v has no problems", err)
			}
			want := in(runFile, test.want...)
			same(t, "problems", problems.Error(), want)
			same(t, "artifacts.sh", checked(t, root), want)
		})
	}
}

// malformed are routes that no file may have.
var malformed = map[string]string{
	"nothing":                    "",
	"a placeholder":              "<tool>, <model>, <effort>",
	"only a tool":                "one",
	"no effort":                  "one, big",
	"too much":                   "one, big, high, fast",
	"no tool":                    "-, big, high",
	"an empty tool":              ", big, high",
	"an empty model":             "one, , high",
	"an empty effort":            "one, big,",
	"an empty candidate":         "one, big, high;",
	"a malformed candidate":      "one, big, high; two",
	"a comma between candidates": "one, big, high, two, big, high",
	"two words":                  "one, very big, high",
	"the path of a tool":         "../tools/one.sh, big, high",
	"a tool in a directory":      "tools/one, big, high",
	"a tool that is an option":   "--one, big, high",
	"a model that is an option":  "one, --big, high",
	"an effort that is one":      "one, big, --high",
	"a sign of the shell":        "one, $(big), high",
	"quotes":                     `one, "big", high`,
	"another alphabet":           "one, bíg, high",
}

func TestForTask(t *testing.T) {
	root := testrepo.New(t, "go")
	const file = feature + "/TASKS.md"
	task := func(fields string) string { return "# Tasks\n\n- [ ] T01 — Print a tip\n\n" + fields + "\n" }
	type test struct{ fields, want, problem string }
	tests := map[string]test{
		"a route":             {"  Risk: High\n  Route: one, big, high", "6: Task T01: one, big, high", ""},
		"candidates":          {"  Route: `one`, -, high; two, big, -", "5: Task T01: one, -, high; two, big, -", ""},
		"on the next line":    {"  Route:\n\n  one, big, high", "5: Task T01: one, big, high", ""},
		"on several lines":    {"  Route: one, big, high;\n    two, -, high\n\n  Text", "5: Task T01: one, big, high; two, -, high", ""},
		"no route":            {"  Risk: High", "", ""},
		"text below it":       {"  Route: one, big, high\n  because", "", "5: Task T01 has a malformed route: " + form},
		"two lines without ;": {"  Route: one, big, high\n  two, big, high", "", "5: Task T01 has a malformed route: " + form},
		"twice": {"  Route: one, big, high\n  Risk: Low\n  Route: one, big, high", "",
			"7: the Route of T01 is already on line 5"},
		"twice, the first one malformed": {"  Route: one\n  Route: one", "",
			"5: Task T01 has a malformed route: " + form + "\n6: the Route of T01 is already on line 5"},
	}
	for name, value := range malformed {
		tests["malformed, "+name] = test{"  Route: " + value, "", "5: Task T01 has a malformed route: " + form}
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			write(t, filepath.Join(root, file), task(test.fields))
			rule, err := route.ForTask(artifacts.TasksIn(file, task(test.fields))[0])
			var problems route.Problems
			if err != nil && !errors.As(err, &problems) {
				t.Fatal(err)
			}
			var found string
			if rule != nil {
				found = rules(*rule)
			}
			problem := in(file, strings.Split(test.problem, "\n")...)
			same(t, "rule", found, in(file, test.want))
			same(t, "problems", problems.Error(), problem)
			// Its other messages are about fields that these tasks do not have.
			same(t, "artifacts.sh", checked(t, root), problem)
		})
	}
}

// fails expects problems, and the start of the first one.
func fails(t *testing.T, err error, want string) {
	t.Helper()
	var problems route.Problems
	if !errors.As(err, &problems) || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("the error %v, want %s", err, want)
	}
}

func TestReadUser(t *testing.T) {
	const config = ".config/spl/config.toml"
	for name, test := range map[string]struct{ text, want, warnings, problem string }{
		"a default":         {text: "# mine\n[route]\ndefault = \"one, big, high\"\n", want: "one, big, high"},
		"candidates":        {text: "route.default = 'one, -, high; two, big, -'\n", want: "one, -, high; two, big, -"},
		"no default":        {text: "[route]\n"},
		"nothing":           {},
		"Windows line ends": {text: "[route]\r\ndefault = \"one, big, high\"\r\n", want: "one, big, high"},
		"unknown keys": {
			text:     "theme = \"dark\"\n[route]\ndefault = \"one, big, high\"\ndefualt = \"two, big, high\"\n[screen]\nmouse = false\n",
			want:     "one, big, high",
			warnings: "1: unknown key theme\n4: unknown key route.defualt\n5: unknown key screen",
		},
		"a malformed file":         {text: "[route]\ndefault = \"one, big, high\"\nx = \n", problem: "3: "},
		"text that is no TOML":     {text: "default: one, big, high\n", problem: "1: "},
		"a key twice":              {text: "[route]\ndefault = \"one, big, high\"\ndefault = \"one, big, high\"\n", problem: "3: "},
		"a number":                 {text: "[route]\ndefault = 3\n", problem: " route.default has a malformed route: " + form},
		"a list":                   {text: "[route]\ndefault = [\"one, big, high\"]\n", problem: "2: "},
		"a table":                  {text: "[route]\ndefault = {}\n", problem: " route.default has a malformed route: " + form},
		"a route that is no table": {text: "route = \"one, big, high\"\n", problem: "1: "},
		"a malformed route and an unknown key": {
			text: "x = 1\n[route]\ndefault = \"one, big\"\n", problem: "3: route.default has a malformed route: " + form},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			file := filepath.Join(home, config)
			write(t, file, test.text)
			found, err := route.ReadUser()
			if test.problem != "" {
				fails(t, err, file+":"+test.problem)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			same(t, "file", found.File, file)
			same(t, "default", text(found.Default), test.want)
			same(t, "warnings", route.Problems(found.Warnings).Error(), in(file, strings.Split(test.warnings, "\n")...))
		})
	}
}

func TestReadUserFindsAMistakeInEveryMalformedRoute(t *testing.T) {
	for name, value := range malformed {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			file := filepath.Join(home, ".config/spl/config.toml")
			write(t, file, "[route]\ndefault = '"+value+"'\n")
			_, err := route.ReadUser()
			fails(t, err, file+":2: route.default has a malformed route: "+form)
		})
	}
}

func TestReadUserWithoutSettings(t *testing.T) {
	for name, home := range map[string]string{"no file": t.TempDir(), "no home directory": ""} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", home)
			found, err := route.ReadUser()
			if err != nil || found.Default != nil || found.Warnings != nil {
				t.Errorf("found %v and %v, want nothing and no error", found, err)
			}
		})
	}
}

func TestReadUserFailsIfItCannotRead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, ".config/spl/config.toml/a file in a directory with its name"), "")
	if _, err := route.ReadUser(); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("the error %v", err)
	}
}

func TestTheStagesAreThoseOfTheFramework(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(framework, "prompts", "[0-9]-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	var stages []string
	for _, file := range files {
		stages = append(stages, strings.TrimSuffix(filepath.Base(file), ".md"))
	}
	if len(stages) == 0 || !slices.Equal(route.Stages, stages) {
		t.Errorf("spl knows %q, and the framework has %q", route.Stages, stages)
	}
}

// Whoever fills in the template gets a file that spl and the scripts can read.
func TestTheTemplateIsARunFileOnceItIsFilledIn(t *testing.T) {
	template, err := os.ReadFile(filepath.Join(framework, "templates", "RUN.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := testrepo.New(t, "go")
	write(t, filepath.Join(root, runFile), string(template))
	if _, err := route.ReadRun(root); err == nil {
		t.Error("the placeholders are taken for a route")
	}
	filled := regexp.MustCompile(`<[^!<>][^<>]*>`).ReplaceAllString(string(template), "filled")
	write(t, filepath.Join(root, runFile), filled)
	run, err := route.ReadRun(root)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, rule := range run.Rules {
		kind, _, _ := strings.Cut(rule.Name, " ")
		found = append(found, kind)
	}
	for _, kind := range []string{"Planning", "Risk", "Stage"} {
		if !slices.Contains(found, kind) {
			t.Errorf("the template has no rule %s, only %q", kind, found)
		}
	}
	same(t, "artifacts.sh", checked(t, root), "")
}
