// Package agents has what spl knows about each agent. Nothing else in spl depends on one of them.
package agents

import (
	"path/filepath"
	"strings"
)

// Default is the adapter that the loop takes if nobody names one.
const Default = "claude"

// Tool is the name of the agent that an adapter starts. The adapter is a name, or the path of a script.
func Tool(adapter string) string { return strings.TrimSuffix(filepath.Base(adapter), ".sh") }

// options are the ones of an agent for the model and the effort.
type options struct{ model, effort, config []string }

// The option config takes <key>=<value> with these keys.
const (
	modelKey  = "model"
	effortKey = "model_reasoning_effort"
)

var known = map[string]options{
	"claude": {model: []string{"--model"}, effort: []string{"--effort"}},
	"codex":  {model: []string{"--model", "-m"}, effort: []string{"--effort"}, config: []string{"--config", "-c"}},
}

// Settings are the model and the effort that the arguments of a tool ask for. They are nil if the
// arguments do not say it, because the tool then takes them from somewhere else.
func Settings(tool string, args []string) (model, effort *string) {
	of := known[tool]
	for i := range args {
		if value, ok := valueAt(args, i, of.model); ok {
			model = &value
		}
		if value, ok := valueAt(args, i, of.effort); ok {
			effort = &value
		}
		if setting, ok := valueAt(args, i, of.config); ok {
			key, value, _ := strings.Cut(setting, "=")
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			switch strings.TrimSpace(key) {
			case modelKey:
				model = &value
			case effortKey:
				effort = &value
			}
		}
	}
	return model, effort
}

// valueAt is the value of an option that is at this place: the rest after "=", the next argument, or what follows an
// option of one letter.
func valueAt(args []string, at int, names []string) (string, bool) {
	for _, name := range names {
		if args[at] == name && at+1 < len(args) {
			return args[at+1], true
		}
		if value, ok := strings.CutPrefix(args[at], name+"="); ok {
			return value, true
		}
		if value, ok := strings.CutPrefix(args[at], name); ok && len(name) == 2 && value != "" {
			return value, true
		}
	}
	return "", false
}
