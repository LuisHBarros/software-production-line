package main_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const runFile = ".production-line/RUN.md"

// contract is the line of an adapter that knows PL_DRY_RUN.
const contract = "# production-line-adapter: 2\n"

// shows is an adapter that prints what it gets. It takes no effort that is huge.
const shows = contract + `[[ ${PL_EFFORT:-} != huge ]] || { echo "unsupported: effort huge" >&2; exit 64; }
[[ -n ${PL_DRY_RUN:-} && -z ${PL_CAPABILITIES:-} && ! -s /dev/stdin ]] || exit 1
echo "$(basename "$0") $PL_STAGE ${PL_TASK:-none} model=$PL_MODEL effort=$PL_EFFORT in ${PWD##*/} with [$*]"
`

// withAdapters makes a framework that has these adapters. Each of them leaves a file behind when it runs, and
// started has their names.
func withAdapters(t *testing.T, adapters map[string]string) (directory string, started func() string) {
	t.Helper()
	directory = framework(t)
	traces := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "adapters"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, script := range adapters {
		text := "#!/usr/bin/env bash\ntouch '" + filepath.Join(traces, name) + "'\n" + script
		if err := os.WriteFile(filepath.Join(directory, "adapters", name+".sh"), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return directory, func() string {
		entries, err := os.ReadDir(traces)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, " ")
	}
}

// routed is the Go fixture with a committed RUN.md, and a person who has this default if it is not empty.
func routed(t *testing.T, rules, user string) string {
	t.Helper()
	project := testrepo.New(t, "go")
	write(t, project, runFile, "# Run\n\n## Routing\n\n"+rules)
	gitIn(t, project, "add", runFile)
	gitIn(t, project, "commit", "-qm", "routes")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if user != "" {
		if err := os.MkdirAll(filepath.Join(home, ".config", "spl"), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, home, ".config/spl/config.toml", user)
	}
	return project
}

func TestRoutePreview(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows, "two": shows, "claude": shows, "codex": shows,
		"old": "echo started\n"})
	project := routed(t, "- Risk Low: one, -, high; two, small, -; old, -, -\n- Stage 2-test: one, big, low\n"+
		"- Stage 4-review: two, -, medium\n- Planning: old, -, -\n", "")
	for name, test := range map[string]struct {
		args     []string
		variable string
		want     string
	}{
		"a task": {args: []string{"--stage", "2-test", "--task", "T01", tips}, want: `Session   2-test T01
Tool      one (risk Low)
Model     big (stage 2-test)
Effort    high (risk Low)
Fallback  two (risk Low), small (risk Low), the tool decides
          old (risk Low), the tool decides, the tool decides
Command   one.sh 2-test T01 model=big effort=high in project with []
`},
		"the feature first, and arguments": {args: []string{tips, "--task=FIX-001", "--stage=6-fix-execution", "--", "--fast", "a b"},
			want: `Session   6-fix-execution FIX-001
Tool      one (risk Low)
Model     the tool decides
Effort    high (risk Low)
Fallback  two (risk Low), small (risk Low), the tool decides
          old (risk Low), the tool decides, the tool decides
Command   one.sh 6-fix-execution FIX-001 model= effort=high in project with [--fast a b]
`},
		"--agent before the rules": {args: []string{"--stage", "2-test", "--task", "T01", "--agent", "codex", tips, "--", "-m", "x",
			"-c", "model_reasoning_effort=low"},
			want: `Session   2-test T01
Tool      codex (--agent)
Model     x (the arguments after --)
Effort    low (the arguments after --)
Fallback  none
Command   codex.sh 2-test T01 model= effort= in project with [-m x -c model_reasoning_effort=low]
`},
		"an adapter with a path": {args: []string{"--stage", "2-test", "--task", "T01", "--agent", "tools/mine.sh", tips},
			want: `Session   2-test T01
Tool      tools/mine.sh (--agent)
Model     the tool decides
Effort    the tool decides
Fallback  none
Command   mine.sh 2-test T01 model= effort= in project with []
`},
		"the variable where no rule applies": {args: []string{"--stage", "project-discovery"}, variable: "two",
			want: `Session   project-discovery
Tool      two ($PRODUCTION_LINE_AGENT)
Model     the tool decides
Effort    the tool decides
Fallback  none
Command   two.sh project-discovery none model= effort= in project with []
`},
		"nothing that says it": {args: []string{"--stage", "project-discovery"},
			want: `Session   project-discovery
Tool      claude (default)
Model     the tool decides
Effort    the tool decides
Fallback  none
Command   claude.sh project-discovery none model= effort= in project with []
`},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.MkdirAll(filepath.Join(project, "tools"), 0o755); err != nil {
				t.Fatal(err)
			}
			mine := filepath.Join(project, "tools", "mine.sh")
			if err := os.WriteFile(mine, []byte("#!/usr/bin/env bash\n"+shows), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PRODUCTION_LINE_AGENT", test.variable)
			// They are for another session, so this one does not get them.
			for _, variable := range []string{"PL_MODEL", "PL_EFFORT", "PL_TASK", "PL_STAGE", "PL_CAPABILITIES"} {
				t.Setenv(variable, "huge")
			}
			stdout, stderr, code := runIn(t, project, program, tools, append([]string{"route", "preview"}, test.args...)...)
			expect(t, "exit code", code, 0)
			expect(t, "stderr", stderr, "")
			expect(t, "stdout", stdout, test.want)
		})
	}
}

// As for the loop, an adapter is relative to where a person is, and the session runs in the root.
func TestRoutePreviewInADirectoryOfTheProject(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows})
	project := routed(t, "- Risk Low: one, -, -\n", "")
	below := filepath.Join(project, "tools")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(below, "mine.sh"), []byte("#!/usr/bin/env bash\n"+shows), 0o755); err != nil {
		t.Fatal(err)
	}
	for want, args := range map[string][]string{
		"\nCommand   one.sh 4-review none model= effort= in project with []\n":  nil,
		"\nCommand   mine.sh 4-review none model= effort= in project with []\n": {"--agent", "./mine.sh"},
	} {
		stdout, stderr, _ := runIn(t, below, program, tools, append([]string{"route", "preview", "--stage", "4-review", tips}, args...)...)
		if !strings.HasSuffix(stdout, want) {
			t.Errorf("%q: it prints\n%s%s\nwant at the end %s", args, stdout, stderr, want)
		}
	}
}

// The arguments of a person are for the tool that runs.
func TestRoutePreviewGivesTheArgumentsToTheFirstTool(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows,
		"two": contract + "[[ $# == 0 ]] || { echo \"unsupported: $1\" >&2; exit 64; }\necho two\n"})
	project := routed(t, "- Risk Low: one, -, -; two, -, -\n", "")
	stdout, stderr, _ := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review", tips, "--", "--fast")
	if !strings.HasSuffix(stdout, " with [--fast]\n") {
		t.Errorf("it prints\n%s%s", stdout, stderr)
	}
}

// Nobody can know if an older adapter would start the agent.
func TestRoutePreviewNeverStartsAnOlderAdapter(t *testing.T) {
	program := build(t)
	for name, script := range map[string]string{
		"no line":              "",
		"a later contract":     "# production-line-adapter: 21\n",
		"text around the line": "echo '# production-line-adapter: 2'\n # production-line-adapter: 2\n",
	} {
		t.Run(name, func(t *testing.T) {
			tools, started := withAdapters(t, map[string]string{"one": shows, "old": script})
			project := routed(t, "- Stage 2-test: old, -, -\n- Stage 3-build: old, big, -\n- Stage 4-review: old, -, low\n"+
				"- Stage 7-verification: one, big, low; old, -, low\n", "")
			preview := func(args ...string) (stdout, stderr string, code int) {
				return runIn(t, project, program, tools, append([]string{"route", "preview", tips, "--stage"}, args...)...)
			}
			stdout, stderr, code := preview("2-test", "--task", "T01")
			expect(t, "exit code", code, 0)
			expect(t, "stderr", stderr, "")
			expect(t, "stdout", stdout, `Session   2-test T01
Tool      old (stage 2-test)
Model     the tool decides
Effort    the tool decides
Fallback  none
Command   unknown: the adapter old cannot show it without starting the agent
`)
			for _, args := range [][]string{{"3-build", "--task", "T01"}, {"4-review"}, {"7-verification"}} {
				stdout, stderr, code := preview(args...)
				if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "spl: the adapter old takes no model or effort") {
					t.Errorf("%q: exit code %d, stdout %q, stderr %q", args, code, stdout, stderr)
				}
			}
			if strings.Contains(started(), "old") {
				t.Error("the old adapter was started")
			}
		})
	}
}

func TestRoutePreviewRefuses(t *testing.T) {
	program := build(t)
	tools, started := withAdapters(t, map[string]string{"one": shows, "two": shows,
		"broken": contract + "echo no luck >&2\nexit 3\n", "silent": contract, "says-nothing": contract + "exit 64\n",
		"route": shows})
	if err := os.WriteFile(filepath.Join(tools, "adapters", "plain.sh"), []byte("#!/bin/sh\n"+contract), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		rule string
		args []string
		want string
	}{
		"an unsupported effort": {rule: "one, big, huge",
			want: "the adapter one does not support effort huge. The route is one (stage 4-review), big (stage 4-review), huge (stage 4-review)"},
		"an unsupported effort of a fallback": {rule: "one, big, high; two, -, huge",
			want: "the adapter two does not support effort huge. The route is two (stage 4-review), the tool decides, huge (stage 4-review)"},
		"an unsupported option without its name": {rule: "says-nothing, -, high", want: "the adapter says-nothing does not support "},
		"a tool without an adapter":              {rule: "three, -, -", want: "there is no adapter three: "},
		"a fallback without an adapter":          {rule: "one, -, -; three, -, -", want: "there is no adapter three: "},
		"an adapter that cannot run":             {rule: "plain, -, -", want: "there is no adapter plain: "},
		"an adapter that fails":                  {rule: "broken, -, -", want: "the dry run of the adapter broken failed (exit status 3): no luck"},
		"an adapter that prints nothing":         {rule: "silent, -, -", want: "the dry run of the adapter silent printed no command"},
		"the adapter that asks for the route":    {rule: "route, -, -", want: "the tool route (stage 4-review) would start itself"},
		"the same as a fallback":                 {rule: "one, -, -; route, -, -", want: "the tool route (stage 4-review) would start itself"},
		"the same after --agent":                 {rule: "one, -, -", args: []string{"--agent", "route"}, want: "the tool route (--agent) would start itself"},
		"an unknown stage":                       {rule: "one, -, -", args: []string{"--stage", "4"}, want: "there is no stage 4: use "},
		"a stage that needs a task":              {rule: "one, -, -", args: []string{"--stage", "2-test"}, want: "2-test needs a task, such as T01"},
		"a fix that needs its task":              {rule: "one, -, -", args: []string{"--stage", "6-fix-execution"}, want: "6-fix-execution needs a task, such as FIX-001"},
		"a mistake in RUN.md":                    {rule: "one", want: runFile + ":5: Stage 4-review has a malformed route: "},
		"a feature that is not there":            {rule: "one, -, -", args: []string{"--stage", "4-review", "docs/tips"}, want: "there is no directory docs/tips"},
	} {
		t.Run(name, func(t *testing.T) {
			project := routed(t, "- Stage 4-review: "+test.rule+"\n", "")
			args := append([]string{"route", "preview"}, test.args...)
			if !strings.Contains(strings.Join(test.args, " "), "--stage") {
				args = append(args, "--stage", "4-review")
			}
			if !strings.Contains(strings.Join(test.args, " "), "docs/tips") {
				args = append(args, tips)
			}
			stdout, stderr, code := runIn(t, project, program, tools, args...)
			if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "spl: "+test.want) {
				t.Errorf("exit code %d, stdout %q, stderr %q, want 1, nothing and %q", code, stdout, stderr, test.want)
			}
		})
	}
	if strings.Contains(started(), "route") {
		t.Error("the adapter that asks for the route was started")
	}
}

func TestRoutePreviewRefusesOtherArguments(t *testing.T) {
	program := build(t)
	for _, args := range [][]string{nil, {"preview"}, {"show"}, {"preview", tips}, {"preview", "--stage", "4-review", tips, "more"},
		{"preview", "--stage", "4-review", "--stage", "2-test"}, {"preview", "--stage", "4-review", "--fast"},
		{"preview", "--stage", "4-review", "--agent", "", tips}, {"preview", "--stage", "4-review", ""},
		{"preview", "--stage", "2-test", "--task", "", tips}, {"preview", "--", "--stage", "4-review"}} {
		stdout, stderr, code := run(t, program, "", append([]string{"route"}, args...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "\n       spl route preview --stage <stage> ") {
			t.Errorf("spl route %q: exit code %d, stdout %q, stderr %q, want 2 and the usage", args, code, stdout, stderr)
		}
	}
}

// The branch says which feature it is, as for spl status.
func TestRoutePreviewFindsTheFeature(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows, "two": shows})
	project := routed(t, "- Risk Low: one, -, -\n- Stage 4-review: two, -, -\n", "")
	_, stderr, code := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review")
	if want := "spl: the branch names no feature. Add its directory: " + tips + "\n"; code != 1 || stderr != want {
		t.Errorf("exit code %d, stderr %q, want 1 and %q", code, stderr, want)
	}
	gitIn(t, project, "switch", "-qc", "feature/tips")
	stdout, _, _ := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review")
	if !strings.Contains(stdout, "\nTool      one (risk Low)\n") {
		t.Errorf("it prints\n%s", stdout)
	}
}

func TestRoutePreviewWarns(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows, "claude": shows})
	const rules = "- Risk Low: one, -, -\n"
	const uncommitted = "spl: warning: " + runFile + " is not as in the last commit. Commit it before you start a session\n"
	project := routed(t, rules, "theme = \"dark\"\n")
	config := filepath.Join(os.Getenv("HOME"), ".config/spl/config.toml")
	unknown := "spl: warning: " + config + ":1: unknown key theme\n"
	for _, step := range []struct {
		name, want string
		do         func()
	}{
		{"committed", unknown, func() {}},
		{"changed", unknown + uncommitted, func() { write(t, project, runFile, "## Routing\n\n"+rules) }},
		{"staged", unknown + uncommitted, func() { gitIn(t, project, "add", runFile) }},
		{"deleted", unknown + uncommitted, func() { gitIn(t, project, "reset", "-q"); os.Remove(filepath.Join(project, runFile)) }},
		{"not in Git", unknown + uncommitted, func() {
			gitIn(t, project, "checkout", "-q", "--", runFile)
			gitIn(t, project, "rm", "-q", "--cached", runFile)
			gitIn(t, project, "commit", "-qm", "no routes")
		}},
		{"not in Git, which does not say so", unknown + uncommitted, func() { gitIn(t, project, "config", "status.showUntrackedFiles", "no") }},
		{"ignored", unknown + uncommitted, func() { write(t, project, ".git/info/exclude", "RUN.md\n") }},
		{"gone", unknown, func() { os.Remove(filepath.Join(project, runFile)) }},
	} {
		step.do()
		_, stderr, code := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review", tips)
		expect(t, step.name, ended{"", stderr, code}, ended{"", step.want, 0})
	}
}

// A commit of a session that runs at the same time would find the index locked.
func TestRoutePreviewLeavesTheIndexAlone(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows})
	project := routed(t, "- Risk Low: one, -, -\n", "")
	index := filepath.Join(project, ".git", "index")
	before := read(t, index)
	// Git would write down that only the time of the file is new.
	if err := os.Chtimes(filepath.Join(project, runFile), time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review", tips)
	expect(t, "preview", ended{"", stderr, code}, ended{})
	if read(t, index) != before {
		t.Error("the index is another one")
	}
}

// The loop starts with these mistakes too, because no rule counts with --agent.
func TestRoutePreviewWithAnAgentNeedsNoRule(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows, "two": shows})
	for name, test := range map[string]struct {
		user   string
		change func(project string)
	}{
		"malformed settings":          {user: "[route]\ndefault = 3\n"},
		"settings of another version": {user: "theme = \"dark\"\n"},
		"a wrong risk": {change: func(project string) {
			file := filepath.Join(project, tips, "TASKS.md")
			write(t, project, tips+"/TASKS.md", strings.ReplaceAll(read(t, file), "Risk: Low", "Risk: huge"))
		}},
		"a RUN.md that is not committed": {change: func(project string) { write(t, project, runFile, "# Run\n") }},
	} {
		t.Run(name, func(t *testing.T) {
			project := routed(t, "- Risk Low: two, -, -\n", test.user)
			if test.change != nil {
				test.change(project)
			}
			for _, session := range [][]string{{"4-review"}, {"2-test", "--task", "T01"}} {
				stdout, stderr, code := runIn(t, project, program, tools,
					append([]string{"route", "preview", "--agent", "one", tips, "--stage"}, session...)...)
				if code != 0 || stderr != "" || !strings.Contains(stdout, "\nTool      one (--agent)\n") {
					t.Errorf("%s: exit code %d, stdout %q, stderr %q", session[0], code, stdout, stderr)
				}
			}
		})
	}
}

// Otherwise the command would miss the commands that the project allows, and nobody would notice.
func TestRoutePreviewNeedsTheProject(t *testing.T) {
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows})
	for name, test := range map[string]struct {
		change func(project string)
		want   string
	}{
		"no PROJECT.md": {want: "spl: no PROJECT.md in ", change: func(project string) {
			os.Remove(filepath.Join(project, ".production-line/PROJECT.md"))
		}},
		"a wrong directory": {want: "spl: no PROJECT.md in nowhere, the value of PRODUCTION_LINE_DIR", change: func(string) {
			t.Setenv("PRODUCTION_LINE_DIR", "nowhere")
		}},
		"no allowed commands": {want: "spl: .production-line/PROJECT.md: the setting Allowed commands is missing", change: func(project string) {
			write(t, project, ".production-line/PROJECT.md", "# Project — bill\n")
		}},
	} {
		project := routed(t, "- Risk Low: one, -, -\n", "")
		t.Setenv("PRODUCTION_LINE_DIR", "")
		test.change(project)
		stdout, stderr, code := runIn(t, project, program, tools, "route", "preview", "--stage", "4-review", tips)
		if code != 1 || stdout != "" || !strings.HasPrefix(stderr, test.want) {
			t.Errorf("%s: exit code %d, stdout %q, stderr %q, want 1 and %q", name, code, stdout, stderr, test.want)
		}
		// This one writes the file.
		_, stderr, code = runIn(t, project, program, tools, "route", "preview", "--stage", "project-discovery", "--agent", "one")
		expect(t, name+", discovery", ended{"", stderr, code}, ended{})
	}
}

// The preview prints what a person typed, and a terminal keeps it.
func TestRoutePreviewHidesSecrets(t *testing.T) {
	program := build(t)
	const secret, quoted = "correct-horse-battery", "it's a \"long\" one"
	tools, _ := withAdapters(t, map[string]string{"one": contract + `
if [[ ${2:-} == refuse ]]; then echo "unsupported: $1" >&2; exit 64; fi
if [[ ${2:-} == fail ]]; then echo "failed: $1" >&2; exit 1; fi
if [[ ${1:-} == own ]]; then echo "one $SERVICE_TOKEN"; exit 0; fi
if [[ ${1:-} == own-error ]]; then echo "one $SERVICE_TOKEN" >&2; exit 1; fi
line=; for word; do line+=" ${word@Q}"; done; echo "one$line"
`, "claude": contract + "echo one\n"})
	project := routed(t, "- Stage 4-review: one, -, -\n", "")
	t.Setenv("SERVICE_TOKEN", secret)
	t.Setenv("OTHER_PASSWORD", quoted)
	for _, args := range [][]string{{"--key=" + secret, quoted, "Bearer", "abcdefgh12345678"}, {secret, "refuse"}, {secret, "fail"},
		{"own"}, {"own-error"}, {"--model", secret}} {
		agent := "one"
		if args[0] == "--model" {
			agent = "claude" // the model stands in a line of its own
		}
		stdout, stderr, _ := runIn(t, project, program, tools,
			append([]string{"route", "preview", "--stage", "4-review", "--agent", agent, tips, "--"}, args...)...)
		out := stdout + stderr
		if !strings.Contains(out, "[redacted]") {
			t.Errorf("%q: it hides nothing in %q", args, out)
		}
		for _, one := range []string{secret, "long", "abcdefgh12345678"} {
			if strings.Contains(out, one) {
				t.Errorf("%q: it prints %q in %q", args, one, out)
			}
		}
	}
}

func TestRoutePreviewHidesSecretsInItsOptions(t *testing.T) {
	const secret = "correct-horse-battery"
	program := build(t)
	tools, _ := withAdapters(t, map[string]string{"one": shows, secret: shows})
	project := routed(t, "- Risk Low: one, -, -\n", "")
	t.Setenv("SERVICE_TOKEN", secret)
	for _, args := range [][]string{{"--stage", "4-review", "--agent", secret}, {"--stage", "4-review", "--agent", "./" + secret},
		{"--stage", secret}, {"--stage", "2-test", "--task", secret}} {
		stdout, stderr, _ := runIn(t, project, program, tools, append([]string{"route", "preview", tips}, args...)...)
		if out := stdout + stderr; strings.Contains(out, secret) || !strings.Contains(out, "[redacted]") {
			t.Errorf("%q: it prints %q", args, out)
		}
	}
}

// What the preview shows is what the loop runs, with the adapters of the framework.
func TestRoutePreviewShowsTheCommandOfTheLoop(t *testing.T) {
	program := build(t)
	for agent, args := range map[string][]string{
		"claude": {"--model", "opus", "--append-system-prompt", "it's $HOME"},
		"codex":  {"--add-dir", "/tmp/a cache"},
	} {
		t.Run(agent, func(t *testing.T) {
			project := quick(t)
			gitIn(t, project, "switch", "-qc", "feature/tips")
			commands := filepath.Join(t.TempDir(), "commands")
			installs(t, agent, `line=`+agent+`
for word; do [[ $word =~ ^[[:alnum:]_./:=@%+,-]+$ ]] || word=${word@Q}; line+=" $word"; done
echo "$line" >>`+commands+`
work`)
			rest := append([]string{"--agent", agent, tips, "--"}, args...)
			var want string
			for _, session := range [][]string{{"2-test", "T01"}, {"3-build", "T01"}, {"6-fix-execution", "FIX-001"}} {
				preview := append([]string{"route", "preview", "--stage", session[0], "--task", session[1]}, rest...)
				out := succeeds(t, project, program, preview...)
				_, command, _ := strings.Cut(out, "\nCommand   ")
				want += command
			}
			expect(t, "loop", starts(t, project, clone(t, "scripts/ralph.sh"), rest...).code, 0)
			expect(t, "commands", read(t, commands), want)
		})
	}
}

// The example in the README has to work as it is.
func TestTheRunFileInTheReadmeWorks(t *testing.T) {
	const heading = "\n### Which agent runs a session\n"
	_, section, found := strings.Cut(read(t, "../../../README.md"), heading)
	if !found {
		t.Fatalf("README.md has no section %q", strings.TrimSpace(heading))
	}
	section, _, _ = strings.Cut(section, "\n### ") // the example has a heading with two signs
	example := regexp.MustCompile("(?s)\n```markdown\n(.*?)```\n").FindStringSubmatch(section)
	settings := regexp.MustCompile("(?s)\n```toml\n(.*?)```\n").FindStringSubmatch(section)
	if example == nil || settings == nil {
		t.Fatal("the section has no RUN.md or no config.toml")
	}
	for _, name := range []string{"--agent", "$PRODUCTION_LINE_AGENT", "`Route:", "~/.config/spl/config.toml", "spl route preview"} {
		if !strings.Contains(section, name) {
			t.Errorf("the section does not name %s", name)
		}
	}
	program := build(t)
	_, rules, _ := strings.Cut(example[1], "## Routing\n\n")
	project := routed(t, rules, settings[1])
	expect(t, "problems", starts(t, project, clone(t, "scripts/artifacts.sh"), tips), ended{})
	for stage, task := range map[string]string{"0-requirements": "", "1-plan": "", "2-test": "T01", "3-build": "T01", "4-review": "",
		"5-fix-planning": "", "6-fix-execution": "FIX-001", "7-verification": "", "8-learn": "", "9-apply-learnings": "", "project-discovery": ""} {
		args := []string{"route", "preview", "--stage", stage, tips}
		if task != "" {
			args = append(args, "--task", task)
		}
		if out := succeeds(t, project, program, args...); !strings.Contains(out, "\nCommand   c") {
			t.Errorf("%s: it prints\n%s", stage, out)
		}
	}
}
