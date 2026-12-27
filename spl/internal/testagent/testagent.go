// Package testagent plays an agent, for the tests of spl. No session of it costs anything or needs a network.
//
// Like a real agent, it is started by an adapter for each session, and knows only what the adapter gets: the text on
// stdin, and the variables of the adapter contract. It does the work of a stage by applying files that were prepared
// for a fixture. A script says what goes differently, one step after the other, over all sessions and tools.
package testagent

import (
	"io"
	"testing"
)

// Script is what the sessions of an agent do.
type Script struct {
	Fixture string `json:"fixture"` // go, python or typescript
	// Tools has what a tool supports, if that is not the same as in capabilities. The keys are those of the
	// adapter contract, such as interactive.
	Tools map[string]map[string]string `json:"tools,omitzero"`
	// Steps are taken in their order. A step waits until there is a session that fits it, and all sessions before
	// that one, and after the last step, only do the work of their stage.
	Steps []Step `json:"steps,omitzero"`
}

// Step is what one session does differently. In a conversation, each turn is a session here.
type Step struct {
	// The session that the step is for. What is empty fits every session.
	Tool  string `json:"tool,omitzero"`
	Stage string `json:"stage,omitzero"`
	Task  string `json:"task,omitzero"`

	// Asks is a question. The session does nothing but ask it.
	Asks string `json:"asks,omitzero"`
	// Halfway stops the session in the middle of its first edit. It is killed there, unless Hangs or Cause say more.
	Halfway bool `json:"halfway,omitzero"`
	// Hangs lets the session wait where it stops, until a signal cancels it.
	Hangs bool `json:"hangs,omitzero"`
	// Cause lets the session fail with one of Causes. Without Halfway it has not changed anything before.
	Cause string `json:"cause,omitzero"`
}

// Causes are those that a session can fail with, and what the agent says then.
var Causes map[string]string

// Turn is a session that an agent had, or a turn of a conversation.
type Turn struct {
	Number  int    `json:"number"` // the first one of all tools is 1
	Tool    string `json:"tool"`
	Stage   string `json:"stage"`
	Task    string `json:"task,omitzero"`
	Session string `json:"session"` // the ID of the tool, which is the same in all turns of a conversation

	// What was asked for.
	Model       string   `json:"model,omitzero"`
	Effort      string   `json:"effort,omitzero"`
	Interactive string   `json:"interactive,omitzero"`
	Arguments   []string `json:"arguments,omitzero"`

	Message string `json:"message"`          // the text of the session, or what the person wrote
	Feature string `json:"feature,omitzero"` // the directory that the text names, or an earlier one of the conversation
	Step    int    `json:"step,omitzero"`    // the step that it took, where the first one is 1
	Done    bool   `json:"done"`             // it did the work of its stage
}

// Agent is an agent with its script, under the name of one or more tools.
type Agent struct {
	Directory string // with the script, the adapters and the turns
}

// Install makes an agent that lasts as long as the test. The program is spl/cmd/spl-fake-agent, which the test has
// to build.
func Install(t testing.TB, program string, script Script) Agent { return Agent{} }

// Adapter is the path of the adapter that starts the agent under the name of a tool.
func (a Agent) Adapter(t testing.TB, tool string) string { return "" }

// Turns are the sessions so far, of all tools, in the order in which they started.
func (a Agent) Turns() ([]Turn, error) { return nil, nil }

// Main plays the session that an adapter starts, and returns its exit code. The arguments are the name of the tool,
// the directory of the agent, and those that are for the agent.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int { return 0 }
