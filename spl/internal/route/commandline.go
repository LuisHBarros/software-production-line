package route

import (
	"fmt"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

// CommandLine is what a person says for every session of a run.
type CommandLine struct {
	Agent    string   // after --agent: the name of an adapter or its path, and empty without it
	Variable string   // $PRODUCTION_LINE_AGENT, which counts only where no rule applies
	Args     []string // after --, for the agent
}

// Choose has what runs in each session of a run, from the candidates that Resolve has for it. With --agent no rule
// counts. Without it, arguments after -- are refused if they do not fit all sessions. Only the first candidates count
// for that, because the others do not run.
func (c CommandLine) Choose(sessions ...[]Route) ([][]Route, error) {
	found := make([][]Route, len(sessions))
	for i, candidates := range sessions {
		switch {
		case c.Agent != "":
			candidates = []Route{{Tool: c.Agent, Rule: "--agent"}}
		case len(candidates) > 0:
		case c.Variable != "":
			candidates = []Route{{Tool: c.Variable, Rule: "$PRODUCTION_LINE_AGENT"}}
		default:
			candidates = []Route{{Tool: agents.Default, Rule: "default"}}
		}
		found[i] = candidates
	}
	if len(c.Args) == 0 {
		return found, nil
	}
	return found, c.fits(found)
}

// fits says why the arguments cannot go to every session. With --agent they always can.
func (c CommandLine) fits(sessions [][]Route) error {
	for _, candidates := range sessions {
		if first, one := sessions[0][0].Tool, candidates[0].Tool; one != first {
			return fmt.Errorf("the arguments after -- are for one tool, and the routes need %s and %s: "+
				"name one with --agent, or leave the arguments out", first, one)
		}
	}
	for _, candidates := range sessions {
		one := candidates[0]
		model, effort := agents.Settings(agents.Tool(one.Tool), c.Args)
		for _, set := range []struct {
			what, rule string
			value      *string
		}{{"model", one.ModelRule, model}, {"effort", one.EffortRule, effort}} {
			if set.value != nil && set.rule != "" {
				return fmt.Errorf("the arguments after -- set the %s of %s, and so does %s: leave one of them out, "+
					"or name the tool with --agent", set.what, one.Tool, set.rule)
			}
		}
	}
	return nil
}
