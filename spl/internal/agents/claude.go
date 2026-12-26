package agents

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
)

// claude reads the messages of claude -p --output-format stream-json. The text format prints the result of
// each turn, and this has them too. The usage is in the last result: the one of the whole session, with
// subagents. See testdata/README.md for the documentation.
type claude struct {
	resumed bool // the figures are also those of earlier sessions
	model   *string
	models  bool // there was more than one
	result  *claudeMessage
}

// claudeMessage has the fields of all messages that matter here.
type claudeMessage struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`

	Model string `json:"model"` // of the main loop, in the first message

	Result     string          `json:"result"`
	Errors     []string        `json:"errors"`
	IsError    bool            `json:"is_error"`
	CostUSD    json.RawMessage `json:"total_cost_usd"`
	ModelUsage json.RawMessage `json:"modelUsage"`
}

// claudeModel is what the session used of one model.
type claudeModel struct {
	Input         *int64 `json:"inputTokens"`
	Output        *int64 `json:"outputTokens"`
	CacheRead     *int64 `json:"cacheReadInputTokens"`
	CacheCreation *int64 `json:"cacheCreationInputTokens"`
	CostBasis     string `json:"costBasis"` // the price table, or unknown if none has the model
}

func claudeFormat(command []string) ([]string, bool, format) {
	args := command[1:]
	read := &claude{resumed: has(args, "--continue", "-c", "--resume", "-r", "--from-pr", "--teleport")}
	if has(args, "--output-format") {
		return command, false, read
	}
	return slices.Insert(slices.Clone(command), 1, "--output-format", "stream-json", "--verbose"), true, read
}

// has says if one of these options is there, also as <option>=<value>.
func has(args []string, options ...string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		name, _, _ := strings.Cut(arg, "=")
		return slices.Contains(options, name)
	})
}

func (c *claude) show(line []byte) (words, _ string, ok bool) {
	var message claudeMessage
	if err := json.Unmarshal(line, &message); err != nil || message.Type == "" {
		return "", "", false
	}
	switch message.Type {
	case "system":
		if message.Subtype == "init" && message.Model != "" {
			c.models = c.models || c.model != nil && *c.model != message.Model
			c.model = &message.Model
		}
	case "assistant", "user":
		c.result = nil // another turn, whose tokens are not in the result before it
	case "result":
		c.result = &message
		return message.words(), "", true
	}
	return "", "", true
}

func (m *claudeMessage) words() string {
	if m.Subtype == "success" {
		return lineOf(m.Result)
	}
	return strings.Join(append([]string{"Error: " + m.Subtype}, m.Errors...), ": ") + "\n"
}

func (c *claude) last() string { return "" }

func (c *claude) usage(code int) Usage {
	var usage Usage
	if !c.models {
		usage.Model = c.model
	}
	// After a signal there is no result of the turn that it stopped.
	if c.result == nil || c.resumed || code > 128 {
		return usage
	}
	var models map[string]claudeModel
	if json.Unmarshal(c.result.ModelUsage, &models) != nil || models == nil {
		return usage
	}
	// The figures of a session that crashed can be 0 although it used something.
	crashed := code != 0 || c.result.IsError || c.result.Subtype != "success"
	var in, out sum
	for _, model := range models {
		in.add(model.Input, model.CacheRead, model.CacheCreation)
		out.add(model.Output)
	}
	usage.TokensIn, usage.TokensOut = in.total(), out.total()
	cost, ok := NanoUSD(string(c.result.CostUSD))
	if ok && priced(models, cost) && !(crashed && cost == 0) {
		// Claude Code works it out itself from a table of prices.
		usage.CostUSD, usage.CostSource = []byte(c.result.CostUSD), new(estimated)
	}
	return usage
}

// estimated is the source of a cost that was worked out from tokens and prices.
const estimated = "estimated"

// priced says if every model had a price. Older versions do not say it, and then only a cost of 0 is in doubt.
func priced(models map[string]claudeModel, cost int64) bool {
	for _, model := range models {
		if model.CostBasis == "unknown" || model.CostBasis == "" && cost == 0 {
			return false
		}
	}
	return true
}

// sum adds tokens, and is unknown if one of them is, or if there are none: every answer takes some.
type sum struct {
	tokens  int64
	unknown bool
}

func (s *sum) add(values ...*int64) {
	for _, value := range values {
		if value == nil || *value < 0 || *value > math.MaxInt64-s.tokens {
			s.unknown = true
			return
		}
		s.tokens += *value
	}
}

func (s *sum) total() *int64 {
	if s.unknown || s.tokens == 0 {
		return nil
	}
	return &s.tokens
}
