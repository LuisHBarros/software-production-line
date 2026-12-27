package route

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// Discovery is the one session without a number. No rule can name it, so it has only the user default.
const Discovery = "project-discovery"

// takes has the start of the IDs for each stage that has a task, and examples the first ID of each kind.
var (
	takes    = map[string]string{"2-test": "T", "3-build": "T", "6-fix-execution": "FIX-"}
	examples = map[string]string{"T": "T01", "FIX-": "FIX-001"}
)

// Session is what a route is for.
type Session struct {
	Stage string           // one of Stages, or Discovery
	Task  string           // T03 or FIX-001, and empty if the stage has no task
	Tasks []artifacts.Task // all of the feature
}

// Resolve has the candidates for a session in their order. The first one runs. There is none if no rule applies.
//
// The first rule that applies chooses the tools: the one of the task, then the risk, the stage and the default of the
// person. What it leaves open comes from the next one that has the same tool.
func Resolve(session Session, run RunFile, user UserConfig) ([]Route, error) {
	rules, err := session.rules(run, user)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	found := slices.Clone(rules[0].Candidates)
	for i := range found {
		one := &found[i]
		one.Rule = rules[0].Name
		one.take(*one, rules[0].Name)
		for _, rule := range rules[1:] {
			if same := slices.IndexFunc(rule.Candidates, func(r Route) bool { return r.Tool == one.Tool }); same >= 0 {
				one.take(rule.Candidates[same], rule.Name)
			}
		}
	}
	return found, nil
}

// take fills in what is still open with the values of a rule.
func (r *Route) take(from Route, rule string) {
	if r.ModelRule == "" && from.Model != "" {
		r.Model, r.ModelRule = from.Model, rule
	}
	if r.EffortRule == "" && from.Effort != "" {
		r.Effort, r.EffortRule = from.Effort, rule
	}
}

// rules are the ones that apply to the session, the first one first, with the names that a person reads in a preview.
func (s Session) rules(run RunFile, user UserConfig) ([]Rule, error) {
	task, err := s.task()
	if err != nil {
		return nil, err
	}
	var found []Rule
	if task != nil {
		own, err := ForTask(*task)
		if err != nil {
			return nil, err
		}
		if own != nil {
			found = append(found, *own)
		}
	}
	names, err := s.names(task, run)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if i := slices.IndexFunc(run.Rules, func(rule Rule) bool { return rule.Name == name }); i >= 0 {
			found = append(found, run.Rules[i])
		}
	}
	for i := range found {
		found[i].Name = strings.ToLower(found[i].Name[:1]) + found[i].Name[1:]
	}
	if user.Default != nil {
		found = append(found, Rule{Name: "user default", Candidates: user.Default})
	}
	return found, nil
}

// names are those of the rules in RUN.md that can apply to the session, in their order.
func (s Session) names(task *artifacts.Task, run RunFile) ([]string, error) {
	if s.Stage == Discovery {
		return nil, nil
	}
	var names []string
	if slices.ContainsFunc(run.Rules, func(rule Rule) bool { return strings.HasPrefix(rule.Name, "Risk ") }) {
		risk, err := s.risk(task)
		if err != nil {
			return nil, err
		}
		names = append(names, "Risk "+risk)
	}
	if s.Stage == requirements || s.Stage == plan {
		names = append(names, planning)
	}
	return append(names, "Stage "+s.Stage), nil
}

// task is the one of the session, and nil if its stage has none.
func (s Session) task() (*artifacts.Task, error) {
	prefix := takes[s.Stage]
	switch {
	case s.Stage != Discovery && !slices.Contains(Stages, s.Stage):
		return nil, fmt.Errorf("there is no stage %s: use %s, %s", s.Stage, Discovery, strings.Join(Stages, ", "))
	case prefix == "" && s.Task != "":
		return nil, fmt.Errorf("%s has no task", s.Stage)
	case prefix == "":
		return nil, nil
	case s.Task == "":
		return nil, fmt.Errorf("%s needs a task, such as %s", s.Stage, examples[prefix])
	}
	i := slices.IndexFunc(s.Tasks, func(task artifacts.Task) bool { return task.ID == s.Task })
	switch {
	case i < 0:
		return nil, fmt.Errorf("there is no task %s in the TASKS.md of the feature", s.Task)
	case !strings.HasPrefix(s.Task, prefix):
		return nil, fmt.Errorf("%s has no %s", s.Task, s.Stage)
	}
	return &s.Tasks[i], nil
}

// risk is the one of the task or, without one, the highest of the open tasks. It is empty if no task has one.
func (s Session) risk(task *artifacts.Task) (string, error) {
	if task != nil {
		return riskOf(*task)
	}
	highest := len(risks)
	for _, task := range s.Tasks {
		if task.Done {
			continue
		}
		risk, err := riskOf(task)
		if err != nil {
			return "", err
		}
		if risk != "" {
			highest = min(highest, slices.Index(risks, risk))
		}
	}
	if highest == len(risks) {
		return "", nil
	}
	return risks[highest], nil
}

// riskOf is empty if the task does not say it. Another word than the ones of the rules is a mistake, because the task
// would silently get the route of a lower risk.
func riskOf(task artifacts.Task) (string, error) {
	i := slices.IndexFunc(task.Fields, func(field artifacts.Field) bool { return field.Name == "Risk" })
	if i < 0 {
		return "", nil
	}
	var words []string
	for _, line := range task.Fields[i].Lines {
		words = append(words, line.Text)
	}
	risk := strings.Trim(strings.Join(words, " "), spaces)
	if risk != "" && !slices.Contains(risks, risk) {
		return "", Problems{{task.Fields[i].Source,
			fmt.Sprintf("the Risk of %s is %s: use High, Medium or Low", task.ID, risk)}}
	}
	return risk, nil
}
