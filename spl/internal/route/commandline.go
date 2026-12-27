package route

import "errors"

// CommandLine is what a person says for every session of a run.
type CommandLine struct {
	Agent    string   // after --agent: the name of an adapter or its path, and empty without it
	Variable string   // $PRODUCTION_LINE_AGENT, which counts only where no rule applies
	Args     []string // after --, for the agent
}

// Choose has what runs in each session of a run, from the candidates that Resolve has for it.
func (c CommandLine) Choose(sessions ...[]Route) ([][]Route, error) {
	return nil, errors.New("not implemented")
}
