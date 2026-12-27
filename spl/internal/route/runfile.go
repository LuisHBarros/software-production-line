package route

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// runFile is where a project has its RUN.md, from the root.
const runFile = ".production-line/RUN.md"

const (
	planning     = "Planning"
	requirements = "0-requirements"
	plan         = "1-plan"
)

// Stages are the ones that a rule can name.
var Stages = []string{requirements, plan, "2-test", "3-build", "4-review", "5-fix-planning", "6-fix-execution",
	"7-verification", "8-learn", "9-apply-learnings"}

var risks = []string{"High", "Medium", "Low"}

// RunFile is a RUN.md.
type RunFile struct{ Rules []Rule }

// ReadRun reads the RUN.md of the project with this root. Without the file there are no rules.
func ReadRun(root string) (RunFile, error) {
	text, err := os.ReadFile(filepath.Join(root, runFile))
	if errors.Is(err, fs.ErrNotExist) {
		return RunFile{}, nil
	}
	if err != nil {
		return RunFile{}, err
	}
	in := &runReader{first: map[string]*Rule{}}
	for line := range strings.Lines(string(text)) {
		in.at.File = runFile
		in.at.Line++
		in.read(line)
	}
	if in.comment > 0 {
		in.problems = append(in.problems, Problem{artifacts.Source{File: runFile, Line: in.comment}, "a comment that does not end"})
	}
	in.checkConversation()
	if len(in.problems) > 0 {
		slices.SortStableFunc(in.problems, func(a, b Problem) int { return a.Line - b.Line })
		return RunFile{}, in.problems
	}
	return RunFile{Rules: in.rules}, nil
}

// runReader is check_run of scripts/artifacts.sh.
type runReader struct {
	at       artifacts.Source // the line that it reads
	comment  int              // the line where an open comment starts, or 0
	routing  bool             // the line is under ## Routing
	rules    []Rule
	first    map[string]*Rule // by name, also with a malformed route, which has no candidates
	problems Problems
}

var (
	heading  = regexp.MustCompile(`^##? `)
	ruleLine = regexp.MustCompile(`^- ([^:]+):(.*)`)
)

func (r *runReader) problem(format string, args ...any) {
	r.problems = append(r.problems, Problem{r.at, fmt.Sprintf(format, args...)})
}

func (r *runReader) read(line string) {
	line = strings.ReplaceAll(r.withoutComments(strings.TrimSuffix(line, "\n")), "`", "")
	if heading.MatchString(line) {
		r.routing = strings.Trim(line, spaces) == "## Routing"
		return
	}
	if strings.Trim(line, spaces) == "" {
		return
	}
	item := ruleLine.FindStringSubmatch(line)
	if item == nil {
		if r.routing {
			r.problem(`not a rule: write "- <rule>: <tool>, <model>, <effort>", or put it in a comment`)
		}
		return
	}
	name := strings.Join(strings.FieldsFunc(item[1], func(char rune) bool { return strings.ContainsRune(spaces, char) }), " ")
	unknown := unknownRule(name)
	switch {
	case !r.routing && unknown == "":
		r.problem("%s is not under ## Routing", name)
	case !r.routing:
	case unknown != "":
		r.problem("%s", unknown)
	case r.first[name] != nil:
		r.problem("%s is already on line %d", name, r.first[name].Line)
	default:
		r.add(Rule{Source: r.at, Name: name, Candidates: parse(item[2])})
	}
}

func (r *runReader) add(rule Rule) {
	r.first[rule.Name] = &rule
	r.rules = append(r.rules, rule)
	if rule.Candidates == nil {
		r.problem("%s", malformed(rule.Name))
	}
}

// withoutComments is the line without its comments, which can go on over several lines.
func (r *runReader) withoutComments(line string) string {
	var rest strings.Builder
	for {
		if r.comment > 0 {
			_, after, ended := strings.Cut(line, "-->")
			if !ended {
				return rest.String()
			}
			r.comment, line = 0, after
		}
		before, after, started := strings.Cut(line, "<!--")
		rest.WriteString(before)
		if !started {
			return rest.String()
		}
		r.comment, line = r.at.Line, after
	}
}

// unknownRule says why no session has a rule with this name, or nothing if one can have it.
func unknownRule(name string) string {
	kind, of, _ := strings.Cut(name, " ")
	switch {
	case name == planning, kind == "Risk" && slices.Contains(risks, of), kind == "Stage" && slices.Contains(Stages, of):
		return ""
	case kind == "Risk" && of != "":
		return "unknown risk " + of + ": use High, Medium or Low"
	case kind == "Stage" && of != "":
		return "unknown stage " + of + ": use " + strings.Join(Stages, ", ")
	}
	return "unknown rule " + name + ": use Planning, Risk <risk> or Stage <stage>"
}

// checkConversation finds two rules for stages 0 and 1, which share a conversation and so have one route.
func (r *runReader) checkConversation() {
	const one = ". They share a conversation: write only the rule Planning"
	both, first, second := r.first[planning], r.first["Stage "+requirements], r.first["Stage "+plan]
	compare := func(rule, other *Rule) {
		if rule != nil && rule.Candidates != nil && other.Candidates != nil && !slices.Equal(rule.Candidates, other.Candidates) {
			r.problems = append(r.problems, Problem{rule.Source,
				fmt.Sprintf("%s has another route than %s on line %d%s", rule.Name, other.Name, other.Line, one)})
		}
	}
	alone := func(rule *Rule, other string) {
		r.problems = append(r.problems, Problem{rule.Source, rule.Name + " has no Stage " + other + " beside it" + one})
	}
	switch {
	case both != nil:
		compare(first, both)
		compare(second, both)
	case first != nil && second != nil:
		compare(second, first)
	case first != nil:
		alone(first, plan)
	case second != nil:
		alone(second, requirements)
	}
}
