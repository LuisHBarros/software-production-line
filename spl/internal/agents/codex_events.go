package agents

import (
	"cmp"
	"encoding/json"
	"strings"
)

// codexEvents hears the events of codex exec --json, which name no model. See testdata/README.md for the
// documentation.
type codexEvents struct {
	running  map[string]bool // the tools by the ID of their item
	finished bool
	failed   bool
	problem  string
}

// codexLine is an event with the field that only the events of spl need.
type codexLine struct {
	codexEvent
	Thread string `json:"thread_id"`
}

func (c *codexEvents) hear(line []byte) ([]Event, bool) {
	var event codexLine
	if err := json.Unmarshal(line, &event); err != nil || event.Type == "" {
		return nil, false
	}
	switch event.Type {
	case "thread.started":
		return []Event{{Event: Started, Session: event.Thread}}, true
	case "turn.started":
		c.finished = false
	case "turn.completed":
		c.finished, c.failed, c.problem = true, false, ""
	case "turn.failed":
		c.fails(event.Error.Message)
	case "error": // also before Codex tries again
		c.fails(event.Message)
	case "item.started":
		return c.starts(event.Item), true
	case "item.completed":
		return c.completes(event.Item), true
	}
	return nil, true
}

func (c *codexEvents) fails(text string) {
	c.finished, c.failed, c.problem = false, true, cmp.Or(text, c.problem)
}

// toolName is what Codex calls the tool that an item is about, or empty if it is about something else.
func (i codexItem) toolName() string {
	switch i.Type {
	case "command_execution", "file_change", "web_search":
		return i.Type
	case "mcp_tool_call":
		return i.Server + "." + i.Tool
	case "tool_call", "collab_tool_call":
		return i.Tool
	}
	return ""
}

func (c *codexEvents) starts(item codexItem) []Event {
	name := item.toolName()
	if name == "" || c.running[item.ID] {
		return nil
	}
	c.running[item.ID] = true
	return []Event{{Event: Tooling, Name: name, State: Started}}
}

// completes also says that a tool started if Codex did not. It reports a change of files only at the end.
func (c *codexEvents) completes(item codexItem) []Event {
	if item.Type == "agent_message" && item.Text != "" {
		return []Event{{Event: Output, Text: strings.TrimRight(item.Text, "\n")}}
	}
	name := item.toolName()
	if name == "" {
		return nil
	}
	events := append(c.starts(item), Event{Event: Tooling, Name: name, State: Ended})
	delete(c.running, item.ID)
	return events
}

func (c *codexEvents) ending() outcome {
	end := outcome{finished: c.finished, text: c.problem}
	if c.failed {
		end.cause = cmp.Or(causeOf("codex", c.problem), Unknown)
	}
	return end
}
