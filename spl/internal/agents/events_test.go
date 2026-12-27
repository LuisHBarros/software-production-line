package agents_test

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

// eventsOf runs a session of a tool that is this Bash, and returns its events and what else it printed.
func eventsOf(t *testing.T, tool, script string, args ...string) (events string, printed played) {
	t.Helper()
	program, directory := agent(t, script)
	return eventsIn(t, directory, agents.Session{Tool: tool, Command: append([]string{program}, args...)})
}

// eventsIn runs a session with its files in this directory.
func eventsIn(t *testing.T, directory string, session agents.Session) (events string, printed played) {
	t.Helper()
	out, problems := filepath.Join(directory, "out"), filepath.Join(directory, "problems")
	session.File, session.Events = filepath.Join(directory, "usage"), filepath.Join(directory, "events")
	session.Stdin, session.Stdout, session.Stderr = os.Stdin, create(t, out), create(t, problems)
	end, err := session.Run()
	if err != nil {
		t.Fatal(err)
	}
	return text(t, session.Events), played{stdout: text(t, out), stderr: text(t, problems), code: end.Code, line: text(t, session.File)}
}

const (
	fine       = `{"v":1,"event":"ended","cause":"none"}` + "\n"
	noReason   = `{"v":1,"event":"ended","cause":"unknown"}` + "\n"
	cancelled  = `{"v":1,"event":"ended","cause":"cancelled"}` + "\n"
	claudeID   = "5b7f2c1e-0000-4000-8000-0000000000aa"
	claudeInit = `{"type":"system","subtype":"init","session_id":"` + claudeID + `","model":"m"}` + "\n"
	begun      = `{"v":1,"event":"started","session":"` + claudeID + `","model":"m"}` + "\n"
)

// output is the event of a text that needs no escapes.
func output(text string) string { return `{"v":1,"event":"output","text":"` + text + `"}` + "\n" }

// Each file has what a tool prints, and the one beside it the events of that. See testdata/README.md.
func TestTheEventsOfEachTool(t *testing.T) {
	files, err := filepath.Glob("testdata/events/*.jsonl")
	if err != nil || len(files) == 0 {
		t.Fatalf("there are no files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".jsonl")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := recorded(t, "events/"+name+".events")
			code := "exit 1"
			if strings.HasSuffix(want, fine) {
				code = "exit 0"
			}
			tool, _, _ := strings.Cut(name, "-")
			args := map[string][]string{"claude": {"-p"}, "codex": {"exec", "-"}}[tool]

			got, _ := eventsOf(t, tool, prints(t, recorded(t, "events/"+name+".jsonl"))+code, args...)

			same(t, "the events", got, want)
		})
	}
}

// The tokens are those of the usage line, where the documented samples have some.
func TestTheEventsHaveTheTokens(t *testing.T) {
	got, _ := eventsOf(t, "claude", prints(t, recorded(t, "claude.jsonl")), "-p")
	same(t, "the events of claude", got, strings.Replace(begun, `"m"`, `"claude-opus-5"`, 1)+
		output("I write the test first.")+
		`{"v":1,"event":"tool","name":"Bash","state":"started"}`+"\n"+`{"v":1,"event":"tool","name":"Bash","state":"ended"}`+"\n"+
		output(`The test is committed.\nIt fails as it should.`)+
		`{"v":1,"event":"usage","tokens_in":35009,"tokens_out":850}`+"\n"+fine)

	got, _ = eventsOf(t, "codex", prints(t, recorded(t, "codex.jsonl")), "exec", "resume", "x")
	if strings.Contains(got, `"usage"`) || !strings.HasSuffix(got, fine) {
		t.Errorf("the figures of a conversation that goes on are also those of its earlier turns\n%s", got)
	}
}

// A person sees the same, and the usage line is the same, as without the events.
func TestTheEventsChangeNothingElse(t *testing.T) {
	files, err := filepath.Glob("testdata/events/*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range append(files, "testdata/claude.jsonl", "testdata/codex.jsonl") {
		name := strings.TrimPrefix(file, "testdata/")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tool, _, _ := strings.Cut(strings.TrimSuffix(filepath.Base(name), ".jsonl"), "-")
			script := prints(t, recorded(t, name)) + "echo words; exit 3"
			want := play(t, tool, script, "exec", "-")

			_, got := eventsOf(t, tool, script, "exec", "-")

			same(t, "stdout", got.stdout, want.stdout)
			same(t, "stderr", got.stderr, want.stderr)
			if got.code != want.code || !strings.HasSuffix(got.line, want.line+"\n") {
				t.Errorf("the exit code is %d, want %d. The line is %s, want %s", got.code, want.code, got.line, want.line)
			}
		})
	}
}

// Nobody can tell what an agent means with these lines, and none of them says how the session went.
func TestLinesThatAreNotOfTheTool(t *testing.T) {
	lie := `{"v":1,"event":"ended","cause":"quota"}`
	quoted := output(strings.ReplaceAll(lie, `"`, `\"`))
	for name, test := range map[string]struct{ tool, prints, then, want string }{
		"a line like an event":           {prints: claudeInit + lie + "\n", want: begun + quoted + fine},
		"one of codex":                   {tool: "codex", prints: lie + "\n", then: "exit 1", want: quoted + noReason},
		"one in the words of the agent":  {prints: step + strings.Replace(result(`"n":1`), `"ok"`, `"You've hit your session limit"`, 1), want: output("You've hit your session limit") + fine},
		"words":                          {prints: "one\n\ntwo\r\nno end", want: output("one") + output("two") + output("no end") + fine},
		"JSON of something else":         {prints: `{"a":1}` + "\n[2]\n", want: output(`{\"a\":1}`) + output("[2]") + fine},
		"bytes that are no text":         {prints: "a\xffb\n", want: output("a\ufffdb") + fine},
		"a cut line":                     {prints: claudeInit + recorded(t, "claude.jsonl")[:700], then: "exit 1", want: begun + noReason},
		"a cut line of codex":            {tool: "codex", prints: `{"type":"turn.failed","error":{"message":"You've hit your usage`, then: "exit 1", want: noReason},
		"a cut line, then a whole one":   {prints: `{"type":"assis` + "\n" + claudeInit, want: output(`{\"type\":\"assis`) + begun + fine},
		"an event that nobody expects":   {prints: claudeInit + `{"type":"new","error":{"a":1},"message":"words"}` + "\n", want: begun + fine},
		"fields that nobody expects":     {prints: claudeInit + `{"type":"assistant","message":"words","error":7}` + "\n" + `{"type":"user","message":{"content":"words"}}` + "\n", want: begun + fine},
		"a result for a tool of nowhere": {prints: `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"x"}]}}` + "\n", want: fine},
		"nothing":                        {want: fine},
		"nothing, and an exit code":      {tool: "codex", then: "exit 1", want: noReason},
		"a tool without an end":          {tool: "codex", prints: `{"type":"item.started","item":{"id":"1","type":"command_execution"}}` + "\n", then: "kill -9 $$", want: `{"v":1,"event":"tool","name":"command_execution","state":"started"}` + "\n" + noReason},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if test.tool == "" {
				test.tool = "claude"
			}
			got, _ := eventsOf(t, test.tool, prints(t, test.prints)+test.then, "exec", "-")
			same(t, "the events", got, test.want)
		})
	}
}

// What a tool says about a failure comes from the documentation, and the table in causes.go names each source.
func TestTheCauseOfAFailure(t *testing.T) {
	const context = "context"
	for _, test := range []struct{ tool, text, cause string }{
		{"claude", "You've hit your weekly limit · resets Mon 12:00am", "quota"},
		{"claude", "You've hit your org's monthly spend limit · visit https://claude.ai/admin-settings/usage to raise it", "quota"},
		{"claude", "Credit balance too low · Add funds: https://platform.claude.com/settings/billing", "quota"},
		{"claude", "spend limit reached · resets Dec 1", "quota"},
		{"claude", "This request exceeds your group's budget. Ask your organization's admins to raise it", "quota"},
		{"claude", "API Error: Request rejected (429) · this may be a temporary capacity issue.", "rate_limit"},
		{"claude", "API Error: 502 Bad Gateway", "outage"},
		{"claude", "API Error: No response from API (waited 3m, then 10m on the retry).", "outage"},
		{"claude", "Request timed out", "outage"},
		{"claude", "Connection dropped (ECONNRESET)", "outage"},
		{"claude", "Prompt is too long · compacted", context},
		{"claude", "Input is too long for requested model.", context},
		{"claude", "capability_rejected: prompt_too_long", context},
		{"claude", "Invalid API key · Fix external API key", "auth"},
		{"claude", "Login expired · Please run /login", "auth"},
		{"claude", "API Error: 400 You've hit your head", "unknown"},
		{"claude", "The docs say: Prompt is too long", "unknown"},
		{"claude", "500 tests failed", "unknown"},
		{"codex", "You've hit your usage limit.", "quota"},
		{"codex", "Quota exceeded. Check your plan and billing details.", "quota"},
		{"codex", "Your workspace is out of credits. Add credits to continue.", "quota"},
		{"codex", "You hit your spend cap set in your workspace. Increase your spend cap to continue.", "quota"},
		{"codex", "You've reached your spend limit. Contact your administrator for more access.", "quota"},
		{"codex", "Your API project has reached its spend limit.", "quota"},
		{"codex", "exceeded retry limit, last status: 503 Service Unavailable", "outage"},
		{"codex", "exceeded retry limit, last status: 401 Unauthorized", "auth"},
		{"codex", "Selected model is at capacity. Please try a different model.", "outage"},
		{"codex", "We’re currently experiencing high demand, which may cause temporary errors.", "outage"},
		{"codex", "unexpected status 500 Internal Server Error: oops", "outage"},
		{"codex", "stream disconnected before completion: idle timeout waiting for SSE", "outage"},
		{"codex", "Your access token could not be refreshed because your refresh token has expired. Please log out and sign in again.", "auth"},
		{"codex", "interrupted (Ctrl-C). Something went wrong? Hit `/feedback` to report the issue.", "cancelled"},
		{"codex", "stream disconnected before completion: Incomplete response returned, reason: content_filter", "unknown"},
		{"codex", "unexpected status 403 Forbidden: You've hit your usage limit", "unknown"},
		{"codex", "unexpected status 400 Bad Request: 500", "unknown"},
		// Each tool has its own texts.
		{"codex", "Prompt is too long", "unknown"},
	} {
		t.Run(test.tool+" "+test.text, func(t *testing.T) {
			t.Parallel()
			line := `{"type":"turn.failed","error":{"message":"` + test.text + `"}}`
			if test.tool == "claude" {
				line = `{"type":"result","subtype":"success","is_error":true,"result":"` + test.text + `"}`
			}
			got, _ := eventsOf(t, test.tool, prints(t, line+"\n")+"exit 1", "exec", "-")
			same(t, "the events", got, `{"v":1,"event":"ended","cause":"`+test.cause+`","text":"`+test.text+`"}`+"\n")
		})
	}
}

// Without a known text the fields of Claude Code decide, and one that is not documented decides nothing.
func TestTheFieldsOfAFailure(t *testing.T) {
	failed := func(fields string) string {
		return `{"type":"result","subtype":"success","is_error":true,"result":"no",` + fields + "}\n"
	}
	said := func(category string) string {
		return `{"type":"assistant","error":"` + category + `","message":{"content":[{"type":"text","text":"no"}]}}` + "\n"
	}
	limits := func(fields string) string { return `{"type":"rate_limit_event","rate_limit_info":{` + fields + "}}\n" }
	refused := limits(`"status":"rejected"`)
	inside := `{"type":"assistant","parent_tool_use_id":"x","error":"authentication_failed","message":{"content":[]}}` + "\n"
	for name, test := range map[string]struct{ prints, cause string }{
		"a sign-in":               {said("authentication_failed") + failed(`"n":1`), "auth"},
		"an organization":         {said("oauth_org_not_allowed") + failed(`"n":1`), "auth"},
		"an account":              {said("account_on_hold") + failed(`"n":1`), "auth"},
		"credentials of a cloud":  {said("cloud_credential_error") + failed(`"n":1`), "auth"},
		"the balance":             {said("billing_error") + failed(`"n":1`), "quota"},
		"a throttle":              {said("rate_limit") + failed(`"api_error_status":429`), "rate_limit"},
		"too much load":           {said("overloaded") + failed(`"n":1`), "outage"},
		"the server":              {said("server_error") + failed(`"api_error_status":529`), "outage"},
		"a wrong request":         {said("invalid_request") + failed(`"api_error_status":400`), "unknown"},
		"a model":                 {said("model_not_found") + failed(`"api_error_status":404`), "unknown"},
		"a category of tomorrow":  {said("new_error") + failed(`"n":1`), "unknown"},
		"only the status 401":     {failed(`"api_error_status":401`), "auth"},
		"only the status 429":     {failed(`"api_error_status":429`), "rate_limit"},
		"only the status 503":     {failed(`"api_error_status":503`), "outage"},
		"only the status 403":     {failed(`"api_error_status":403`), "unknown"},
		"only the reason":         {failed(`"terminal_reason":"prompt_too_long"`), "context"},
		"a reason without a word": {failed(`"terminal_reason":"blocking_limit"`), "unknown"},
		"no result":               {said("server_error"), "outage"},
		"a subagent":              {inside + failed(`"n":1`), "unknown"},
		"an earlier failure":      {said("server_error") + step + failed(`"n":1`), "unknown"},
		"a plan that is used up":  {refused + failed(`"api_error_status":429`), "quota"},
		"extra usage":             {limits(`"status":"rejected","isUsingOverage":true`) + failed(`"api_error_status":429`), "rate_limit"},
		"a limit that is over":    {refused + limits(`"status":"allowed"`) + failed(`"api_error_status":429`), "rate_limit"},
		"only the subtype":        {`{"type":"result","subtype":"error_during_execution","is_error":false,"errors":["no"]}` + "\n", "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, code := range []string{"exit 1", "exit 0"} { // the agent says that it failed, whatever the code is
				got, _ := eventsOf(t, "claude", prints(t, test.prints)+code, "-p")
				same(t, "the events with "+code, got, `{"v":1,"event":"ended","cause":"`+test.cause+`","text":"no"}`+"\n")
			}
		})
	}
}

// A person who asks for a format of their own gets it. Then spl reads what it can.
func TestTheEventsOfAnotherFormat(t *testing.T) {
	whole := claudeInit + result(`"n":1`)
	got, printed := eventsOf(t, "claude", prints(t, whole), "-p", "--output-format=stream-json")
	same(t, "the events", got, begun+output("ok")+fine)
	same(t, "stdout", printed.stdout, whole)

	got, _ = eventsOf(t, "claude", "echo only words", "-p", "--output-format", "text")
	same(t, "the events of words", got, output("only words")+fine)
}

func TestASessionThatIsCancelled(t *testing.T) {
	quota := prints(t, `{"type":"turn.failed","error":{"message":"You've hit your usage limit."}}`+"\n")
	for name, test := range map[string]struct{ script, want string }{
		"a signal":                   {"kill -TERM $$", cancelled},
		"Ctrl+C":                     {"kill -INT $$", cancelled},
		"the exit code of a signal":  {"exit 143", cancelled},
		"killed, and nobody says it": {"kill -9 $$", noReason},
		"a failure on the way":       {quota + "exit 130", strings.Replace(cancelled, `"}`, `","text":"You've hit your usage limit."}`, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			got, _ := eventsOf(t, "codex", test.script, "exec", "-")
			same(t, "the events", got, test.want)
		})
	}
}

// The signal goes to spl, and the agent ends in its own way.
func TestAnAgentThatEndsItselfAfterASignal(t *testing.T) {
	turn := prints(t, turn)
	for name, test := range map[string]struct {
		script string
		cause  string
	}{
		"with an exit code of its own": {"exit 1", "cancelled"},
		"as if nothing happened":       {"exit 0", "cancelled"},
		"with its work done":           {turn + "exit 0", "none"},
	} {
		t.Run(name, func(t *testing.T) {
			program, directory := agent(t, "trap ': >\"$T/got\"' USR1 HUP\n: >\"$T/ready\"\n"+
				"for i in {1..200}; do [[ ! -e $T/got ]] || break; sleep 0.05; done\n"+test.script)
			go func() {
				for end := time.Now().Add(tooLong); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(filepath.Join(directory, "ready")); err == nil {
						syscall.Kill(os.Getpid(), syscall.SIGHUP)
						return
					}
				}
			}()
			got, _ := eventsIn(t, directory, agents.Session{Tool: "codex", Command: []string{program, "exec", "-"}})
			if !strings.HasSuffix(got, `{"v":1,"event":"ended","cause":"`+test.cause+`"}`+"\n") {
				t.Errorf("the events are\n%s\nwant the cause %s", got, test.cause)
			}
		})
	}
}

// Ctrl+C goes to spl and to the agent. The agent can have ended of it before spl hears of it.
func TestAnAgentThatEndsBeforeTheSignalComes(t *testing.T) {
	// A signal that comes after the session must not end the tests.
	late := make(chan os.Signal, 1)
	signal.Notify(late, syscall.SIGHUP)
	defer signal.Stop(late)
	const signals = `{ sleep 0.02; kill -HUP $PPID; } >"$T/none" 2>&1 &` + "\n"
	outage := prints(t, `{"type":"turn.failed","error":{"message":"unexpected status 503"}}`+"\n")
	for name, test := range map[string]struct{ script, want string }{
		"with a failure":         {outage + signals + "exit 1", strings.Replace(cancelled, `"}`, `","text":"unexpected status 503"}`, 1)},
		"as if nothing happened": {signals + "exit 0", cancelled},
		"with its work done":     {prints(t, turn) + signals + "exit 0", fine},
	} {
		t.Run(name, func(t *testing.T) {
			got, _ := eventsOf(t, "codex", test.script, "exec", "-")
			<-late
			if !strings.HasSuffix(got, test.want) {
				t.Errorf("the events are\n%s\nwant at the end\n%s", got, test.want)
			}
		})
	}
}

const (
	question = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"1","name":"AskUserQuestion","input":{"questions":[{"question":"Which?"}]}}]}}` + "\n"
	asking   = `{"v":1,"event":"tool","name":"AskUserQuestion","state":"started"}` + "\n"
)

// Nobody can answer a question of a session that failed, because the agent did not wait for that.
func TestAQuestionOfASessionThatFailed(t *testing.T) {
	got, _ := eventsOf(t, "claude", prints(t, question)+"exit 143", "-p")
	same(t, "the events", got, asking+cancelled)
}

// A hook can answer a question, and then nobody waits.
func TestAQuestionWithAnAnswer(t *testing.T) {
	answer := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1","content":"This one"}]}}` + "\n"
	got, _ := eventsOf(t, "claude", prints(t, question+answer+result(`"n":1`)), "-p")
	same(t, "the events", got, asking+strings.Replace(asking, `"state":"started"`, `"state":"ended"`, 1)+output("ok")+fine)
}

func TestTheEventsOfAnAgentThatCannotStart(t *testing.T) {
	directory := t.TempDir()
	none := filepath.Join(directory, "none")
	got, printed := eventsIn(t, directory, agents.Session{Tool: "claude", Command: []string{none, "-p"}})
	if printed.code != 127 || !strings.HasPrefix(got, `{"v":1,"event":"ended","cause":"unknown","text":"`) || !strings.Contains(got, none) {
		t.Errorf("the exit code is %d, and the events are\n%s", printed.code, got)
	}
}

// The agent waits for the test, which waits for what the agent did.
func TestTheEventsComeAtOnce(t *testing.T) {
	program, directory := agent(t, `echo '{"type":"item.completed","item":{"id":"1","type":"agent_message","text":"first"}}'
for i in {1..200}; do grep -qs first "$T/events" && exit 0; sleep 0.05; done; exit 5`)
	if _, printed := eventsIn(t, directory, agents.Session{Tool: "codex", Command: []string{program, "exec"}}); printed.code != 0 {
		t.Error("the events came only at the end")
	}
}

// Another session can have written there before. If the disk was full, its last line has no end.
func TestTheEventsAreAppended(t *testing.T) {
	for before, want := range map[string]string{
		"":                  "",
		"before\n":          "before\n",
		`{"v":1,"event":"o`: `{"v":1,"event":"o` + "\n",
	} {
		program, directory := agent(t, "echo words")
		if err := os.WriteFile(filepath.Join(directory, "events"), []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		got, _ := eventsIn(t, directory, agents.Session{Tool: "claude", Command: []string{program, "-p"}})
		same(t, "the events", got, want+output("words")+fine)
	}
}

func TestOnlyTheOwnerReadsTheEvents(t *testing.T) {
	program, directory := agent(t, "echo words")
	eventsIn(t, directory, agents.Session{Tool: "claude", Command: []string{program, "-p"}})
	info, err := os.Stat(filepath.Join(directory, "events"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the mode is %v, %v", info.Mode(), err)
	}
}

// The session goes on without its events, and says so once.
func TestAPlaceThatTakesNoEvents(t *testing.T) {
	const warning = "spl: warning: the events of this session are not complete: "
	for file, want := range map[string]string{
		"/":            warning + "open /: is a directory\n",
		"/dev/full":    warning + "write /dev/full: no space left on device\n",
		"/none/events": "", // the loop was killed, and nobody wants them any more
		"":             "",
	} {
		program, directory := agent(t, "echo one; echo two; exit 4")
		out, problems := filepath.Join(directory, "out"), filepath.Join(directory, "problems")
		end, err := agents.Session{Tool: "claude", Command: []string{program, "-p"}, Events: file,
			Stdin: os.Stdin, Stdout: create(t, out), Stderr: create(t, problems)}.Run()
		if err != nil || end.Code != 4 {
			t.Errorf("with %q it ends with %v, %v", file, end, err)
		}
		same(t, "stdout with "+file, text(t, out), "one\ntwo\n")
		same(t, "stderr with "+file, text(t, problems), want)
	}
}

// A reader does not have to keep a text of any length.
func TestAVeryLongText(t *testing.T) {
	const most = 1 << 20
	for name, script := range map[string]string{
		"words": `head -c 3000000 /dev/zero | tr '\0' x; echo`,
		"JSON":  `printf '{"type":"item.completed","item":{"type":"agent_message","text":"'; head -c 3000000 /dev/zero | tr '\0' x; echo '"}}'`,
	} {
		t.Run(name, func(t *testing.T) {
			got, _ := eventsOf(t, "codex", script, "exec", "-")
			same(t, "the events", got, output(strings.Repeat("x", most))+fine)
		})
	}
}

// All sessions of a loop write to the same file, and only the lines can say which one it was.
func TestEveryEventNamesItsSession(t *testing.T) {
	program, directory := agent(t, prints(t, recorded(t, "claude.jsonl")))
	got, _ := eventsIn(t, directory, agents.Session{Tool: "claude", Command: []string{program, "-p"}, Task: "T01", Stage: "2-test"})
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) < 5 {
		t.Errorf("there are only %d events", len(lines))
	}
	for _, line := range lines {
		if event, ok := agents.ReadEvent([]byte(line)); !ok || event.Task != "T01" || event.Stage != "2-test" {
			t.Errorf("this one does not: %s", line)
		}
	}
}
