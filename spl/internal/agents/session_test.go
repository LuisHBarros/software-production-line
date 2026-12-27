package agents_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

// tooLong is when a test gives up.
const tooLong = 20 * time.Second

const (
	claudeText = "The test is committed.\nIt fails as it should.\n"
	allUnknown = `"model":null,"tokens_in":null,"tokens_out":null,"cost_usd":null,"cost_source":null}`
)

func recorded(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// played is what a session printed and left.
type played struct {
	stdout, stderr string
	code           int
	line           string // without the task, the stage and the tool
	arguments      string // of the agent, one on each line
}

// agent is a program that writes its arguments down and then runs this Bash, where $T is a directory.
func agent(t *testing.T, script string) (program, directory string) {
	t.Helper()
	directory = t.TempDir()
	program = filepath.Join(directory, "agent")
	text := "#!/usr/bin/env bash\nT='" + directory + "'\nprintf '%s\\n' \"$@\" >\"$T/arguments\"\n" + script + "\n"
	// Linux starts no file that is open for writing, also not in a child of another test that is just starting.
	syscall.ForkLock.RLock()
	err := os.WriteFile(program, []byte(text), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	return program, directory
}

// prints is Bash that prints this text.
func prints(t *testing.T, text string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return "cat '" + file + "'\n"
}

func create(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func text(t *testing.T, path string) string {
	t.Helper()
	found, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(found)
}

// play runs a session of a tool that is this Bash.
func play(t *testing.T, tool, script string, args ...string) played {
	t.Helper()
	program, directory := agent(t, script)
	out, problems := filepath.Join(directory, "out"), filepath.Join(directory, "problems")
	session := agents.Session{Tool: tool, Command: append([]string{program}, args...), Task: "T01", Stage: "2-test",
		File: filepath.Join(directory, "usage"), Stdin: os.Stdin, Stdout: create(t, out), Stderr: create(t, problems)}
	end, err := session.Run()
	if err != nil {
		t.Fatal(err)
	}
	line, whole := strings.CutSuffix(text(t, session.File), "\n")
	line, ours := strings.CutPrefix(line, `{"task":"T01","stage":"2-test","tool":"`+tool+`",`)
	if !whole || !ours || strings.Contains(line, "\n") {
		t.Errorf("the line is %q", line)
	}
	return played{text(t, out), text(t, problems), end.Code, line, text(t, filepath.Join(directory, "arguments"))}
}

// playCase is play for the cases of a table, which name only what is not usual.
func playCase(t *testing.T, tool, script string, args []string) played {
	t.Helper()
	if tool == "" {
		tool = "claude"
	}
	if args == nil {
		args = map[string][]string{"claude": {"-p"}, "codex": {"exec", "-"}}[tool]
	}
	return play(t, tool, script, args...)
}

func same(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
	}
}

// A person sees what the text format of the agent shows, and the agent gets one more option for that.
func TestClaudeSaysItsTokensAndCost(t *testing.T) {
	got := play(t, "claude", prints(t, recorded(t, "claude.jsonl"))+"echo problem >&2", "-p", "--model", "opus")

	same(t, "stdout", got.stdout, claudeText)
	same(t, "stderr", got.stderr, "problem\n")
	same(t, "the arguments", got.arguments, "--output-format\nstream-json\n--verbose\n-p\n--model\nopus\n")
	same(t, "the line", got.line, `"model":"claude-opus-5","tokens_in":35009,"tokens_out":850,`+
		`"cost_usd":0.12345678949999999,"cost_source":"estimated"}`)
}

func TestCodexSaysItsTokens(t *testing.T) {
	got := play(t, "codex", prints(t, recorded(t, "codex.jsonl")), "exec", "--sandbox", "workspace-write", "-")

	same(t, "stdout", got.stdout, "Repo contains docs, sdk, and examples directories.\n")
	for _, shown := range []string{"bash -lc ls\n", "docs\nsdk\n", "update docs/a.md\n", "Repo contains docs"} {
		if strings.Count(got.stderr, shown) != 1 {
			t.Errorf("%q is not once in the progress\n%s", shown, got.stderr)
		}
	}
	same(t, "the arguments", got.arguments, "exec\n--json\n--sandbox\nworkspace-write\n-\n")
	same(t, "the line", got.line, `"model":null,"tokens_in":24763,"tokens_out":122,"cost_usd":null,"cost_source":null}`)
}

const (
	start = `{"type":"system","subtype":"init","model":"m"}` + "\n"
	step  = `{"type":"assistant","message":{"content":[]},"parent_tool_use_id":null}` + "\n"
	turn  = `{"type":"turn.completed","usage":{"input_tokens":9,"cached_input_tokens":4,"output_tokens":2,"reasoning_output_tokens":1}}` + "\n"
)

// result is the last message of Claude Code, where {…} are the fields that matter for a case.
func result(fields string) string {
	return `{"type":"result","subtype":"success","is_error":false,"result":"ok",` + fields + "}\n"
}

func model(name, cost, basis string) string {
	return `"` + name + `":{"inputTokens":1,"outputTokens":2,"cacheReadInputTokens":3,"cacheCreationInputTokens":4,` +
		`"costUSD":` + cost + basis + `}`
}

func TestWhatIsNotSureIsUnknown(t *testing.T) {
	const (
		onlyModel = `"model":"m","tokens_in":null,"tokens_out":null,"cost_usd":null,"cost_source":null}`
		noCost    = `"model":"m","tokens_in":8,"tokens_out":2,"cost_usd":null,"cost_source":null}`
		listed    = `,"costBasis":"list"`
	)
	models := func(entries ...string) string { return `"modelUsage":{` + strings.Join(entries, ",") + `}` }
	full := result(`"total_cost_usd":0.5,` + models(model("m", "0.5", listed)))
	known := func(cost string) string {
		return `"model":"m","tokens_in":8,"tokens_out":2,"cost_usd":` + cost + `,"cost_source":"estimated"}`
	}
	zero := `"total_cost_usd":0,"modelUsage":{}`
	for name, test := range map[string]struct {
		tool, prints, then string
		args               []string
		want               string
	}{
		"claude, everything":                     {prints: start + full, want: known("0.5")},
		"claude, nothing":                        {want: allUnknown},
		"claude, words":                          {prints: "Invalid API key\n", then: "exit 1", want: allUnknown},
		"claude, no result":                      {prints: start + step, want: onlyModel},
		"claude, a part of the result":           {prints: start + full[:len(full)-9], want: onlyModel},
		"claude, a result without figures":       {prints: start + result(`"num_turns":1`), want: onlyModel},
		"claude, null as figures":                {prints: start + result(`"total_cost_usd":null,"modelUsage":null`), want: onlyModel},
		"claude, a cost that is a text":          {prints: start + result(`"total_cost_usd":"0.5",`+models(model("m", "0.5", listed))), want: noCost},
		"claude, a negative cost":                {prints: start + result(`"total_cost_usd":-0.5,`+models(model("m", "0.5", listed))), want: noCost},
		"claude, tokens without the cache":       {prints: start + result(`"total_cost_usd":0.5,"modelUsage":{"m":{"inputTokens":1,"outputTokens":2}}`), want: `"model":"m","tokens_in":null,"tokens_out":2,"cost_usd":0.5,"cost_source":"estimated"}`},
		"claude, negative tokens":                {prints: start + result(`"total_cost_usd":0.5,"modelUsage":{"m":{"inputTokens":-1,"outputTokens":-2,"cacheReadInputTokens":3,"cacheCreationInputTokens":4}}`), want: `"model":"m","tokens_in":null,"tokens_out":null,"cost_usd":0.5,"cost_source":"estimated"}`},
		"claude, a known zero":                   {prints: start + result(`"total_cost_usd":0,`+models(model("m", "0", `,"costBasis":"managed"`))), want: known("0")},
		"claude, a zero without a price":         {prints: start + result(`"total_cost_usd":0,`+models(model("m", "0", ""))), want: noCost},
		"claude, a model without a price":        {prints: start + result(`"total_cost_usd":0.5,`+models(model("m", "0.5", listed), model("x", "0", `,"costBasis":"unknown"`))), want: `"model":"m","tokens_in":16,"tokens_out":4,"cost_usd":null,"cost_source":null}`},
		"claude, a crash with zeros":             {prints: start + `{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["crash"],` + zero + "}\n", then: "exit 1", want: onlyModel},
		"claude, a failed sign-in":               {prints: start + `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in",` + zero + "}\n", then: "exit 1", want: onlyModel},
		"claude, zeros and then a bad exit code": {prints: start + result(zero), then: "exit 3", want: onlyModel},
		"claude, a failure with its cost":        {prints: start + strings.Replace(full, `"success"`, `"error_max_turns"`, 1), then: "exit 1", want: known("0.5")},
		"claude, two turns with a running total": {prints: start + result(`"total_cost_usd":0.2,`+models(model("m", "0.2", listed))) + step + full, want: known("0.5")},
		"claude, killed in the second turn":      {prints: start + full + step, want: onlyModel},
		"claude, killed after a result":          {prints: start + full, then: "kill -9 $$", want: onlyModel},
		"claude, stopped after a result":         {prints: start + full, then: "exit 143", want: onlyModel},
		"claude, an earlier session goes on":     {prints: start + full, args: []string{"-p", "--resume", "x"}, want: onlyModel},
		"claude, the last session goes on":       {prints: start + full, args: []string{"-p", "-c"}, want: onlyModel},
		"claude, two models as the main one":     {prints: start + strings.Replace(start, `"m"`, `"n"`, 1) + full, want: strings.Replace(known("0.5"), `"m"`, "null", 1)},
		"codex, everything":                      {tool: "codex", prints: turn, want: `"model":null,"tokens_in":9,"tokens_out":2,"cost_usd":null,"cost_source":null}`},
		"codex, nothing":                         {tool: "codex", want: allUnknown},
		"codex, a turn without usage":            {tool: "codex", prints: `{"type":"turn.completed"}` + "\n", want: allUnknown},
		"codex, zeros":                           {tool: "codex", prints: strings.NewReplacer(":9", ":0", ":4", ":0", ":2", ":0", ":1}", ":0}").Replace(turn), want: allUnknown},
		"codex, a failed turn":                   {tool: "codex", prints: `{"type":"turn.failed","error":{"message":"no"}}` + "\n", then: "exit 1", want: allUnknown},
		"codex, two turns":                       {tool: "codex", prints: turn + turn, want: allUnknown},
		"codex, killed":                          {tool: "codex", prints: turn, then: "kill -9 $$", want: allUnknown},
		"codex, an earlier session goes on":      {tool: "codex", prints: turn, args: []string{"exec", "resume", "--last"}, want: allUnknown},
		"codex, with another agent":              {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"collab_tool_call","tool":"spawn_agent"}}` + "\n" + turn, want: allUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := playCase(t, test.tool, prints(t, test.prints)+test.then, test.args)
			same(t, "the line", got.line, test.want)
		})
	}
}

func hasAll(t *testing.T, text string, parts []string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q is not in\n%s", part, text)
		}
	}
}

// What a session prints is what a person has to read, whatever it is.
func TestTheOutputStaysReadable(t *testing.T) {
	for name, test := range map[string]struct {
		tool, prints, stdout string
		stderr               []string // parts of it
		args                 []string
	}{
		"words":                       {prints: "one\n\ntwo\r\nno end", stdout: "one\n\ntwo\r\nno end"},
		"words of codex":              {tool: "codex", prints: "one\nno end", stdout: "one\nno end"},
		"JSON of something else":      {prints: `{"a":1}` + "\n[2]\n", stdout: `{"a":1}` + "\n[2]\n"},
		"bytes that are no text":      {prints: "a\xff\x00b\n", stdout: "a\xff\x00b\n"},
		"each turn":                   {prints: start + result(`"n":1`) + step + result(`"n":2`), stdout: "ok\nok\n"},
		"an empty result":             {prints: strings.Replace(result(`"n":1`), `"ok"`, `""`, 1), stdout: ""},
		"a problem":                   {prints: `{"type":"result","subtype":"error_max_turns","is_error":true,"errors":["Reached the limit"]}` + "\n", stdout: "Error: error_max_turns: Reached the limit\n"},
		"the format that they want":   {prints: start + step + result(`"n":1`), args: []string{"-p", "--output-format", "stream-json"}, stdout: start + step + result(`"n":1`)},
		"that format with an =":       {prints: result(`"n":1`), args: []string{"-p", "--output-format=json"}, stdout: result(`"n":1`)},
		"the JSON that they want":     {tool: "codex", prints: turn, args: []string{"exec", "--json", "-"}, stdout: turn},
		"a command that fails":        {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"make","aggregated_output":"no rule","exit_code":2,"status":"failed"}}` + "\n", stderr: []string{"make\nno rule\n", "exit code 2\n"}},
		"a command that they refuse":  {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"rm x","aggregated_output":"","exit_code":null,"status":"declined"}}` + "\n", stderr: []string{"rm x\n", "declined\n"}},
		"a command without a code":    {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"rm x","aggregated_output":"","exit_code":null,"status":"failed"}}` + "\n", stderr: []string{"rm x\n", "failed\n"}},
		"a change that fails":         {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"file_change","changes":[{"path":"a.go","kind":"update"}],"status":"failed"}}` + "\n", stderr: []string{"file changes failed\nupdate a.go\n"}},
		"a tool that fails":           {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"mcp_tool_call","server":"s","tool":"t","arguments":{},"result":null,"error":{"message":"server died"},"status":"failed"}}` + "\n", stderr: []string{"tool s.t failed: server died\n"}},
		"a tool that works":           {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"mcp_tool_call","server":"s","tool":"t","arguments":{},"result":{},"error":null,"status":"completed"}}` + "\n", stderr: []string{"tool s.t\n"}},
		"a turn that fails":           {tool: "codex", prints: `{"type":"turn.failed","error":{"message":"no credits"}}` + "\n", stderr: []string{"no credits\n"}},
		"an item that nobody expects": {tool: "codex", prints: `{"type":"item.completed","item":{"id":"1","type":"new_thing","secret":"hunter2"}}` + "\n", stderr: []string{"new_thing\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := playCase(t, test.tool, prints(t, test.prints), test.args)
			same(t, "stdout", got.stdout, test.stdout)
			hasAll(t, got.stderr, test.stderr)
			if strings.Contains(got.stdout+got.stderr, "hunter2") || len(test.stderr) == 0 && got.stderr != "" {
				t.Errorf("stderr is\n%s", got.stderr)
			}
		})
	}
}

// The loop decides by the exit code, so it is the one of the agent, as a shell shows it.
func TestTheExitCodeIsTheOneOfTheAgent(t *testing.T) {
	for script, want := range map[string]int{"exit 0": 0, "exit 7": 7, "kill -9 $$": 137, "kill -TERM $$": 143} {
		for _, tool := range []string{"claude", "codex"} {
			if got := play(t, tool, script, "exec"); got.code != want {
				t.Errorf("%s with %s: the exit code is %d, want %d", tool, script, got.code, want)
			}
		}
	}
}

func TestAnAgentThatCannotStart(t *testing.T) {
	directory := t.TempDir()
	script := filepath.Join(directory, "script")
	if err := os.WriteFile(script, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for program, want := range map[string]int{filepath.Join(directory, "none"): 127, script: 126} {
		problems := filepath.Join(directory, "problems")
		session := agents.Session{Tool: "claude", Command: []string{program, "-p"}, File: filepath.Join(directory, "usage"),
			Stdin: os.Stdin, Stdout: os.Stdout, Stderr: create(t, problems)}
		end, err := session.Run()
		if err != nil || end.Code != want || !strings.Contains(text(t, problems), program) {
			t.Errorf("%s: %d, %v, want %d. stderr is %q", program, end.Code, err, want, text(t, problems))
		}
	}
	same(t, "the lines", text(t, filepath.Join(directory, "usage")),
		strings.Repeat(`{"task":null,"stage":null,"tool":"claude",`+allUnknown+"\n", 2))
}

// Without spl the adapter starts the agent with exec of Bash, which also takes one from a relative entry in PATH,
// and a script that does not say what runs it.
func TestAnAgentStartsAsWithBash(t *testing.T) {
	const first = "#!/usr/bin/env bash\n"
	for name, test := range map[string]struct{ entry, first, script, stdout string }{
		"from a relative entry":      {"../bin", first, `echo "$*"`, "a b *\n"},
		"from the current directory": {".", first, `echo "$*"`, "a b *\n"},
		"from an empty entry":        {"", first, `echo "$*"`, "a b *\n"},
		"without a first line":       {"/bin", "", `echo "$*" "${BASH_VERSION:+in Bash}"`, "a b * in Bash\n"},
		"without one, from here":     {".", "", `echo "$*"`, "a b *\n"},
	} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			for _, one := range []string{"bin", "project"} {
				if err := os.Mkdir(filepath.Join(directory, one), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(directory, "project"))
			if test.entry == "/bin" {
				test.entry = filepath.Join(directory, "bin")
			}
			if err := os.WriteFile(filepath.Join(test.entry, "spl-test-agent"), []byte(test.first+test.script+"\nexit 7\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", test.entry+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, problems := filepath.Join(directory, "out"), filepath.Join(directory, "problems")
			session := agents.Session{Tool: "claude", Command: []string{"spl-test-agent", "a b", "*", "--output-format=text"},
				File: filepath.Join(directory, "usage"), Stdin: os.Stdin, Stdout: create(t, out), Stderr: create(t, problems)}

			end, err := session.Run()

			if err != nil || end.Code != 7 {
				t.Errorf("it ends with %v, %v, want the exit code 7", end, err)
			}
			same(t, "stdout", text(t, out), strings.Replace(test.stdout, "*", "* --output-format=text", 1))
			same(t, "stderr", text(t, problems), "")
		})
	}
}

func TestAnUnknownToolIsAnError(t *testing.T) {
	if end, err := (agents.Session{Tool: "other", Command: []string{"/bin/true"}}).Run(); err == nil {
		t.Errorf("no error, and it ended with %v", end)
	}
}

// What a session starts could write lines too, so it does not learn where.
func TestTheAgentDoesNotLearnOfTheFile(t *testing.T) {
	// The test itself can run in a session of the loop, which has more of them.
	for _, entry := range os.Environ() {
		if name, value, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "PL_") {
			t.Setenv(name, value) // restores it after the test
			os.Unsetenv(name)
		}
	}
	t.Setenv(agents.FileVariable, "/file")
	t.Setenv(agents.ReaderVariable, "/reader")
	t.Setenv("PL_SESSION_FILE", "/events")
	t.Setenv("PL_TASK", "T01")
	got := play(t, "claude", "env | grep ^PL_", "-p")
	same(t, "its variables", got.stdout, "PL_TASK=T01\n")
}

// The file can be gone if the loop was killed. Then nobody wants the line, and it is no problem.
func TestAFileThatIsGone(t *testing.T) {
	program, directory := agent(t, "exit 4")
	problems, gone := filepath.Join(directory, "problems"), filepath.Join(directory, "gone")
	session := agents.Session{Tool: "claude", Command: []string{program, "-p"}, File: filepath.Join(gone, "usage"),
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: create(t, problems)}
	end, err := session.Run()
	if err != nil || end.Code != 4 || text(t, problems) != "" {
		t.Errorf("%d, %v, want 4. stderr is %q", end.Code, err, text(t, problems))
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("the directory is there again")
	}
}

// A submodule has the name that the cloned repository gives it, and the usage file is in its Git directory.
func TestASessionSaysNothingThatATerminalObeys(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "red\x1b[31m\u202e")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	shown := strings.TrimSuffix(directory, "\x1b[31m\u202e") + "?[31m?"
	none := filepath.Join(directory, "none")
	for name, test := range map[string]struct{ program, file, want string }{
		"the usage file is a directory": {"/bin/true", directory,
			"spl: warning: the tokens and the cost of this session are unknown: open " + shown + ": is a directory\n"},
		"the agent is not there": {none, filepath.Join(directory, "usage"),
			"spl: fork/exec " + shown + "/none: no such file or directory\n"},
	} {
		t.Run(name, func(t *testing.T) {
			problems := filepath.Join(t.TempDir(), "problems")
			session := agents.Session{Tool: "claude", Command: []string{test.program, "-p"}, File: test.file,
				Stdin: os.Stdin, Stdout: os.Stdout, Stderr: create(t, problems)}
			if _, err := session.Run(); err != nil {
				t.Fatal(err)
			}
			if got := text(t, problems); got != test.want {
				t.Errorf("stderr is %q, want %q", got, test.want)
			}
		})
	}
}

// ends fails if a session does not end.
func ends(t *testing.T, session agents.Session) int {
	t.Helper()
	done := make(chan int, 1)
	go func() {
		end, _ := session.Run()
		done <- end.Code
	}()
	select {
	case code := <-done:
		return code
	case <-time.After(tooLong):
		t.Fatal("the session does not end")
		return 0
	}
}

// Something that the agent left behind keeps its output open.
func TestASessionEndsWithItsAgent(t *testing.T) {
	program, directory := agent(t, "sleep 60 & echo $! >\"$T/left\"\n"+prints(t, recorded(t, "claude.jsonl")))
	out := filepath.Join(directory, "out")
	ends(t, agents.Session{Tool: "claude", Command: []string{program, "-p"}, File: filepath.Join(directory, "usage"),
		Stdin: os.Stdin, Stdout: create(t, out), Stderr: os.Stderr})
	same(t, "stdout", text(t, out), claudeText)
	var left int
	for _, digit := range strings.TrimSpace(text(t, filepath.Join(directory, "left"))) {
		left = left*10 + int(digit-'0')
	}
	if left > 1 {
		syscall.Kill(left, syscall.SIGKILL)
	}
}

// Nobody reads the output any more: the agent sees that, as it would without this.
func TestAnOutputThatIsClosed(t *testing.T) {
	program, directory := agent(t, "trap 'echo refused >\"$T/refused\"; exit 9' PIPE\n"+
		"for i in {1..100000}; do echo words || { echo refused >\"$T/refused\"; exit 9; }; done 2>/dev/null")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	ends(t, agents.Session{Tool: "claude", Command: []string{program, "-p"}, File: filepath.Join(directory, "usage"),
		Stdin: os.Stdin, Stdout: writer, Stderr: os.Stderr})
	same(t, "the agent", text(t, filepath.Join(directory, "refused")), "refused\n")
}

// The agent waits for the test, which waits for what the agent printed.
func TestTheOutputComesAtOnce(t *testing.T) {
	program, directory := agent(t, `echo '{"type":"item.completed","item":{"id":"1","type":"agent_message","text":"first"}}'
for i in {1..200}; do [[ ! -e "$T/seen" ]] || exit 0; sleep 0.1; done; exit 5`)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	go func() {
		var all []byte
		buffer := make([]byte, 1024)
		for {
			n, err := reader.Read(buffer)
			all = append(all, buffer[:n]...)
			if bytes.Contains(all, []byte("first")) {
				os.WriteFile(filepath.Join(directory, "seen"), nil, 0o600)
				io.Copy(io.Discard, reader)
				return
			}
			if err != nil {
				return
			}
		}
	}()
	code := ends(t, agents.Session{Tool: "codex", Command: []string{program, "exec"}, File: filepath.Join(directory, "usage"),
		Stdin: os.Stdin, Stdout: create(t, filepath.Join(directory, "out")), Stderr: writer})
	writer.Close()
	if code != 0 {
		t.Error("the progress came only at the end")
	}
}

// Images make lines of many megabytes. They are not kept, and the result after them counts.
func TestALongLineIsNoProblem(t *testing.T) {
	long := `head -c 20000000 /dev/zero | tr '\0' x; echo; printf '{"type":"user","data":"'; head -c 20000000 /dev/zero | tr '\0' x; echo '"}'` + "\n"
	got := play(t, "claude", long+prints(t, recorded(t, "claude.jsonl")), "-p")
	if !strings.HasSuffix(got.stdout, claudeText) || !strings.Contains(got.line, `"tokens_in":35009,`) {
		t.Errorf("the line is %s, and stdout has %d bytes", got.line, len(got.stdout))
	}
}
