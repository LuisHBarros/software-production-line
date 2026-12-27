package agents

import (
	"cmp"
	"encoding/json"
	"errors"
	"strings"
)

// claudeEvents hears the messages of claude -p --output-format stream-json. See testdata/README.md for the
// documentation.
type claudeEvents struct {
	session  string
	running  map[string]string // the tools by their ID
	said     string            // the last text of this turn
	asked    string            // the ID of the last question for a person
	question string            // and what it is, while nobody has answered it

	category string // of the failure that the last message of Claude Code is about
	problem  string // and its text
	refused  bool   // the last word on the limits of the plan is that nothing is left
	result   *claudeLine
}

// claudeLine has the fields of all messages that matter for the events.
type claudeLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Session string `json:"session_id"`
	Model   string `json:"model"`

	Message struct {
		Content []claudeBlock `json:"content"`
	} `json:"message"`
	Parent string `json:"parent_tool_use_id"` // the tool that a subagent works for
	Error  string `json:"error"`              // the category, if the message is about a failure

	Result  string   `json:"result"`
	Errors  []string `json:"errors"`
	IsError bool     `json:"is_error"`
	Status  int      `json:"api_error_status"`
	Reason  string   `json:"terminal_reason"`

	Limits struct {
		Status string `json:"status"`
		Extra  bool   `json:"isUsingOverage"` // the plan is used up, and the account pays for more
	} `json:"rate_limit_info"`
}

// claudeBlock is a text, the use of a tool or its result.
type claudeBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
	} `json:"input"`
	For     string `json:"tool_use_id"`
	IsError bool   `json:"is_error"`
}

// asks is the tool with which Claude Code asks a person.
const asks = "AskUserQuestion"

func (c *claudeEvents) hear(line []byte) ([]Event, bool) {
	var message claudeLine
	// A field of another type stays empty. That is no reason to leave out the others.
	var another *json.UnmarshalTypeError
	if err := json.Unmarshal(line, &message); err != nil && !errors.As(err, &another) || message.Type == "" {
		return nil, false
	}
	switch message.Type {
	case "system":
		// Each turn has this message. A session can have more than one, for example after work in the background.
		if message.Subtype == "init" && message.Session != c.session {
			c.session = message.Session
			return []Event{{Event: Started, Session: message.Session, Model: message.Model}}, true
		}
	case "rate_limit_event":
		c.refused = message.Limits.Status == "rejected" && !message.Limits.Extra
	case "assistant":
		return c.works(message), true
	case "user":
		return c.gets(message.Message.Content), true
	case "result":
		return c.ends(message), true
	}
	return nil, true
}

// works is about a message of the agent, or of Claude Code itself about a failure.
func (c *claudeEvents) works(message claudeLine) []Event {
	ours := message.Parent == "" // and not of a subagent
	c.result = nil
	if ours {
		c.category, c.problem = message.Error, ""
	}
	var events []Event
	for _, block := range message.Message.Content {
		switch {
		case block.Type == "tool_use":
			c.running[block.ID] = block.Name
			events = append(events, Event{Event: Tooling, Name: block.Name, State: Started})
			if ours && block.Name == asks {
				c.asked, c.question = block.ID, block.questions()
			}
		case block.Type != "text" || !ours:
		case message.Error != "":
			c.problem = block.Text // the end of the session has it
		default:
			events = append(events, c.says(block.Text)...)
		}
	}
	return events
}

func (b claudeBlock) questions() string {
	var all []string
	for _, one := range b.Input.Questions {
		all = append(all, one.Question)
	}
	return strings.Join(all, "\n")
}

func (c *claudeEvents) says(text string) []Event {
	c.said = strings.TrimSpace(text)
	if c.said == "" {
		return nil
	}
	return []Event{{Event: Output, Text: strings.TrimRight(text, "\n")}}
}

// gets is about what the agent gets back from its tools.
func (c *claudeEvents) gets(content []claudeBlock) []Event {
	c.result = nil
	var events []Event
	for _, block := range content {
		name, ok := c.running[block.For]
		if block.Type != "tool_result" || !ok {
			continue
		}
		delete(c.running, block.For)
		events = append(events, Event{Event: Tooling, Name: name, State: Ended})
		if block.For == c.asked && !block.IsError {
			c.question = "" // somebody has answered it, for example a hook
		}
	}
	return events
}

// ends is about the result of a turn. Its text is mostly the last one that the agent said.
func (c *claudeEvents) ends(message claudeLine) []Event {
	c.result = &message
	said := c.said
	c.said = ""
	if message.failed() || strings.HasSuffix(strings.TrimSpace(message.Result), said) && said != "" {
		return nil
	}
	events := c.says(message.Result)
	c.said = ""
	return events
}

func (l claudeLine) failed() bool { return l.IsError || l.Subtype != "success" }

func (c *claudeEvents) ending() outcome {
	end := outcome{question: c.question}
	switch {
	case c.result == nil:
		if c.category != "" {
			end.cause, end.text = c.cause(claudeLine{}, c.problem), c.problem
		}
	case c.result.failed():
		end.text = c.result.Result
		if end.text == "" {
			end.text = strings.Join(c.result.Errors, "\n")
		}
		end.cause = c.cause(*c.result, end.text)
	default:
		end.finished = true
	}
	return end
}

// cause is why a turn failed. The text comes first, because it tells some failures apart that have the same fields.
func (c *claudeEvents) cause(result claudeLine, text string) Cause {
	// Claude Code prints most texts with and without these words before them.
	short := strings.TrimPrefix(text, "API Error: ")
	if cause := cmp.Or(causeOf("claude", text), causeOf("claude", short)); cause != "" {
		return cause
	}
	if result.Reason == "prompt_too_long" {
		return Context
	}
	switch c.category {
	case "authentication_failed", "oauth_org_not_allowed", "account_on_hold", "cloud_credential_error":
		return Auth
	case "billing_error":
		return Quota
	case "rate_limit":
		return c.limit()
	case "overloaded", "server_error":
		return Outage
	}
	switch {
	case result.Status == 401:
		return Auth
	case result.Status == 429:
		return c.limit()
	case result.Status >= 500 && result.Status <= 599:
		return Outage
	}
	return Unknown
}

// limit tells a plan that is used up from too many requests for now, which have the same category and status.
func (c *claudeEvents) limit() Cause {
	if c.refused {
		return Quota
	}
	return RateLimit
}
