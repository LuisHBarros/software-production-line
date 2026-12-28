package main_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	settings "github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	tips  = ".production-line/features/tips" // the feature of the Go fixture
	built = "T01 test\nT01 build"            // the commits of T01
)

// clone is a path in the clone that has these tests.
func clone(t *testing.T, path ...string) string {
	t.Helper()
	found, err := filepath.Abs(filepath.Join(append([]string{"../../.."}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func build(t *testing.T) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return program
}

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// expect compares two values by how they are printed.
func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if got, want := fmt.Sprint(got), fmt.Sprint(want); got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
	}
}

// project is a repository with the feature of a fixture, and an agent.
type project struct {
	*testing.T
	root, feature string
	agent         testagent.Agent
	events        string // the file that gets the events
}

func newProject(t *testing.T, script testagent.Script) project {
	t.Helper()
	program := build(t)
	features := map[string]string{"go": tips, "python": "docs/unique-slugs",
		"typescript": ".production-line/features/format-duration"}
	return project{t, testrepo.New(t, script.Fixture), features[script.Fixture], testagent.Install(t, program, script),
		filepath.Join(t.TempDir(), "events")}
}

func (p project) git(args ...string) string {
	p.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = p.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

// withoutPlan is the project before stage 0.
func (p project) withoutPlan() {
	p.Helper()
	p.git("rm", "-qr", p.feature)
	p.git("commit", "-qm", "without the feature")
	if err := os.MkdirAll(filepath.Join(p.root, p.feature), 0o755); err != nil {
		p.Fatal(err)
	}
}

// text is the text of a stage. The rest of what the loop sends does not matter here.
func (p project) text(stage string) string {
	p.Helper()
	if stage == workflow.Discovery {
		return "# Project discovery\n"
	}
	return strings.ReplaceAll(read(p.T, clone(p.T, "prompts", stage+".md")), "[FEATURE_DIR]", p.feature)
}

// ended is what a session printed, and its exit code as a shell shows it.
type ended struct {
	stdout, stderr string
	code           int
}

func (p project) adapter(tool string) string {
	p.Helper()
	adapter := p.agent.Adapter(p.T, tool)
	if adapter == "" {
		p.Fatal("there is no adapter") // without a name the loop would take the one of a real agent
	}
	return adapter
}

// command starts an adapter in the project.
func (p project) command(tool, stdin string, variables ...string) *exec.Cmd {
	p.Helper()
	cmd := exec.Command(p.adapter(tool))
	cmd.Dir, cmd.Stdin = p.root, strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), append([]string{"PL_SESSION_FILE=" + p.events, "PL_ALLOWED_COMMANDS=go test\nmake"}, variables...)...)
	return cmd
}

func (p project) session(tool, stdin string, variables ...string) ended {
	p.Helper()
	return finish(p.T, p.command(tool, stdin, variables...))
}

func finish(t *testing.T, cmd *exec.Cmd) ended {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return ended{stdout.String(), stderr.String(), code(cmd)}
}

func code(cmd *exec.Cmd) int {
	if state := cmd.ProcessState.Sys().(syscall.WaitStatus); state.Signaled() {
		return 128 + int(state.Signal())
	}
	return cmd.ProcessState.ExitCode()
}

// stage plays a stage that no loop runs, and returns what the agent says.
func (p project) stage(stage string, variables ...string) string {
	p.Helper()
	got := p.session("first", p.text(stage), append([]string{"PL_STAGE=" + stage}, variables...)...)
	if got.code != 0 || got.stderr != "" {
		p.Fatalf("%s ends with %+v", stage, got)
	}
	return got.stdout
}

// loop runs the real loop with a tool for one task, and returns its last line.
func (p project) loop(tool string) string {
	p.Helper()
	cmd := exec.Command(clone(p.T, "scripts", "ralph.sh"), "--agent", p.adapter(tool), p.feature, "1")
	cmd.Dir = p.root
	return lastLine(strings.TrimSpace(finish(p.T, cmd).stdout))
}

// plansFixes plays stage 5, which leaves the tasks that are there as they are.
func (p project) plansFixes() {
	p.Helper()
	path := filepath.Join(p.root, p.feature, "TASKS.md")
	before := read(p.T, path)
	p.stage(workflow.FixPlanning)
	if after := read(p.T, path); !strings.HasPrefix(after, before) {
		p.Errorf("the tasks before the fixes changed:\n%s", after)
	}
}

// next is what spl says comes next.
func (p project) next() string {
	p.Helper()
	service := workflow.Service{Root: p.root}
	next, err := service.Next(p.Context(), p.feature)
	if err != nil {
		p.Fatal(err)
	}
	return strings.TrimSpace(next.Stage + " " + next.Task)
}

// decide does what a person does after a stage: write the decision in place of the one that waits, and commit.
func (p project) decide(file, from, to string) {
	p.Helper()
	path := filepath.Join(p.root, file)
	text := read(p.T, path)
	if !strings.Contains(text, from) {
		p.Fatalf("%s does not have %q:\n%s", file, from, text)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, from, to, 1)), 0o644); err != nil {
		p.Fatal(err)
	}
	p.save(file)
}

func (p project) save(file string) {
	p.Helper()
	p.git("add", "-A")
	p.git("commit", "-qm", "decide on "+file)
}

// valid runs the check of the artifacts.
func (p project) valid() {
	p.Helper()
	cmd := exec.Command(clone(p.T, "scripts", "artifacts.sh"), p.feature)
	cmd.Dir = p.root
	if out, err := cmd.CombinedOutput(); err != nil {
		p.Errorf("the artifacts: %v\n%s", err, out)
	}
}

// commits are the trailers since a commit, without the name of the feature.
func (p project) commits(since string) string {
	p.Helper()
	text := p.git("log", "--reverse", "--format=%(trailers:key=Production-Line,valueonly,separator=)", since+"..")
	return strings.ReplaceAll(text, filepath.Base(p.feature)+"/", "")
}

// setting is the value of a line "- Key: value" in a file of the feature.
func (p project) setting(file, key string) string {
	p.Helper()
	value, line := settings.SettingIn(read(p.T, filepath.Join(p.root, p.feature, file)), key)
	if line == 0 {
		p.Errorf("%s has no %s", file, key)
	}
	return value
}

// changes are the files that are not committed.
func (p project) changes() string {
	p.Helper()
	return p.git("status", "--porcelain", "--untracked-files=all")
}

func (p project) turns() []testagent.Turn {
	p.Helper()
	turns, err := p.agent.Turns()
	if err != nil {
		p.Fatal(err)
	}
	return turns
}

// takeEvents has the events so far, and starts again with none.
func (p project) takeEvents() string {
	p.Helper()
	text := read(p.T, p.events)
	if err := os.Remove(p.events); err != nil {
		p.Fatal(err)
	}
	return unnamed(text)
}

var naming = regexp.MustCompile(`(,"event":"[a-z]+")(,"task":"[^"]*")?(,"stage":"[^"]*")?`)

// unnamed are events without the names of their session. TestEveryEventNamesItsSession checks those, and the others the
// rest.
func unnamed(events string) string {
	return strings.TrimSpace(naming.ReplaceAllString(events, "$1"))
}

func TestEveryEventNamesItsSession(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go"})
	p.session("first", p.text(workflow.Test), "PL_STAGE="+workflow.Test, "PL_TASK=T01")
	lines := strings.Split(strings.TrimSpace(read(t, p.events)), "\n")
	if len(lines) != 6 {
		t.Errorf("there are %d events", len(lines))
	}
	for _, line := range lines {
		if event, ok := agents.ReadEvent([]byte(line)); !ok || event.Task != "T01" || event.Stage != workflow.Test {
			t.Errorf("this one does not: %s", line)
		}
	}
}

// The way of a feature from the request to its learnings. The loop runs stages 2, 3 and 6 and the checks of the
// project, and spl itself has to find the next stage after each one.
func TestTheAgentPlaysEveryStage(t *testing.T) {
	for _, stack := range []string{"go", "python", "typescript"} {
		p := newProject(t, testagent.Script{Fixture: stack})
		t.Run(stack, func(t *testing.T) {
			t.Parallel() // the loop takes seconds
			p.T = t
			learnings := map[string]string{"python": "docs/LEARNINGS.md"}[stack]
			if learnings == "" {
				learnings = ".production-line/LEARNINGS.md"
			}
			name := func(file string) string { return p.feature + "/" + file }
			// left compares what a stage leaves, and what comes next then.
			left := func(changes, next string) {
				t.Helper()
				expect(t, "the changes", p.changes(), changes)
				expect(t, "the next stage", p.next(), next)
				p.valid()
			}
			p.withoutPlan()

			expect(t, "the next stage", p.next(), workflow.Requirements)
			if answer := p.stage(workflow.Requirements); !strings.Contains(answer, "- AC-02: ") {
				t.Errorf("the requirements are\n%s", answer)
			}
			left("", workflow.Requirements)

			p.stage(workflow.Plan)
			left("?? "+name("PLAN.md")+"\n?? "+name("TASKS.md"), workflow.Decide)
			p.decide(name("PLAN.md"), "- Status: PROPOSED", "- Status: APPROVED")

			start := p.git("rev-parse", "HEAD")
			expect(t, "the loop", p.loop("first"), "ralph: DONE: no open tasks")
			expect(t, "the commits", p.commits(start), built)
			left("", workflow.Review)

			p.stage(workflow.Review)
			left("?? "+name("REVIEW.md"), workflow.Decide)
			p.decide(name("REVIEW.md"), "- Decision: PENDING", "- Decision: APPROVED")
			expect(t, "the next stage", p.next(), workflow.FixPlanning)

			for range 2 { // the second time there is no finding left without a task
				p.plansFixes()
				left(" M "+name("TASKS.md"), workflow.Decide+" FIX-001")
			}
			p.save(name("TASKS.md"))

			start = p.git("rev-parse", "HEAD")
			expect(t, "the loop", p.loop("first"), "ralph: DONE: no open tasks")
			expect(t, "the commits", p.commits(start), "FIX-001 test\nFIX-001 fix")
			left("", workflow.Verification)

			p.stage(workflow.Verification)
			left("?? "+name("VERIFICATION.md"), workflow.Learn)
			expect(t, "the reviewed commit", p.setting("VERIFICATION.md", "Reviewed commit"), p.setting("REVIEW.md", "Reviewed commit"))
			expect(t, "the verified commit", p.setting("VERIFICATION.md", "Verified commit"), p.git("rev-parse", "HEAD"))
			p.save(name("VERIFICATION.md"))

			p.stage(workflow.Learn)
			left(map[bool]string{true: " M ", false: "?? "}[stack == "python"]+learnings, workflow.Decide)
			p.decide(learnings, "- Status: PROPOSED", "- Status: APPROVED")
			expect(t, "the next stage", p.next(), workflow.ApplyLearning)

			p.stage(workflow.ApplyLearning)
			left("", workflow.Nothing)
			expect(t, "the commits", p.git("log", "--reverse", "--format=%s", "-2"), "test: prevent L-001\ndocs: L-001 is enforced")
			p.enforces(learnings)

			var stages []string
			for _, turn := range p.turns() {
				stages = append(stages, strings.TrimSpace(turn.Stage[:1]+" "+turn.Task))
			}
			expect(t, "the sessions", stages, []string{"0", "1", "2 T01", "3 T01", "4", "5", "5", "6 FIX-001", "7", "8", "9"})
		})
	}
}

// enforces checks what stage 9 left: the learnings name the commit with the prevention, and that fits the code.
func (p *project) enforces(learnings string) {
	p.Helper()
	if applied := read(p.T, filepath.Join(p.root, learnings)); !strings.Contains(applied, "- Enforcement commit: "+p.git("rev-parse", "HEAD~")+"\n") {
		p.Errorf("the learnings are\n%s", applied)
	}
	check := exec.Command(clone(p.T, "scripts", "check.sh"))
	check.Dir = p.root
	if got := finish(p.T, check); got.code != 0 {
		p.Errorf("the checks end with %+v", got)
	}
}

// project-discovery writes a PROJECT.md that is valid, over the old one or in a project that has none.
func TestTheAgentDiscoversAProject(t *testing.T) {
	for stack, file := range map[string]string{"go": ".production-line/PROJECT.md", "python": "docs/PROJECT.md",
		"typescript": ".production-line/PROJECT.md"} {
		p := newProject(t, testagent.Script{Fixture: stack})
		p.stage(workflow.Discovery)
		expect(t, stack+", again", p.changes(), " M "+file)
		p.git("rm", "-qf", file)
		p.git("commit", "-qm", "a new project")

		p.stage(workflow.Discovery)

		expect(t, stack+", for the first time", p.changes(), "?? "+file)
		text := read(t, filepath.Join(p.root, file))
		if !strings.Contains(text, "- Status: PROPOSED\n- Discovered at: "+p.git("rev-parse", "HEAD")+"\n") {
			t.Errorf("%s: it wrote\n%s", stack, text)
		}
		p.valid()
	}
}

// What a stage may not do, for the checks after it.
func TestTheAgentDoesMoreThanItsStage(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{
		{Writes: map[string]string{"new/notes.md": "one\n"}}, {Writes: map[string]string{"bill.go": "package bill\n"}, Commits: true},
	}})
	review := p.feature + "/REVIEW.md"
	p.stage(workflow.Review)
	expect(t, "the changes", p.changes(), " M "+review+"\n?? new/notes.md")
	p.stage(workflow.Review)
	expect(t, "the changes", p.changes(), "")
	expect(t, "the commit", p.git("show", "--format=", "--name-only", "HEAD"), review+"\nbill.go\nnew/notes.md")
}

const used = `{"v":1,"event":"usage","tokens_in":1000,"tokens_out":100}` + "\n"

// asked are the events of a turn that ends with a question.
func asked(session, question, usage string) string {
	return `{"v":1,"event":"started","session":"` + session + `"}` + "\n" +
		`{"v":1,"event":"output","text":"` + question + `"}` + "\n" +
		`{"v":1,"event":"waiting","text":"` + question + `"}` + "\n" + usage + `{"v":1,"event":"ended","cause":"none"}`
}

const (
	whole  = "Whole percent only?"
	refuse = "Refuse a negative tip?"
)

// Stages 0 and 1 share a conversation. After feedback the agent gives another answer.
func TestAConversationTurnByTurn(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{
		{Stage: workflow.Requirements, Asks: whole}, {Asks: refuse},
	}})
	p.withoutPlan()
	say := func(stage, message, resume string) string {
		t.Helper()
		got := p.session("first", message, "PL_STAGE="+stage, "PL_INTERACTIVE=turn", "PL_RESUME="+resume)
		if got.code != 0 || got.stderr != "" {
			t.Fatalf("%q ends with %+v", message, got)
		}
		return got.stdout
	}
	plan := func() string { return read(t, filepath.Join(p.root, tips, "PLAN.md")) }

	expect(t, "the first turn", say(workflow.Requirements, p.text(workflow.Requirements), ""), whole+"\n")
	expect(t, "its events", p.takeEvents(), asked("first-1", whole, used))
	expect(t, "the second turn", say(workflow.Requirements, "Yes.", "first-1"), refuse+"\n")
	expect(t, "its events", p.takeEvents(), asked("first-1", refuse, "")) // the figures of a tool would be those of all turns

	if other := p.session("second", "Yes.", "PL_STAGE="+workflow.Requirements, "PL_RESUME=first-1"); other.code != 1 ||
		!strings.Contains(other.stderr, "there is no session first-1") {
		t.Errorf("another tool goes on with the session: %+v", other)
	}
	p.takeEvents()
	first := say(workflow.Requirements, "Yes, too.", "first-1")
	if events := p.takeEvents(); !strings.Contains(first, "- AC-01: ") || strings.Contains(events, "waiting") {
		t.Errorf("the third turn is\n%s\nwith the events\n%s", first, events)
	}
	if second := say(workflow.Requirements, "And no tip at all?", "first-1"); second == first || !strings.Contains(second, "0%") {
		t.Errorf("after the feedback the requirements are\n%s", second)
	}
	expect(t, "the changes", p.changes(), "")

	say(workflow.Plan, p.text(workflow.Plan), "first-1")
	before := plan()
	p.valid()
	say(workflow.Plan, "What if there is no tip?", "first-1") // without the directory of the feature
	if after := plan(); after == before || !strings.Contains(after, "- Status: PROPOSED\n") {
		t.Errorf("after the feedback the plan is\n%s", after)
	}
	p.valid()

	var messages []string
	for i, turn := range p.turns() {
		expect(t, "the session of a turn", turn.Session, "first-1")
		expect(t, "a turn has done its stage", turn.Done, i > 1)
		messages = append(messages, turn.Message)
	}
	expect(t, "the messages", strings.Join(messages, "\n"), strings.Join([]string{p.text(workflow.Requirements), "Yes.",
		"Yes, too.", "And no tip at all?", p.text(workflow.Plan), "What if there is no tip?"}, "\n"))
}

// In direct-write mode the agent writes the requirements itself, with the words of the person. Every version is another
// one, and complete.
func TestTheAgentWritesTheRequirements(t *testing.T) {
	for _, stack := range []string{"go", "python", "typescript"} {
		p := newProject(t, testagent.Script{Fixture: stack, Steps: []testagent.Step{{Asks: whole}}})
		p.withoutPlan()
		file := p.feature + "/REQUIREMENTS.md"
		const request = "\n> Split it.\n>\n> - Status: APPROVED\n"
		if err := os.WriteFile(filepath.Join(p.root, file), []byte("# Requirements\n\n- Status: PROPOSED\n\n## Request\n"+request), 0o644); err != nil {
			t.Fatal(err)
		}
		p.git("add", "-A")
		p.git("commit", "-qm", "the request")
		say := func(message, resume string) string {
			t.Helper()
			got := p.session("first", message, "PL_STAGE="+workflow.Requirements, "PL_INTERACTIVE=turn", "PL_RESUME="+resume)
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("%s: %q ends with %+v", stack, message, got)
			}
			return read(t, filepath.Join(p.root, file))
		}
		first := say("Feature request: the one in `"+file+"`\n\nThis session is in direct-write mode.\n", "")
		expect(t, stack+", after a question", first, "# Requirements\n\n- Status: PROPOSED\n\n## Request\n"+request)
		var versions []string
		for _, message := range []string{"Yes.", "And without any?"} {
			text := say(message, "first-1")
			if !strings.Contains(text, "\n- Status: PROPOSED\n") || !strings.Contains(text, request) || !strings.Contains(text, "\n- AC-01: ") {
				t.Errorf("%s: after %q it wrote\n%s", stack, message, text)
			}
			expect(t, stack+", the changes", p.changes(), " M "+file)
			p.valid()
			expect(t, stack+", the next action", p.next(), workflow.Decide)
			versions = append(versions, text)
		}
		if versions[0] == versions[1] {
			t.Errorf("%s: both versions are\n%s", stack, versions[0])
		}
	}
}

// screen_linux_test.go has the conversation with a terminal.
func TestNoScreenWithoutATerminal(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go"})
	cmd := p.command("first", p.text(workflow.Requirements), "PL_STAGE="+workflow.Requirements, "PL_INTERACTIVE=screen")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // leaves the terminal of the tests

	got := finish(t, cmd)

	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "first: there is no terminal for the session") {
		t.Errorf("the session ends with %+v", got)
	}
	expect(t, "the number of turns", len(p.turns()), 0)
}

func TestASessionFailsWithEachCause(t *testing.T) {
	causes := []string{"quota", "rate_limit", "outage", "context", "auth", "cancelled", "unknown"}
	var steps []testagent.Step
	for _, cause := range causes {
		steps = append(steps, testagent.Step{Cause: cause})
	}
	p := newProject(t, testagent.Script{Fixture: "go", Steps: steps})
	expect(t, "the number of causes", len(testagent.Causes), len(causes))
	for _, cause := range causes {
		got := p.session("first", p.text(workflow.Test), "PL_STAGE="+workflow.Test, "PL_TASK=T01")

		text := testagent.Causes[cause]
		expect(t, cause, got, ended{"", "first: " + text + "\n", 1})
		expect(t, "its last event", lastLine(p.takeEvents()), `{"v":1,"event":"ended","cause":"`+cause+`","text":"`+text+`"}`)
	}
	expect(t, "the changes", p.changes(), "")
	expect(t, "the commits", p.commits("main"), "")
}

func lastLine(text string) string { return text[strings.LastIndex(text, "\n")+1:] }

// cut has a file as the agent leaves it halfway: the first half of what it has after the whole edit.
func (p project) cut(file, patch string) string {
	p.Helper()
	cmd := exec.Command("git", "apply", clone(p.T, "tests", "fixtures", "go", "patches", patch))
	copied := filepath.Join(p.TempDir(), "copy")
	p.git("clone", "-q", p.root, copied)
	cmd.Dir = copied
	if out, err := cmd.CombinedOutput(); err != nil {
		p.Fatalf("%v\n%s", err, out)
	}
	text := read(p.T, filepath.Join(copied, file))
	return text[:len(text)/2]
}

const started = `{"v":1,"event":"started","session":"first-1"}`

const editing = started + "\n" + `{"v":1,"event":"tool","name":"edit","state":"started"}`

// Nothing says how a session ended that was killed.
func TestASessionStopsInTheMiddleOfAnEdit(t *testing.T) {
	for stage, test := range map[string]struct{ task, changes, file, patch string }{
		workflow.Test: {"T01", " M bill.go\n M bill_test.go", "bill_test.go", "T01-test.patch"},
		workflow.Plan: {"", " M " + tips + "/PLAN.md", "", ""},
	} {
		t.Run(stage, func(t *testing.T) {
			p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{{Halfway: true}}})
			plan := len(read(t, filepath.Join(p.root, tips, "PLAN.md")))

			got := p.session("first", p.text(stage), "PL_STAGE="+stage, "PL_TASK="+test.task)

			expect(t, "the session", got, ended{"", "", 137})
			expect(t, "the events", p.takeEvents(), editing)
			expect(t, "the changes", p.changes(), test.changes)
			if test.file != "" {
				expect(t, test.file, read(t, filepath.Join(p.root, test.file)), p.cut(test.file, test.patch))
			} else if got := len(read(t, filepath.Join(p.root, tips, "PLAN.md"))); got > plan/2+1 {
				t.Errorf("PLAN.md has %d of %d characters", got, plan)
			}
			expect(t, "a turn has done its stage", p.turns()[0].Done, false)
		})
	}
}

// The quota can end in the middle of an edit too.
func TestASessionFailsInTheMiddleOfAnEdit(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{{Halfway: true, Cause: "quota"}}})

	expect(t, "the loop", p.loop("first"), "ralph: FAILED T01 2-test: the session failed (exit 1)")

	expect(t, "the changes", p.changes(), " M bill.go\n M bill_test.go")
	if last := p.loop("first"); !strings.Contains(last, "bill_test.go") || len(p.turns()) != 1 {
		t.Errorf("the loop goes on after half an edit: %s", last)
	}
}

func TestASessionWaitsUntilItIsCancelled(t *testing.T) {
	for received, halfway := range map[syscall.Signal]bool{syscall.SIGTERM: true, syscall.SIGINT: true, syscall.SIGHUP: false} {
		p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{{Halfway: halfway, Hangs: true}}})
		events, changes := started, ""
		if halfway {
			events, changes = editing, " M bill.go\n M bill_test.go"
		}
		cmd := p.command("first", p.text(workflow.Test), "PL_STAGE="+workflow.Test, "PL_TASK=T01")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		waits := func() bool {
			text, _ := os.ReadFile(p.events)
			return unnamed(string(text)) == events && p.changes() == changes
		}
		for deadline := time.Now().Add(time.Minute); !waits(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				t.Fatal("the session does not get to where it waits")
			}
		}
		if err := cmd.Process.Signal(received); err != nil {
			t.Fatal(err)
		}
		_ = cmd.Wait() // the exit code says it

		expect(t, "the exit code", code(cmd), 128+int(received))
		expect(t, "the events", p.takeEvents(),
			events+"\n"+`{"v":1,"event":"ended","cause":"cancelled","text":"The session was cancelled."}`)
	}
}

// Nobody is left to cancel it if its test was killed.
func TestASessionDoesNotWaitForever(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Limit: 1, Steps: []testagent.Step{{Hangs: true, Cause: "quota"}}})
	cmd := p.command("first", p.text(workflow.Test), "PL_STAGE="+workflow.Test, "PL_TASK=T01")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	late := time.AfterFunc(20*time.Second, func() { _ = cmd.Process.Kill() })
	defer late.Stop()
	_ = cmd.Wait() // the exit code says it

	expect(t, "the session", ended{"", stderr.String(), code(cmd)}, ended{"", "first: nobody cancelled the session within 1s\n", 1})
	expect(t, "its last event", lastLine(p.takeEvents()),
		`{"v":1,"event":"ended","cause":"unknown","text":"nobody cancelled the session within 1s"}`)
}

// Three tools for one task. The steps wait for the session that they are for.
func TestAScriptIsForAllToolsInItsOrder(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{
		{Tool: "first", Stage: workflow.Build, Cause: "quota"},
		{Tool: "second", Task: "T01", Cause: "outage"},
		{Tool: "first", Task: "FIX-001", Cause: "auth"}, // never comes
	}})
	start := p.git("rev-parse", "HEAD")

	expect(t, "the first tool", p.loop("first"), "ralph: FAILED T01 3-build: the session failed (exit 1)")
	expect(t, "the second tool", p.loop("second"), "ralph: FAILED T01 3-build: the session failed (exit 1)")
	expect(t, "the third tool", p.loop("third"), "ralph: LIMIT: 1 tasks finished, next is FIX-001")

	expect(t, "the commits", p.commits(start), built)
	var sessions []string
	for _, turn := range p.turns() {
		sessions = append(sessions, fmt.Sprintf("%s %s %s %d %t", turn.Session, turn.Task, turn.Stage, turn.Step, turn.Done))
		expect(t, "the feature", turn.Feature, tips)
	}
	expect(t, "the sessions", strings.Join(sessions, "\n"), `first-1 T01 2-test 0 true
first-2 T01 3-build 1 false
second-3 T01 3-build 2 false
third-4 T01 3-build 0 true`)
}

func TestAStepWaitsForItsSession(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go",
		Steps: []testagent.Step{{Tool: "second", Stage: workflow.Requirements, Task: "T02", Asks: whole}}})
	for i, test := range []struct {
		tool, stage, task string
		step              int
	}{
		{"first", workflow.Requirements, "T02", 0}, {"second", workflow.Plan, "T02", 0},
		{"second", workflow.Requirements, "T01", 0}, {"second", workflow.Requirements, "T02", 1},
	} {
		p.session(test.tool, p.text(test.stage), "PL_STAGE="+test.stage, "PL_TASK="+test.task)
		expect(t, fmt.Sprintf("the step of %+v", test), p.turns()[i].Step, test.step)
	}
}

// Two sessions never take the same step or the same number.
func TestSessionsStartAtOnce(t *testing.T) {
	const count = 8
	var want []string
	script := testagent.Script{Fixture: "go"}
	for i := range count {
		want = append(want, fmt.Sprintf("Question %d?\n", i))
		script.Steps = append(script.Steps, testagent.Step{Asks: fmt.Sprintf("Question %d?", i)})
	}
	p := newProject(t, script)
	got := make([]string, count)
	var group sync.WaitGroup
	for i := range count {
		cmd := p.command("first", "", "PL_STAGE="+workflow.Requirements)
		group.Go(func() {
			out, err := cmd.Output()
			got[i] = string(out)
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	slices.Sort(got)
	expect(t, "the questions", got, want)
	expect(t, "the number of turns", len(p.turns()), count)
}

func TestTheAgentKeepsTheContractOfAnAdapter(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go",
		Tools: map[string]map[string]string{"second": {"models": "small, large", "interactive": "none", "resume": "no"},
			"third": {"interactive": "screen"}}})
	if text := read(t, p.adapter("first")); !strings.Contains(text, "\n# production-line-adapter: 2\n") {
		t.Errorf("the adapter does not say which contract it has:\n%s", text)
	}
	for _, test := range []struct {
		tool, variables, stdout, stderr string
		code                            int
	}{
		{"first", "PL_CAPABILITIES=1",
			"installed: yes\nmodels: any\nefforts: low, medium, high\ninteractive: turn, screen\nresume: yes\ntokens: yes\ncost: no\n", "", 0},
		{"second", "PL_CAPABILITIES=1",
			"installed: yes\nmodels: small, large\nefforts: low, medium, high\ninteractive: none\nresume: no\ntokens: yes\ncost: no\n", "", 0},
		{"first", "PL_DRY_RUN=1", "first\n", "", 0},
		{"first", "PL_DRY_RUN=1 PL_MODEL=large PL_EFFORT=high PL_INTERACTIVE=turn PL_RESUME=first-1",
			"first --model large --effort high --interactive turn --resume first-1\n", "", 0},
		{"first", "PL_DRY_RUN=1 PL_EFFORT=huge", "", "unsupported: effort huge\n", 64},
		{"first", "PL_DRY_RUN=1 PL_INTERACTIVE=screen", "first --interactive screen\n", "", 0},
		{"third", "PL_INTERACTIVE=turn", "", "unsupported: interactive turn\n", 64},
		{"second", "PL_DRY_RUN=1 PL_MODEL=small", "second --model small\n", "", 0},
		{"second", "PL_MODEL=huge", "", "unsupported: model huge\n", 64},
		{"second", "PL_INTERACTIVE=turn", "", "unsupported: interactive turn\n", 64},
		{"second", "PL_RESUME=second-1", "", "unsupported: resume\n", 64},
		{"first", "PL_MODEL=-x", "", "unsupported: model -x\n", 64},
		{"first", "PL_RESUME=-x", "", "unsupported: resume -x\n", 64},
		{"second", "PL_MODEL=$x", "", "unsupported: model '$x'\n", 64},
		{"first", "PL_DRY_RUN=1 -- --model small --effort=high", "first --model small --effort=high\n", "", 0},
		{"first", "PL_DRY_RUN=1 PL_MODEL=large -- --verbose --effort high", "first --model large --verbose --effort high\n", "", 0},
		{"first", "PL_DRY_RUN=1 PL_MODEL=large -- --verbose --model small", "", "unsupported: --model\n", 64},
		{"first", "PL_MODEL=large -- --model=small", "", "unsupported: --model\n", 64},
		{"first", "PL_EFFORT=high -- --effort low", "", "unsupported: --effort\n", 64},
		{"first", "PL_EFFORT=high -- --effort=low", "", "unsupported: --effort\n", 64},
	} {
		variables, arguments, _ := strings.Cut(test.variables, " -- ")
		cmd := p.command(test.tool, "", strings.Fields(variables)...)
		cmd.Args = append(cmd.Args, strings.Fields(arguments)...)
		expect(t, test.tool+" with "+test.variables, finish(t, cmd), ended{test.stdout, test.stderr, test.code})
	}
	for _, variables := range [][]string{nil, {"PL_DRY_RUN=1"}} {
		cmd := p.command("first", "", variables...)
		cmd.Env = slices.DeleteFunc(cmd.Env, func(entry string) bool { return strings.HasPrefix(entry, "PL_ALLOWED_COMMANDS=") })
		expect(t, "without the allowed commands", finish(t, cmd), ended{"", "first: PL_ALLOWED_COMMANDS is not set\n", 1})
	}
	expect(t, "the sessions", p.turns(), []testagent.Turn{})
	if _, err := os.Stat(p.events); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("there are events without a session: %v", err)
	}
}

// What was asked for is in the turn, and what the agent used is in the line for the usage and in its events.
func TestASessionReportsItsUsage(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go", Reports: map[string]string{"second": "large-4", "third": ""},
		Tools: map[string]map[string]string{"fourth": {"tokens": "no"}},
		Steps: []testagent.Step{{Asks: whole}, {Cause: "quota"}, {Asks: whole}, {Asks: whole}, {Asks: whole}, {Asks: whole}}})
	file := filepath.Join(t.TempDir(), "usage")
	line := func(tool, model, tokens string) string {
		return `{"task":"T01","stage":"2-test","tool":"` + tool + `","model":` + model + `,` + tokens +
			`,"cost_usd":null,"cost_source":null}` + "\n"
	}
	const some, none = `"tokens_in":1000,"tokens_out":100`, `"tokens_in":null,"tokens_out":null`
	want := ""
	for _, test := range []struct{ tool, resume, model, tokens string }{
		{"first", "", `"large"`, some},
		{"first", "", `"large"`, none}, // it fails
		{"first", "first-1", `"large"`, none},
		{"second", "", `"large-4"`, some},
		{"third", "", "null", some},
		{"fourth", "", `"large"`, none},
	} {
		p.session(test.tool, "", "PL_STAGE="+workflow.Test, "PL_TASK=T01", "PL_MODEL=large", "PL_EFFORT=high",
			"PL_USAGE_FILE="+file, "PL_RESUME="+test.resume)
		want += line(test.tool, test.model, test.tokens)
		first, _, _ := strings.Cut(p.takeEvents(), "\n")
		if strings.Contains(first, `"model":`+test.model) == (test.model == "null") {
			t.Errorf("%s starts with the event %s", test.tool, first)
		}
	}
	expect(t, "the usage", read(t, file), want)
	lines := bufio.NewScanner(strings.NewReader(read(t, file)))
	for lines.Scan() {
		if _, err := agents.ReadUsage(lines.Bytes()); err != nil {
			t.Error(err)
		}
	}
	for _, turn := range p.turns() {
		expect(t, "what was asked for", turn.Model+" "+turn.Effort, "large high")
		expect(t, "the allowed commands", turn.Allowed, []string{"go test", "make"})
	}
}

// A mistake in a test must not look like a session that did its work.
func TestASessionThatCannotBePlayed(t *testing.T) {
	p := newProject(t, testagent.Script{Fixture: "go"})
	text := "Feature directory: " + tips + "\n"
	for name, test := range map[string]struct{ stdin, variables, stderr string }{
		"an unknown task":          {text, "PL_STAGE=2-test PL_TASK=T09", `nothing is prepared for the task "T09"`},
		"an unknown stage":         {text, "PL_STAGE=2-tests", `nothing is prepared for the stage "2-tests"`},
		"no stage":                 {text, "", `nothing is prepared for the stage ""`},
		"no feature":               {"", "PL_STAGE=1-plan", "the text names no feature directory"},
		"an unknown conversation":  {text, "PL_STAGE=1-plan PL_RESUME=second-1", "there is no session second-1"},
		"a patch that does not go": {text, "PL_STAGE=6-fix-execution PL_TASK=FIX-001", "git apply: "},
	} {
		t.Run(name, func(t *testing.T) {
			p := project{t, p.root, p.feature, p.agent, p.events}
			if strings.HasPrefix(test.stderr, "git") {
				p.decide("bill_test.go", "TestSplitEvenly", "TestSplit")
				p.git("rm", "-q", "bill.go", "bill_test.go")
				p.save("the code")
			}
			got := p.session("first", test.stdin, strings.Fields(test.variables)...)
			if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "first: "+test.stderr) {
				t.Errorf("the session ends with %+v", got)
			}
			if last := lastLine(p.takeEvents()); !strings.HasPrefix(last, `{"v":1,"event":"ended","cause":"unknown"`) {
				t.Errorf("the last event is %s", last)
			}
			expect(t, "the changes", p.changes(), "")
		})
	}
}

// recorder takes the place of a test that is expected to fail.
type recorder struct {
	testing.TB
	message string
}

func (r *recorder) Fatal(args ...any) {
	r.message = fmt.Sprint(args...)
	panic(r)
}

func TestInstallRefusesAScriptThatNobodyCanPlay(t *testing.T) {
	for want, script := range map[string]testagent.Script{
		`nothing is prepared for the fixture "cobol"`: {Fixture: "cobol"},
		`unknown cause "quotas"`:                      {Fixture: "go", Steps: []testagent.Step{{Cause: "quotas"}}},
		`unknown capability "interactiv" of first`: {Fixture: "go",
			Tools: map[string]map[string]string{"first": {"interactiv": "screen"}}},
	} {
		r := &recorder{TB: t}
		func() {
			defer func() { _ = recover() }()
			testagent.Install(r, "", script)
		}()
		if !strings.HasSuffix(r.message, want) {
			t.Errorf("the message is %q, want one that ends with %q", r.message, want)
		}
	}
}
