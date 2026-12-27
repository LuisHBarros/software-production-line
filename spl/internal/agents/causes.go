package agents

import "regexp"

// Cause is why a session ended before its work was done.
type Cause string

const (
	None      Cause = "none"       // it was done
	Quota     Cause = "quota"      // what the account may use is used up
	RateLimit Cause = "rate_limit" // too many requests for now
	Outage    Cause = "outage"     // the service does not answer, or cannot do it for now
	Context   Cause = "context"    // the conversation is too long for the model
	Auth      Cause = "auth"       // the tool is not signed in, or may not be used
	Cancelled Cause = "cancelled"  // by a signal
	Unknown   Cause = "unknown"    // everything that no tool says in a field or in one of the known texts
)

var causes = []Cause{None, Quota, RateLimit, Outage, Context, Auth, Cancelled, Unknown}

// The sources of the known texts. testdata/README.md says more about them.
const (
	claudeErrors = "https://code.claude.com/docs/en/errors"
	codexProgram = "the texts in the program of @openai/codex 0.180.0"
	codexIssue   = "https://github.com/openai/codex/issues/9135"
)

// knownTexts are the starts of what a tool prints about a failure, where it has no field for the cause. The first
// one that fits counts. A text that is not here is no guess: its cause is unknown.
var knownTexts = []struct {
	tool   string
	cause  Cause
	start  *regexp.Regexp
	source string
}{
	// The documentation says that this one is about the plan, and that nothing is used up.
	{"claude", Unknown, start(`Usage credits required for 1M context`), claudeErrors},
	{"claude", RateLimit, start(`Server is temporarily limiting requests|Request rejected \(429\)`), claudeErrors},
	{"claude", Quota, start(`You['’]ve hit your .*(limit|budget)\b`), claudeErrors},
	{"claude", Quota, start(`Credit balance (is )?too low|Usage credits ran out|Out of usage credits`), claudeErrors},
	{"claude", Quota, start(`spend limit reached|This request exceeds your group['’]s budget`), claudeErrors},
	{"claude", Context, start(`Prompt is too long|Input is too long for requested model`), claudeErrors},
	{"claude", Context, start(`capability_rejected: prompt_too_long`), claudeErrors},
	// With a number alone it can be about anything, such as "500 tests failed".
	{"claude", Outage, start(`API Error: 5\d\d |Repeated 529 Overloaded errors`), claudeErrors},
	{"claude", Outage, start(`No response from API|Request timed out|Unable to connect to API`), claudeErrors},
	{"claude", Outage, start(`Connection (refused|dropped|lost)|Can['’]t reach the API server|No internet route`), claudeErrors},
	{"claude", Auth, start(`Not logged in|Invalid API key|Login expired|OAuth token revoked`), claudeErrors},

	{"codex", Quota, start(`You['’]ve (hit your usage|reached your spend) limit`), codexProgram},
	{"codex", Quota, start(`Quota exceeded\. Check your plan and billing details`), codexProgram},
	{"codex", Quota, start(`Your workspace is out of credits|You hit your spend cap`), codexProgram},
	{"codex", Quota, start(`Your API [a-z ]+ has reached its spend limit\.`), codexProgram},
	{"codex", RateLimit, start(`exceeded retry limit, last status: 429\b`), codexIssue},
	{"codex", Outage, start(`(exceeded retry limit, last status:|unexpected status) 5\d\d\b`), codexProgram},
	{"codex", Outage, start(`Selected model is at capacity|We['’]re currently experiencing high demand`), codexProgram},
	{"codex", Outage, start(`stream disconnected before completion: ` +
		`(stream closed before response\.completed|idle timeout waiting for )`), codexProgram},
	{"codex", Context, start(`Codex ran out of room in the model['’]s context window`), codexProgram},
	{"codex", Auth, start(`(exceeded retry limit, last status:|unexpected status) 401\b`), codexProgram},
	{"codex", Auth, start(`Not logged in|Your access token could not be refreshed`), codexProgram},
	{"codex", Cancelled, start(`interrupted \(Ctrl-C\)`), codexProgram},
}

func start(text string) *regexp.Regexp { return regexp.MustCompile(`^(?:` + text + `)`) }

// causeOf is the cause that a tool names with this text, or empty if the text is not known.
func causeOf(tool, text string) Cause {
	for _, known := range knownTexts {
		if known.tool == tool && known.start.MatchString(text) {
			return known.cause
		}
	}
	return ""
}
