// Package agents has what spl knows about each agent. Nothing else in spl depends on one of them.
package agents

// Default is the adapter that the loop takes if nobody names one.
const Default = "claude"

// Tool is the name of the agent that an adapter starts. The adapter is a name, or the path of a script.
func Tool(adapter string) string { return "" }

// Settings are the model and the effort that the arguments of a tool ask for. They are nil if the
// arguments do not say it, because the tool then takes them from somewhere else.
func Settings(tool string, args []string) (model, effort *string) { return new(""), new("") }
