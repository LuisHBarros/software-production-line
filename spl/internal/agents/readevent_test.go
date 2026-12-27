package agents_test

import (
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

func TestReadEvent(t *testing.T) {
	for line, want := range map[string]agents.Event{
		`{"v":1,"event":"started","session":"a","model":"m","new":1}`: {Version: 1, Event: agents.Started, Session: "a", Model: "m"},
		`{"v":1,"event":"tool","name":"Bash","state":"ended"}`:        {Version: 1, Event: agents.Tooling, Name: "Bash", State: agents.Ended},
		`{"v":1,"event":"output","task":"T01","stage":"2-test"}`:      {Version: 1, Event: agents.Output, Task: "T01", Stage: "2-test"},
		`{"v":1,"event":"waiting","text":"?"}`:                        {Version: 1, Event: agents.Waiting, Text: "?"},
		`{"v":1,"event":"ended","cause":"quota","text":"x"}`:          {Version: 1, Event: agents.Ended, Cause: agents.Quota, Text: "x"},
		`{"v":1,"event":"ended","cause":"tired"}`:                     {Version: 1, Event: agents.Ended, Cause: agents.Unknown},
		`{"v":1,"event":"ended"}`:                                     {Version: 1, Event: agents.Ended, Cause: agents.Unknown},
	} {
		if got, ok := agents.ReadEvent([]byte(line)); !ok || got != want {
			t.Errorf("%s is %+v, %t", line, got, ok)
		}
	}
	for _, line := range []string{"", `{"v":1,"event":"outp`, `{"v":2,"event":"output"}`, `{"event":"output"}`, `{"v":1}`, `{"v":1,"event":"new"}`, `[]`} {
		if got, ok := agents.ReadEvent([]byte(line)); ok {
			t.Errorf("%s is %+v", line, got)
		}
	}
}
