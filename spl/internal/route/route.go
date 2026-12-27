// Package route reads which tool, model and effort a session gets: from RUN.md, from the field Route of a task, and
// from the settings of the person. It changes none of them.
//
// RUN.md and the tasks follow the rules of scripts/artifacts.sh, with the same messages. Change both together.
package route

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// spaces are the ones that every awk removes, whatever the locale is.
const spaces = " \t\n\v\f\r"

// Route is a tool with the model and the effort that it gets. An empty one is a "-" in the file: another rule or the
// tool itself decides it.
type Route struct {
	Tool, Model, Effort string

	// Only after Resolve or Choose: who chose the tool, such as "task T03", "risk High", "stage 4-review", "planning"
	// or "user default", and the model and the effort. The last two are empty if the tool itself decides.
	Rule, ModelRule, EffortRule string
}

// Rule says for some sessions which routes they can take.
type Rule struct {
	artifacts.Source
	Name       string  // as in the file: Planning, Risk High or Stage 4-review. For a task: Task T03
	Candidates []Route // the first one runs, and the others are the fallbacks in their order
}

// Problem is a mistake in a file. Its line is 0 if only the file is known.
type Problem struct {
	artifacts.Source
	Text string
}

// Problems is the error for a file that can be read but has mistakes.
type Problems []Problem

// Error has a line for each problem, as scripts/artifacts.sh prints them.
func (p Problems) Error() string {
	var lines []string
	for _, problem := range p {
		place := problem.File
		if problem.Line > 0 {
			place = fmt.Sprintf("%s:%d", place, problem.Line)
		}
		lines = append(lines, place+": "+problem.Text)
	}
	return strings.Join(lines, "\n")
}

// orNil is an error only if there is a problem.
func (p Problems) orNil() error {
	if len(p) == 0 {
		return nil
	}
	return p
}

// ForTask is the rule in the field Route of a task, and nil without one.
func ForTask(task artifacts.Task) (*Rule, error) {
	var rule *Rule
	var text string
	var problems Problems
	for _, field := range task.Fields {
		if field.Name != "Route" {
			continue
		}
		if rule != nil {
			problems = append(problems, Problem{field.Source,
				fmt.Sprintf("the Route of %s is already on line %d", task.ID, rule.Line)})
			continue
		}
		rule = &Rule{Source: field.Source, Name: "Task " + task.ID}
		for _, line := range field.Lines {
			text += " " + line.Text
		}
	}
	if rule == nil {
		return nil, nil
	}
	if rule.Candidates = parse(text); rule.Candidates == nil {
		problems = append(Problems{{rule.Source, malformed(rule.Name)}}, problems...)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return rule, nil
}

// A tool is a name and no path, and nothing can look like an option.
var (
	toolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	setting  = regexp.MustCompile(`^(-|[A-Za-z0-9][][A-Za-z0-9._:/@+-]*)$`)
)

// parse has the candidates of a route, or nil if it is malformed.
func parse(text string) []Route {
	var found []Route
	for candidate := range strings.SplitSeq(text, ";") {
		part := strings.Split(candidate, ",")
		if len(part) != 3 {
			return nil
		}
		for i := range part {
			part[i] = strings.Trim(part[i], spaces)
		}
		if !toolName.MatchString(part[0]) || !setting.MatchString(part[1]) || !setting.MatchString(part[2]) {
			return nil
		}
		found = append(found, Route{Tool: part[0], Model: unlessDash(part[1]), Effort: unlessDash(part[2])})
	}
	return found
}

func unlessDash(value string) string {
	if value == "-" {
		return ""
	}
	return value
}

func malformed(name string) string {
	return name + ` has a malformed route: write "<tool>, <model>, <effort>", with ";" before each fallback ` +
		`candidate and "-" for what another rule decides`
}
