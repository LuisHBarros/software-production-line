package agents

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// codex reads the events of codex exec --json. As in its text format, the progress goes to stderr and only the
// last message to stdout. It gives the tokens of the session, but neither the model nor a cost. See
// testdata/README.md for the documentation.
type codex struct {
	resumed bool // the figures are also those of earlier sessions
	helped  bool // another agent took part, whose tokens may not be there
	started map[string]bool
	message string
	turns   int
	tokens  codexTokens // of the last turn
}

// codexTokens are the figures of a turn. The input has the tokens from a cache too, and the output those of
// the reasoning.
type codexTokens struct {
	Input  *int64 `json:"input_tokens"`
	Output *int64 `json:"output_tokens"`
}

type codexEvent struct {
	Type    string      `json:"type"`
	Usage   codexTokens `json:"usage"`
	Message string      `json:"message"` // of an error
	Error   struct {
		Message string `json:"message"`
	} `json:"error"` // of a turn that failed
	Item codexItem `json:"item"`
}

type codexItem struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Text     string `json:"text"`
	Message  string `json:"message"`
	Status   string `json:"status"`
	Command  string `json:"command"`
	Output   string `json:"aggregated_output"`
	ExitCode *int   `json:"exit_code"`
	Changes  []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
	Server string `json:"server"`
	Tool   string `json:"tool"`
	Query  string `json:"query"`
	Error  struct {
		Message string `json:"message"`
	} `json:"error"` // of a tool
}

// trouble is how an item ended if that is not well, like failed or declined.
func (i codexItem) trouble() string {
	if i.Status == "completed" || i.Status == "in_progress" {
		return ""
	}
	return i.Status
}

func codexFormat(command []string) ([]string, bool, format) {
	args := command[1:]
	read := &codex{resumed: slices.Contains(args, "resume") || slices.Contains(args, "fork"), started: map[string]bool{}}
	if has(args, "--json", "--experimental-json") || len(args) == 0 {
		return command, false, read
	}
	return slices.Insert(slices.Clone(command), 2, "--json"), true, read // after exec
}

func (c *codex) show(line []byte) (_, progress string, ok bool) {
	var event codexEvent
	if err := json.Unmarshal(line, &event); err != nil || event.Type == "" {
		return "", "", false
	}
	c.helped = c.helped || event.Item.Type == "collab_tool_call" || event.Item.Type == "sub_agent_activity"
	switch event.Type {
	case "item.started":
		progress = c.starts(event.Item)
	case "item.completed":
		progress = c.completes(event.Item)
	case "turn.completed":
		c.turns++
		c.tokens = event.Usage
	case "turn.failed":
		progress = problem(event.Error.Message)
	case "error":
		progress = problem(event.Message)
	}
	return "", progress, true
}

func problem(text string) string { return "ERROR: " + lineOf(text) }

// starts shows a command before its output is there, because it can take long.
func (c *codex) starts(item codexItem) string {
	if item.Type != "command_execution" {
		return ""
	}
	c.started[item.ID] = true
	return "exec\n" + lineOf(item.Command)
}

func (c *codex) completes(item codexItem) string {
	switch item.Type {
	case "agent_message":
		c.message = item.Text
		return "codex\n" + lineOf(item.Text)
	case "reasoning":
		return "thinking\n" + lineOf(item.Text)
	case "command_execution":
		return c.commandEnds(item)
	case "file_change":
		var changes strings.Builder
		for _, change := range item.Changes {
			fmt.Fprintf(&changes, "%s %s\n", change.Kind, change.Path)
		}
		return ending("file changes", item.trouble(), "") + changes.String()
	case "mcp_tool_call":
		return ending("tool "+item.Server+"."+item.Tool, item.trouble(), item.Error.Message)
	case "web_search":
		return "web search " + lineOf(item.Query)
	case "error":
		return problem(item.Message)
	}
	// Only the name, because nobody knows what else is in it.
	return item.Type + "\n"
}

// ending is a line with what was done, how that ended and why, as far as these are there.
func ending(what, trouble, why string) string {
	if trouble != "" {
		what += " " + trouble
	}
	if why != "" {
		what += ": " + why
	}
	return lineOf(what)
}

func (c *codex) commandEnds(item codexItem) string {
	shown := lineOf(item.Output)
	if !c.started[item.ID] {
		shown = c.starts(item) + shown
	}
	if item.ExitCode != nil && *item.ExitCode != 0 {
		return shown + fmt.Sprintf("exit code %d\n", *item.ExitCode)
	}
	return shown + lineOf(item.trouble())
}

func (c *codex) last() string { return lineOf(c.message) }

func (c *codex) usage(code int) Usage {
	if c.turns != 1 || c.resumed || c.helped || code > 128 {
		return Usage{}
	}
	var in, out sum
	in.add(c.tokens.Input)
	out.add(c.tokens.Output)
	return Usage{TokensIn: in.total(), TokensOut: out.total()}
}
