package agents_test

import (
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

func TestSettingsAreWhatTheArgumentsAskFor(t *testing.T) {
	for _, test := range []struct{ tool, args, model, effort string }{
		{"claude", "", "", ""},
		{"claude", "--model opus --effort high", "opus", "high"},
		{"claude", "--effort=max --verbose --model=claude-x", "claude-x", "max"},
		{"claude", "--model opus --model haiku", "haiku", ""},
		{"claude", "--model", "", ""},
		{"claude", "--fallback-model haiku -m opus", "", ""},
		{"codex", "", "", ""},
		{"codex", "-m gpt --config model_reasoning_effort=high", "gpt", "high"},
		{"codex", "--model=gpt -c model_reasoning_effort=\"low\"", "gpt", "low"},
		{"codex", "-c model='gpt' -c sandbox=x --config=model_reasoning_effort=low", "gpt", "low"},
		{"codex", "--effort high -c", "", "high"},
		{"codex", "-mgpt --effort=low", "gpt", "low"},
		{"codex", "-cmodel=gpt -cmodel_reasoning_effort='high'", "gpt", "high"},
		{"codex", "-c=model=gpt -csandbox=x -m", "gpt", ""},
		{"claude", "--modelopus --effortless high", "", ""},
		// Nothing here knows what the arguments of another tool mean.
		{"agent", "--model opus --effort high", "", ""},
	} {
		model, effort := agents.Settings(test.tool, strings.Fields(test.args))
		expect(t, test.tool+" "+test.args+": the model", model, test.model)
		expect(t, test.tool+" "+test.args+": the effort", effort, test.effort)
	}
	// Codex takes spaces around the parts, and so does its adapter.
	model, effort := agents.Settings("codex", []string{"-c", "model = \"gpt\"", "-c model_reasoning_effort = low"})
	expect(t, "with spaces: the model", model, "gpt")
	expect(t, "with spaces: the effort", effort, "low")
}

// expect compares a value, which is nil if nobody knows it.
func expect(t *testing.T, name string, got *string, want string) {
	t.Helper()
	switch {
	case got == nil && want != "":
		t.Errorf("%s is unknown, want %q", name, want)
	case got != nil && *got != want:
		t.Errorf("%s is %q, want %q", name, *got, want)
	case got != nil && want == "":
		t.Errorf("%s is empty, not unknown", name)
	}
}

func TestToolIsTheNameOfTheAdapter(t *testing.T) {
	for adapter, want := range map[string]string{
		"claude": "claude", "/work/adapters/codex.sh": "codex", "./agent": "agent", "tools/my.agent.sh": "my.agent",
	} {
		if got := agents.Tool(adapter); got != want {
			t.Errorf("the tool of %s is %q, want %q", adapter, got, want)
		}
	}
}
