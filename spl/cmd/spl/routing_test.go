package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
)

// lineWith is a copy of the framework with these adapters more, or in place of its own. spl uses it from then on.
func lineWith(t *testing.T, adapters map[string]string) (framework string) {
	t.Helper()
	framework = filepath.Join(t.TempDir(), "line")
	for _, part := range []string{"adapters", "scripts", "prompts", "skills", "templates"} {
		if err := os.CopyFS(filepath.Join(framework, part), os.DirFS(clone(t, part))); err != nil {
			t.Fatal(err)
		}
	}
	write(t, framework, "production-line.md", read(t, clone(t, "production-line.md")))
	for name, text := range adapters {
		path := filepath.Join(framework, "adapters", name+".sh")
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(variable, framework)
	return framework
}

// simulated has an adapter for the simulated agent under each of these names, for lineWith.
func simulated(t *testing.T, script testagent.Script, tools ...string) (adapters map[string]string, agent testagent.Agent) {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	agent, adapters = testagent.Install(t, program, script), map[string]string{}
	for _, tool := range tools {
		adapters[tool] = read(t, agent.Adapter(t, tool))
	}
	return adapters, agent
}

// quickRoutes is the quick project with a committed RUN.md and no settings of the person.
func quickRoutes(t *testing.T, rules string) string {
	t.Helper()
	project := quick(t)
	commitRoutes(t, project, rules)
	t.Setenv("HOME", t.TempDir())
	return project
}

func commitRoutes(t *testing.T, project, rules string) {
	t.Helper()
	write(t, project, runFile, "# Run\n\n## Routing\n\n"+rules)
	gitIn(t, project, "add", runFile)
	gitIn(t, project, "commit", "-qm", "routes")
}

// asked has a line for each attempt: the stage, its number, what it was asked for, the rule, and what the tool said.
func (r record) asked() string {
	var lines []string
	for _, a := range r.attempts {
		lines = append(lines, strings.Join([]string{a.Stage, known(a.Tool), known(a.Model), known(a.Effort), "by", known(a.RouteRule),
			"said", known(a.ReportedTool), known(a.ReportedModel), known(a.ReportedEffort)}, " "))
	}
	return strings.Join(lines, "\n")
}

// playing is an adapter with the contract that does the work of the quick project. It leaves a line for each session
// and none for a dry run.
func playing(t *testing.T, log string) string {
	t.Helper()
	script := read(t, player(t, `printf '%s %s %s model=%s effort=%s with [%s]\n' "$(basename "$0" .sh)" "${PL_TASK:-none}" "$PL_STAGE" \
  "${PL_MODEL-unset}" "${PL_EFFORT-unset}" "$*" >>'`+log+`'
[[ -z ${PL_SPL+x}${PL_ROUTE_FILE+x} ]] || echo "the session learns of the routes" >>'`+log+`'
work`))
	return strings.Replace(script, "\ncat >/dev/null\n", `
# production-line-adapter: 2
[[ ${PL_EFFORT:-} != huge ]] || { echo "unsupported: effort huge" >&2; exit 64; }
[[ -z ${PL_DRY_RUN:-} ]] || { echo "$(basename "$0" .sh) $*"; exit 0; }
[[ $(cat) == *"Stage ${PL_STAGE%%-*}"* ]] || { echo "the prompt is gone" >&2; exit 5; }
`, 1)
}

// What the attempts of T01 have with the rules of twoTools.
const (
	testByFirst   = "2-test first large high by stage 2-test said first large-4 unknown"
	buildBySecond = "3-build second unknown low by stage 3-build said second unknown unknown"
)

// twoTools is the Go fixture with a rule for each stage, and a simulated tool for each of them.
func twoTools(t *testing.T, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	adapters, agent := simulated(t, testagent.Script{Fixture: "go", Reports: map[string]string{"first": "large-4"}, Steps: steps}, "first", "second")
	lineWith(t, adapters)
	project = routed(t, "- Stage 2-test: first, large, high\n- Stage 3-build: second, -, low; first, -, -\n- Risk High: first, -, -\n", "")
	t.Setenv("PRODUCTION_LINE_AGENT", "nobody") // no session needs it
	return project, agent
}

// sessionsOf has the stage, the tool, the model and the effort of each session that an agent had.
func sessionsOf(t *testing.T, agent testagent.Agent) (found []string) {
	t.Helper()
	turns, err := agent.Turns()
	if err != nil {
		t.Fatal(err)
	}
	for _, turn := range turns {
		found = append(found, turn.Stage+" "+turn.Tool+" "+turn.Model+" "+turn.Effort)
	}
	return found
}

// AC-04 and AC-15.
func TestLoopRunsEachStageWithItsRoute(t *testing.T) {
	program := build(t)
	project, agent := twoTools(t)

	got := starts(t, project, program, "loop", tips, "1")

	if got.code != 0 || got.stderr != "" {
		t.Fatalf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	run := onlyRecord(t, project)
	expect(t, "the attempts", run.asked(), testByFirst+"\n"+buildBySecond)
	expect(t, "the adapter", known(run.Adapter), "route")
	expect(t, "the arguments", known(run.Args), `["`+tips+`","1"]`)
	if line := "spl: T01 3-build runs with second (stage 3-build), the tool decides, low (stage 3-build)\n"; !strings.Contains(got.stdout, line) {
		t.Errorf("the output does not name the route\n%s", got.stdout)
	}
	expect(t, "the sessions", sessionsOf(t, agent), []string{"2-test first large high", "3-build second  low"})
	expectOnlyLogs(t, project)
}

func TestTheRoutesStayAfterAStopBetweenTheStages(t *testing.T) {
	program := build(t)
	project, agent := twoTools(t, testagent.Step{Tool: "second", Cause: "outage"})
	got := starts(t, project, program, "loop", tips, "1")
	expect(t, "the first run", lastLine(got.stdout), "ralph: FAILED T01 3-build: the session failed (exit 1)")

	got = starts(t, project, program, "loop", tips, "1")

	if got.code != 0 {
		t.Fatalf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	runs := records(t, project)
	expect(t, "the attempts of the first run", runs[0].asked(), testByFirst+"\n"+buildBySecond)
	expect(t, "the attempts of the second run", runs[1].asked(), buildBySecond)
	expect(t, "the sessions", sessionsOf(t, agent), []string{"2-test first large high", "3-build second  low", "3-build second  low"})
}

// Where no rule applies to a session of the loop, everything is as in phase 1.
func TestLoopWithoutARouteIsAsBefore(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	lineWith(t, map[string]string{"mine": playing(t, log), "claude": playing(t, log)})
	for name, test := range map[string]struct {
		rules, variable string
		args            []string
		tool            string
	}{
		"no RUN.md":                         {tool: "claude"},
		"no RUN.md, and the variable":       {variable: "mine", tool: "mine"},
		"only a rule for another stage":     {rules: "- Planning: codex, -, -\n- Stage 4-review: codex, -, -\n", tool: "claude"},
		"only a rule for another risk":      {rules: "- Risk High: codex, -, -\n", variable: "mine", tool: "mine"},
		"no rule in RUN.md":                 {rules: "<!-- - Stage 2-test: codex, -, - -->\n", tool: "claude"},
		"--agent before the rules":          {rules: "- Risk Low: codex, big, high\n", args: []string{"--agent", "mine"}, tool: "mine"},
		"--agent, and a route without tool": {rules: "- Risk Low: nobody, -, huge\n", args: []string{"--agent", "mine"}, tool: "mine"},
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			t.Setenv("HOME", t.TempDir())
			if test.rules != "" {
				commitRoutes(t, project, test.rules)
			}
			t.Setenv("PRODUCTION_LINE_AGENT", test.variable)
			os.Remove(log)
			args := append(append([]string{"loop"}, test.args...), tips, "1", "--", "--model", "opus", "a b")

			got := starts(t, project, program, args...)

			if got.code != 0 || got.stderr != "" || strings.Contains(got.stdout, "spl: ") {
				t.Fatalf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
			}
			const rest = " model=unset effort=unset with [--model opus a b]\n"
			expect(t, "the sessions", read(t, log), test.tool+" T01 2-test"+rest+test.tool+" T01 3-build"+rest)
			run := onlyRecord(t, project)
			model := "opus"
			if test.tool == "mine" {
				model = "unknown" // nobody knows its options
			}
			line := " " + test.tool + " " + model + " unknown by unknown said unknown unknown unknown"
			expect(t, "the attempts", run.asked(), "2-test"+line+"\n3-build"+line)
			expect(t, "the adapter", known(run.Adapter), test.tool)
		})
	}
}

// ruled is the quick project with these rules in RUN.md, this config.toml and this Route of T01. Each can be empty.
func ruled(t *testing.T, rules, user, route string) string {
	t.Helper()
	project, home := quick(t), t.TempDir()
	t.Setenv("HOME", home)
	if user != "" {
		if err := os.MkdirAll(filepath.Join(home, ".config", "spl"), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, home, ".config/spl/config.toml", user)
	}
	if route != "" {
		text := read(t, filepath.Join(project, tips, "TASKS.md"))
		write(t, project, tips+"/TASKS.md", strings.Replace(text, "  Risk: Low\n", "  Risk: Low\n  Route: "+route+"\n", 1))
		gitIn(t, project, "commit", "-qam", "a route")
	}
	if rules != "" {
		commitRoutes(t, project, rules)
	}
	return project
}

// The order of the rules, with everything that a route can come from.
func TestLoopFollowsTheOrderOfTheRules(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	tools := map[string]string{}
	for _, name := range []string{"one", "two", "three", "claude", "codex"} {
		tools[name] = playing(t, log)
	}
	lineWith(t, tools)
	outside := filepath.Join(t.TempDir(), "outside.sh")
	if err := os.WriteFile(outside, []byte(playing(t, log)), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		rules, user, route, variable string // route is the field of T01
		args                         []string
		want                         string // the sessions of T01, without the task
		asked                        string
	}{
		"the task before all": {rules: "- Risk Low: two, m, high\n", route: "one, x, -", want: "one 2-test x  []\none 3-build x  []\n",
			asked: "one x unknown by task T01"},
		"the risk before the stage": {rules: "- Stage 2-test: one, -, -\n- Risk Low: two, m, -\n", want: "two 2-test m  []\ntwo 3-build m  []\n",
			asked: "two m unknown by risk Low"},
		"the default of the person": {user: "[route]\ndefault = \"three, d, low\"\n", want: "three 2-test d low []\nthree 3-build d low []\n",
			asked: "three d low by user default"},
		"the variable where no rule applies": {rules: "- Stage 2-test: one, -, high\n", variable: "two",
			want: "one 2-test  high []\ntwo 3-build   []\n", asked: "one unknown high by stage 2-test"},
		"a path from another directory": {rules: "- Stage 2-test: one, -, high\n", variable: "relative",
			want: "one 2-test  high []\noutside 3-build   []\n", asked: "one unknown high by stage 2-test"},
		"Claude Code where nothing applies": {rules: "- Stage 2-test: one, -, high\n",
			want: "one 2-test  high []\nclaude 3-build   []\n", asked: "one unknown high by stage 2-test"},
		"arguments that fit": {rules: "- Risk Low: codex, -, high\n", args: []string{"-mfast", "a b"},
			want: "codex 2-test  high [-mfast a b]\ncodex 3-build  high [-mfast a b]\n", asked: "codex fast high by risk Low"},
		"--agent route": {rules: "- Risk Low: one, m, -\n", args: nil, want: "one 2-test m  []\none 3-build m  []\n",
			asked: "one m unknown by risk Low"},
	} {
		t.Run(name, func(t *testing.T) {
			project := ruled(t, test.rules, test.user, test.route)
			directory := filepath.Join(project, "tests")
			if test.variable == "relative" {
				test.variable, _ = filepath.Rel(directory, outside)
			}
			t.Setenv("PRODUCTION_LINE_AGENT", test.variable)
			os.Remove(log)
			args := []string{"loop", tips, "1"}
			if name == "--agent route" {
				args = []string{"loop", "--agent", "route", tips, "1"}
			}

			got := starts(t, directory, program, append(append(args, "--"), test.args...)...)

			if got.code != 0 || got.stderr != "" {
				t.Fatalf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
			}
			sessions := strings.NewReplacer(" T01", "", "model=", "", "effort=", "", "with ", "").Replace(read(t, log))
			expect(t, "the sessions", sessions, test.want)
			run := onlyRecord(t, project)
			expect(t, "the first attempt", strings.Split(run.asked(), "\n")[0], "2-test "+test.asked+" said unknown unknown unknown")
			expect(t, "the attempts", run.summary(), built)
		})
	}
}

// AC-05: nothing starts if one of the sessions could not, also a later one, and nothing is recorded.
func TestLoopRefusesARouteBeforeTheFirstSession(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	framework := lineWith(t, map[string]string{"one": playing(t, log), "two": playing(t, log), "claude": playing(t, log),
		"copy": read(t, clone(t, "adapters", "route.sh")),
		"old":  strings.Replace(playing(t, log), "# production-line-adapter: 2\n", "", 1)})
	if err := os.Symlink("route.sh", filepath.Join(framework, "adapters", "link.sh")); err != nil {
		t.Fatal(err)
	}
	const secret = "correct-horse-battery"
	t.Setenv("SERVICE_TOKEN", secret)
	for name, test := range map[string]struct {
		rules, variable string
		change          func(project string)
		args            []string
		want            string
	}{
		"an effort of a later stage": {rules: "- Stage 2-test: one, -, -\n- Stage 3-build: two, -, huge\n",
			want: "T01 3-build: the adapter two does not support effort huge. The route is two (stage 3-build), the tool decides, huge (stage 3-build)"},
		"an effort of a fallback": {rules: "- Risk Low: one, -, -; two, -, huge\n", want: "T01 2-test: the adapter two does not support effort huge."},
		"an effort of a later task": {rules: "- Stage 6-fix-execution: two, -, huge\n",
			want: "FIX-001 6-fix-execution: the adapter two does not support effort huge."},
		"a tool without an adapter":  {rules: "- Stage 3-build: nobody, -, -\n", want: "T01 3-build: there is no adapter nobody: "},
		"a model for an old adapter": {rules: "- Risk Low: old, big, -\n", want: "T01 2-test: the adapter old takes no model or effort"},
		"arguments for two tools": {rules: "- Stage 2-test: one, -, -\n- Stage 3-build: two, -, -\n", args: []string{"--fast"},
			want: "the arguments after -- are for one tool, and the routes need one and two: "},
		"a model that a rule sets too": {rules: "- Risk Low: claude, big, -\n", args: []string{"--model", "small"},
			want: "the arguments after -- set the model of claude, and so does risk Low: "},
		"a RUN.md that is not committed": {rules: "- Risk Low: one, -, -\n", want: runFile + " is not as in the last commit. Commit it before you start a session\n",
			change: func(project string) { write(t, project, runFile, "## Routing\n\n- Risk Low: two, -, -\n") }},
		"a new RUN.md": {want: runFile + " is not as in the last commit.",
			change: func(project string) { write(t, project, runFile, "## Routing\n\n- Risk Low: two, -, -\n") }},
		"one tool with two efforts": {rules: "- Stage 2-test: one, -, low\n- Stage 3-build: one, -, huge\n",
			want: "T01 3-build: the adapter one does not support effort huge."},
		"a link to the same adapter":       {rules: "- Risk Low: link, -, -\n", want: "T01 2-test: the tool link (risk Low) would start itself"},
		"a copy of the same adapter":       {rules: "- Risk Low: copy, -, -\n", want: "T01 2-test: the tool copy (risk Low) would start itself"},
		"a mistake in RUN.md":              {rules: "- Risk Low: one\n", want: runFile + ":5: Risk Low has a malformed route: "},
		"the variable for the same loop":   {rules: "- Stage 2-test: one, -, -\n", variable: "route", want: "T01 3-build: the tool route ($PRODUCTION_LINE_AGENT) would start itself"},
		"the variable without any rule":    {variable: "route", want: "T01 2-test: the tool route ($PRODUCTION_LINE_AGENT) would start itself"},
		"the same adapter in another line": {variable: clone(t, "adapters", "route.sh"), want: "T01 2-test: the tool "},
		"a secret in the name of a tool":   {rules: "- Risk Low: " + secret + ", -, -\n", want: "T01 2-test: there is no adapter [redacted]: "},
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			t.Setenv("HOME", t.TempDir())
			if test.rules != "" {
				commitRoutes(t, project, test.rules)
			}
			if test.change != nil {
				test.change(project)
			}
			t.Setenv("PRODUCTION_LINE_AGENT", test.variable)
			before := git(t, "-C", project, "rev-parse", "HEAD")
			args := []string{"loop", tips}
			if test.args != nil {
				args = append(append(args, "--"), test.args...)
			}

			got := starts(t, project, program, args...)

			if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "spl: "+test.want) || strings.Contains(got.stderr, secret) {
				t.Errorf("exit code %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, test.want)
			}
			if _, err := os.Stat(log); err == nil {
				t.Errorf("a session started: %s", read(t, log))
				os.Remove(log)
			}
			expect(t, "the last commit", git(t, "-C", project, "rev-parse", "HEAD"), before)
			expect(t, "the runs", len(records(t, project)), 0)
		})
	}
}

// Only the tasks that the loop may do count, and what is wrong with something else is for the loop to say.
func TestLoopLooksOnlyAtItsSessions(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	lineWith(t, map[string]string{"one": playing(t, log)})
	project := quickRoutes(t, "- Stage 2-test: one, -, -\n- Stage 3-build: one, -, -\n- Stage 6-fix-execution: nobody, -, -\n")
	got := starts(t, project, program, "loop", tips, "1", "--", "--fast")
	if got.code != 0 || !strings.HasPrefix(lastLine(got.stdout), "ralph: LIMIT") {
		t.Errorf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	if got = starts(t, project, program, "loop", tips); got.code != 1 || !strings.HasPrefix(got.stderr, "spl: FIX-001 ") {
		t.Errorf("exit code %d, stderr %q", got.code, got.stderr)
	}
	// T01 is done, so its route does not count any more.
	commitRoutes(t, project, "- Stage 2-test: nobody, -, -\n- Stage 3-build: nobody, -, -\n- Stage 6-fix-execution: one, -, -\n")
	if got = starts(t, project, program, "loop", tips); got.code != 0 {
		t.Errorf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, args := range [][]string{{"docs/typo"}, {}, {tips, "many"}, {tips, "1", "--fast"}} {
		ralph := starts(t, project, clone(t, "scripts", "ralph.sh"), args...)
		if len(args) > 1 {
			commitRoutes(t, project, "- Risk Low: one, -, -\n\n<!-- "+args[1]+strings.Join(args, "")+" -->\n")
		}
		got := starts(t, project, program, append([]string{"loop"}, args...)...)
		expect(t, strings.Join(args, " "), ended{got.stdout, strings.ReplaceAll(got.stderr, "\n\n", "\n"), got.code}, ralph)
	}
}

// A person sees in the app what a session was asked for before it has ended, also after spl was killed.
func TestTheRouteIsKnownWhileTheSessionRuns(t *testing.T) {
	program := build(t)
	log, ready := filepath.Join(t.TempDir(), "log"), filepath.Join(t.TempDir(), "ready")
	lineWith(t, map[string]string{"one": strings.Replace(playing(t, log), "\nwork\n",
		"\n[[ $PL_STAGE != 3-build ]] || until [[ -e "+ready+" ]]; do sleep 0.1; done\nwork\n", 1)})
	project := quickRoutes(t, "- Risk Low: one, big, high\n")
	done := make(chan ended, 1)
	go func() { done <- starts(t, project, program, "loop", tips, "1") }()
	const want = "3-build one big high by risk Low said unknown unknown unknown"
	var last string
	for end := time.Now().Add(30 * time.Second); last != want && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if found := records(t, project); len(found) == 1 && len(found[0].attempts) == 2 {
			last = lastLine(found[0].asked())
		}
	}
	write(t, filepath.Dir(ready), "ready", "")
	expect(t, "the attempt that runs", last, want)
	if got := <-done; got.code != 0 {
		t.Errorf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// ralph.sh needs no change, and it can have tasks with the same names in two features.
func TestRalphAloneFollowsTheRoutes(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	framework := lineWith(t, map[string]string{"one": playing(t, log), "two": playing(t, log)})
	bin := filepath.Dir(build(t))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(variable, "/nowhere") // the loop that runs says which adapters there are
	project := quickRoutes(t, "- Risk Low: one, m, -\n")
	other := filepath.Join(filepath.Dir(tips), "other")
	if err := os.CopyFS(filepath.Join(project, other), os.DirFS(filepath.Join(project, tips))); err != nil {
		t.Fatal(err)
	}
	text := read(t, filepath.Join(project, other, "TASKS.md"))
	write(t, project, other+"/TASKS.md", strings.Replace(text, "  Risk: Low\n", "  Risk: Low\n  Route: two, x, low\n", 1))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "another feature")
	// A session of the other feature that failed leaves its state file, for the same task and stage.
	ralph := filepath.Join(framework, "scripts", "ralph.sh")
	broken := player(t, "exit 3")
	if got := starts(t, project, ralph, "--agent", broken, other); got.code != 1 {
		t.Fatalf("exit code %d\n%s", got.code, got.stdout)
	}

	got := starts(t, project, ralph, "--agent", "route", tips, "1", "--", "a b")

	if got.code != 0 || !strings.Contains(got.stdout, "\nspl: T01 2-test runs with one (risk Low), m (risk Low), the tool decides\n") {
		t.Errorf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	expect(t, "the sessions", read(t, log), "one T01 2-test model=m effort= with [a b]\none T01 3-build model=m effort= with [a b]\n")
	os.Remove(log)
	gitIn(t, project, "reset", "-q", "--hard", "HEAD~2")
	starts(t, project, ralph, "--agent", "route", other, "1") // its work is for the first feature, so it ends after one session
	expect(t, "the session of the other feature", read(t, log), "two T01 2-test model=x effort=low with []\n")
}

// twoFeatures is the quick project with a second feature, whose T01 has another route. For that one an old session is
// left with a date in the future, as after a killed loop on a computer whose clock went back.
func twoFeatures(t *testing.T, before string) (project, other string) {
	t.Helper()
	project = quickRoutes(t, "- Risk Low: one, -, -\n")
	other = filepath.Join(filepath.Dir(tips), "other")
	if err := os.CopyFS(filepath.Join(project, other), os.DirFS(filepath.Join(project, tips))); err != nil {
		t.Fatal(err)
	}
	text := read(t, filepath.Join(project, other, "TASKS.md"))
	write(t, project, other+"/TASKS.md", strings.Replace(text, "  Risk: Low\n", "  Risk: Low\n  Route: two, -, -\n", 1))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "another feature")
	leaveSession(t, project, other, "2-test", git(t, "-C", project, "rev-parse", before))
	return project, other
}

func leaveSession(t *testing.T, project, feature, stage, before string) {
	t.Helper()
	file := ".git/production-line." + stage
	write(t, project, file, strings.Join([]string{"feature=" + feature, "branch=" + git(t, "-C", project, "branch", "--show-current"),
		"task=T01", "stage=" + stage, "before=" + before, ""}, "\x00"))
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(project, file), later, later); err != nil {
		t.Fatal(err)
	}
}

func TestAKilledLoopChoosesNoRouteForAnotherFeature(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	framework := lineWith(t, map[string]string{"one": playing(t, log), "two": playing(t, log)})
	t.Setenv("PATH", filepath.Dir(program)+string(os.PathListSeparator)+os.Getenv("PATH"))
	const want = "one T01 2-test model= effort= with []\none T01 3-build model= effort= with []\n"
	for name, test := range map[string]struct {
		before  string // of the sessions that are left
		command []string
	}{
		"spl loop":       {"HEAD", []string{program, "loop"}},
		"ralph.sh alone": {"HEAD^", []string{filepath.Join(framework, "scripts", "ralph.sh"), "--agent", "route"}},
	} {
		os.Remove(log)
		project, _ := twoFeatures(t, test.before)
		got := starts(t, project, test.command[0], append(test.command[1:], tips, "1")...)
		if got.code != 0 {
			t.Errorf("%s: exit code %d\n%s%s", name, got.code, got.stdout, got.stderr)
		}
		expect(t, name, read(t, log), want)
	}
}

// Without a loop the branch names the feature. What an old loop left for another stage of the task says nothing.
func TestTheRouteIsForItsStage(t *testing.T) {
	program := build(t)
	framework := lineWith(t, map[string]string{"one": "#!/usr/bin/env bash\n" + shows, "two": "#!/usr/bin/env bash\n" + shows})
	project, other := twoFeatures(t, "HEAD")
	if err := os.Remove(filepath.Join(project, ".git", "production-line.2-test")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, project, "switch", "-qc", "feature/tips")
	leaveSession(t, project, other, "3-build", git(t, "-C", project, "rev-parse", "HEAD"))
	t.Setenv("PL_TASK", "T01")
	for stage, tool := range map[string]string{"2-test": "one", "3-build": "two"} {
		t.Setenv("PL_STAGE", stage)
		stdout, stderr, code := runIn(t, project, program, framework, "route", "resolve", "--format", "env")
		if code != 0 || !strings.Contains(stdout, "/"+tool+".sh\n") {
			t.Errorf("%s: exit code %d, %s%s, want %s", stage, code, stdout, stderr, tool)
		}
	}
}

// Only a path to the adapter of the framework is that adapter, and not every file with its name.
func TestAnAdapterOfThePersonCanHaveTheSameName(t *testing.T) {
	program := build(t)
	log := filepath.Join(t.TempDir(), "log")
	framework := lineWith(t, map[string]string{"one": playing(t, log)})
	own := filepath.Join(t.TempDir(), "route.sh")
	if err := os.WriteFile(own, []byte(playing(t, log)), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ adapter, rules, tool, rule string }{
		"their own":                {own, "- Risk Low: nobody, -, -\n", "route", "unknown"},
		"the one of the framework": {filepath.Join(framework, "adapters", "route.sh"), "- Risk Low: one, -, -\n", "one", "risk Low"},
	} {
		os.Remove(log)
		project := quickRoutes(t, test.rules)
		got := starts(t, project, program, "loop", "--agent", test.adapter, tips, "1")
		if got.code != 0 {
			t.Fatalf("%s: exit code %d\n%s%s", name, got.code, got.stdout, got.stderr)
		}
		line := " " + test.tool + " unknown unknown by " + test.rule + " said unknown unknown unknown"
		expect(t, name, onlyRecord(t, project).asked(), "2-test"+line+"\n3-build"+line)
		expect(t, name+": the first session", strings.Fields(read(t, log))[0], test.tool)
	}
}

// A rule counts only as the last commit has it, in a regular file at that place.
func TestOnlyTheCommittedRulesCount(t *testing.T) {
	program := build(t)
	framework := lineWith(t, map[string]string{"one": "#!/usr/bin/env bash\n" + shows, "two": "#!/usr/bin/env bash\n" + shows,
		"third": "#!/usr/bin/env bash\n" + shows})
	const other = "## Routing\n\n- Stage 4-review: two, -, -\n"
	for name, test := range map[string]struct {
		change string // $OTHER has the rules for two
		tool   string // empty if it has to be refused, and "link" if a commit does not help
	}{
		"as committed":           {"", "one"},
		"with a date of today":   {"touch $RUN", "one"},
		"with other line ends":   {"echo 'RUN.md text eol=crlf' >.production-line/.gitattributes; git add .; git commit -qm x; rm $RUN; git checkout -q $RUN; grep -q $'\\r' $RUN", "one"},
		"committed again":        {`echo "$OTHER" >$RUN; git commit -qam x`, "two"},
		"without the file":       {"git rm -q $RUN; git commit -qm x", "third"},
		"changed":                {`echo "$OTHER" >$RUN`, ""},
		"changed and staged":     {`echo "$OTHER" >$RUN; git add .`, ""},
		"deleted":                {"rm $RUN", ""},
		"skip-worktree":          {`git update-index --skip-worktree $RUN; echo "$OTHER" >$RUN`, ""},
		"assume-unchanged":       {`git update-index --assume-unchanged $RUN; echo "$OTHER" >$RUN`, ""},
		"ignored":                {`git rm -q $RUN; echo RUN.md >.gitignore; git add .; git commit -qm x; mkdir -p .production-line; echo "$OTHER" >$RUN`, ""},
		"a link":                 {`echo "$OTHER" >routes.md; ln -sf ../routes.md $RUN; git add .; git commit -qm x`, "link"},
		"a link to the same":     {`cp $RUN routes.md; ln -sf ../routes.md $RUN; git add .; git commit -qm x`, "link"},
		"a link to nothing":      {`ln -sf ../routes.md $RUN; git add .; git commit -qm x`, "link"},
		"the directory a link":   {`git mv .production-line cfg; echo "$OTHER" >cfg/RUN.md; ln -s cfg .production-line; git add .; git commit -qm x`, "link"},
		"the directory a module": {`git mv .production-line docs; rm -rf .production-line; git init -q .production-line; (cd .production-line; echo "$OTHER" >RUN.md; git add .; git commit -qm x); git add . 2>/dev/null; git commit -qm x`, "link"},
	} {
		t.Run(name, func(t *testing.T) {
			project := routed(t, "- Stage 4-review: one, -, -\n", "[route]\ndefault = \"third, -, -\"\n")
			gitIn(t, project, "switch", "-qc", "feature/tips")
			setup := exec.Command("bash", "-c", "set -e\n"+test.change)
			setup.Dir = project
			setup.Env = append(os.Environ(), "OTHER="+other, "RUN="+runFile, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
				"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
			if out, err := setup.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}

			t.Setenv("PL_STAGE", "4-review")
			stdout, stderr, code := runIn(t, project, program, framework, "route", "resolve", "--format", "env")

			var right bool
			switch test.tool {
			case "":
				right = code == 1 && stdout == "" && strings.HasPrefix(stderr, "spl: "+runFile+" is not as in the last commit.")
			case "link":
				right = code == 1 && stdout == "" && strings.HasPrefix(stderr, "spl: "+runFile+" is behind a link or in a submodule.")
			default:
				right = code == 0 && strings.Contains(stdout, "/"+test.tool+".sh\n")
			}
			if !right {
				t.Errorf("exit code %d, stdout %q, stderr %q, want %q", code, stdout, stderr, test.tool)
			}
		})
	}
}

// It refuses by itself too, because ralph.sh checks no route before it starts.
func TestRouteResolve(t *testing.T) {
	program := build(t)
	tools, started := withAdapters(t, map[string]string{"one": shows, "route": shows})
	project := routed(t, "- Stage 4-review: one, big, -\n- Stage 5-fix-planning: one, -, huge\n- Stage 7-verification: route, -, -\n", "theme = 1\n")
	gitIn(t, project, "switch", "-qc", "feature/tips")
	unknown := "spl: warning: " + filepath.Join(os.Getenv("HOME"), ".config/spl/config.toml") + ":1: unknown key theme\n"
	routes := filepath.Join(t.TempDir(), "routes")
	write(t, filepath.Dir(routes), "routes", "")
	resolve := func(stage, file string, args ...string) ended {
		t.Setenv("PL_STAGE", stage)
		t.Setenv("PL_ROUTE_FILE", file)
		stdout, stderr, code := runIn(t, project, program, tools, append([]string{"route", "resolve", "--format", "env"}, args...)...)
		return ended{stdout, stderr, code}
	}
	const about = "spl:  4-review runs with one (stage 4-review), big (stage 4-review), the tool decides\n"
	out := "PL_ADAPTER=" + filepath.Join(tools, "adapters", "one.sh") + "\nPL_MODEL=big\nPL_EFFORT=\n"
	expect(t, "a route", resolve("4-review", routes, "--", "a b"), ended{out, unknown + about, 0})
	expect(t, "what is written down", read(t, routes), `{"task":"","stage":"4-review","tool":"one","model":"big","effort":"","rule":"stage 4-review"}`+"\n")
	expect(t, "without the file", resolve("4-review", ""), ended{out, unknown + about, 0})
	gone := resolve("4-review", "/nowhere/routes")
	if gone.code != 0 || gone.stdout != out || !strings.Contains(gone.stderr, "spl: warning: the route of this session is not recorded: ") {
		t.Errorf("with a file that is gone: %+v", gone)
	}
	for stage, want := range map[string]string{
		"":                   "spl: PL_STAGE is not set",
		"5-fix-planning":     "spl: the adapter one does not support effort huge.",
		"7-verification":     "spl: the tool route (stage 7-verification) would start itself",
		"2-test":             "spl: 2-test needs a task, such as T01\n",
		"6-something-unkown": "spl: there is no stage 6-something-unkown: use ",
	} {
		got := resolve(stage, routes)
		if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, want) {
			t.Errorf("%q: %+v, want %q", stage, got, want)
		}
	}
	write(t, project, runFile, "## Routing\n\n- Stage 4-review: one, small, -\n")
	expect(t, "a RUN.md that is not committed", resolve("4-review", routes),
		ended{"", "spl: " + runFile + " is not as in the last commit. Commit it before you start a session\n", 1})
	expect(t, "how many are written down", strings.Count(read(t, routes), "\n"), 1)
	if strings.Contains(started(), "route") {
		t.Error("the adapter that asks for the route was started")
	}
	for _, args := range [][]string{{"resolve"}, {"resolve", "--format"}, {"resolve", "--format", "json"}, {"resolve", "--format", "env", "4-review"}} {
		if _, stderr, code := run(t, program, "", append([]string{"route"}, args...)...); code != 2 || !strings.HasPrefix(stderr, "usage: ") {
			t.Errorf("spl route %q: exit code %d, stderr %q", args, code, stderr)
		}
	}
}

// R-007: a loop that names the model and one that does not have the same model in the filter.
func TestOneModelHasOneName(t *testing.T) {
	program := build(t)
	project := quick(t)
	installs(t, "claude", `work; cat "`+clone(t, "spl", "internal", "agents", "testdata", "claude.jsonl")+`"`)
	starts(t, project, program, "loop", "--agent", "claude", tips, "1", "--", "--model", "opus")
	starts(t, project, program, "loop", "--agent", "claude", tips)
	runs := records(t, project)
	const said = " by unknown said claude claude-opus-5 unknown"
	expect(t, "the first run", runs[0].asked(), "2-test claude opus unknown"+said+"\n3-build claude opus unknown"+said)
	expect(t, "the second run", runs[1].asked(), "6-fix-execution claude unknown unknown"+said)

	stdout, stderr, _ := runIn(t, project, program, "", "metrics", "--export", "csv", "--model", "claude-opus-5")
	expect(t, "stderr", stderr, "")
	expect(t, "the attempts with the model", len(regexp.MustCompile(`(?m)^attempt,.*,claude-opus-5,`).FindAllString(stdout, -1)), 3)
	_, stderr, _ = runIn(t, project, program, "", "metrics", "--model", "opus")
	expect(t, "the warning", stderr, "spl: warning: no attempt has the model \"opus\", only \"claude-opus-5\"\n")
}

// The arguments of the loop can have a secret, and so the route that they are a part of.
func TestTheRouteHasNoSecret(t *testing.T) {
	program := build(t)
	const secret = "correct-horse-battery"
	log := filepath.Join(t.TempDir(), "log")
	lineWith(t, map[string]string{"claude": playing(t, log)})
	project := quickRoutes(t, "- Risk Low: claude, -, high\n")
	t.Setenv("SERVICE_TOKEN", secret)
	got := starts(t, project, program, "loop", tips, "1", "--", "--model", secret)
	expect(t, "the attempts", strings.Split(onlyRecord(t, project).asked(), "\n")[0], "2-test claude "+mark+" high by risk Low said unknown unknown unknown")
	if strings.Contains(got.stdout+got.stderr, secret) || strings.Contains(stored(t, project), secret) {
		t.Errorf("the secret is shown or stored\n%s%s", got.stdout, got.stderr)
	}
	if !strings.Contains(read(t, log), "with [--model "+secret+"]") {
		t.Error("the agent did not get its arguments")
	}
}
