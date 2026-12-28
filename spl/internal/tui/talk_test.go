package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	requirementsFile = tips + "/REQUIREMENTS.md"

	wish  = "Split a tip."
	whole = "Whole percent only?"

	toTalk    = "enter opens the conversation"
	canDecide = "enter decide"
	manyTurns = "there are %d turns"
)

// planned is the Go fixture with a new feature, and with an agent that plays these steps. The person sits at a terminal.
func planned(t *testing.T, rules string, script testagent.Script) (project string, agent testagent.Agent) {
	t.Helper()
	clone, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	script.Fixture, script.Limit = "go", 60
	project, agent = testrepo.New(t, "go"), testagent.Install(t, program, script)
	framework := t.TempDir()
	for _, part := range []string{"scripts", "prompts", "skills", "templates", "production-line.md"} {
		if err := os.Symlink(filepath.Join(clone, part), filepath.Join(framework, part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Dir(agent.Adapter(t, "first")), filepath.Join(framework, "adapters")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPL_FRAMEWORK_DIR", framework)
	t.Setenv("HOME", t.TempDir()) // the person who runs the tests can have a default route
	atTerminal(t)
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, ".production-line/RUN.md", "# Run\n\n## Routing\n\n"+rules)
	git(t, project, "rm", "-qr", tips)
	commit(t, project, "docs: a new feature")
	if err := os.MkdirAll(filepath.Join(project, tips), 0o755); err != nil {
		t.Fatal(err)
	}
	return project, agent
}

const toTheAgent = "- Planning: first, large, high\n"

func newFeature(t *testing.T, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	return planned(t, toTheAgent, testagent.Script{Steps: steps})
}

// talks opens the conversation of the feature.
func talks(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	contains(t, p.screen(), "0-requirements", toTalk)
	p.press(enter)
	contains(t, p.screen(), "tips · 0-requirements · first")
	return p
}

// says types a text and sends it. The answer is there after that.
func (p *person) says(text string) {
	p.Helper()
	p.write(text)
	p.press(ctrlS)
}

// begins presses a key, and stops before the answer of the agent. What it returns waits for that.
func (p *person) begins(key tea.KeyPressMsg) (answer tea.Cmd) {
	p.Helper()
	app, starts := p.app.Update(key)
	if starts == nil {
		p.Fatalf("the key does not start the agent:\n%s", p.screen())
	}
	app, answer = app.Update(starts())
	if p.app = app; answer == nil {
		p.Fatalf("the agent does not work:\n%s", p.screen())
	}
	return answer
}

func turns(t *testing.T, agent testagent.Agent) []testagent.Turn {
	t.Helper()
	found, err := agent.Turns()
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestTalkViews(t *testing.T) {
	for name, keys := range map[string]func(p *person){
		"start":  func(*person) {},
		"answer": func(p *person) { p.says(wish) },
		"write":  func(p *person) { p.says(wish); p.press(enter); p.write("Yes, and\nno more.") },
		"decide": func(p *person) { p.says(wish); p.press(enter); p.says("Yes.") },
		"works":  func(p *person) { p.write(wish); p.begins(ctrlS) },
		"help":   func(p *person) { p.press(escape, help) },
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				project, _ := planned(t, "- Planning: first, large, high; first, small, low\n",
					testagent.Script{Steps: []testagent.Step{{Asks: whole}}})
				p := use(t, project, size)
				p.press(enter)
				keys(p)
				golden.RequireEqual(t, withoutSHAs(p.screen()))
				p.press(escape, letter('q'))
			})
		}
	}
}

// Two questions, a decision about the requirements, changes to them and a plan, without leaving the screen.
func TestPlanInOneConversation(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole}, testagent.Step{Asks: "Refuse a negative tip?"})
	p := talks(t, project, sizes[1])
	contains(t, p.screen(), "first (planning), large (planning), high (planning)", "What should be built?")
	p.says(wish)
	contains(t, p.screen(), "│ "+wish, whole, "enter answer")
	contains(t, text(t, project, requirementsFile), "## Request\n\n> "+wish+"\n")
	p.press(enter)
	p.says("Yes. I approve it all.")
	contains(t, p.screen(), "Yes. I approve it all.", "Refuse a negative tip?")
	p.press(enter)
	p.says("Yes.")
	contains(t, p.screen(), "REQUIREMENTS.md is there. Read it and decide", canDecide)

	p.press(enter)
	contains(t, p.screen(), "the requirements of tips", "c revise")
	p.press(letter('c'))
	p.says("In cents.")
	contains(t, p.screen(), "request changes to the requirements", canDecide)
	p.press(enter, letter('a'))
	contains(t, p.screen(), "tips · 1-plan · first", "The agent goes on with 1-plan", "PLAN.md is there. Read it and decide")
	p.press(enter)
	contains(t, p.screen(), "the plan of tips")
	p.press(letter('a'))
	contains(t, p.screen(), "2-test T01", "docs: approve the plan of tips")
	lacks(t, p.screen(), "Your request")

	had := turns(t, agent)
	if len(had) != 5 {
		t.Fatalf(manyTurns, len(had))
	}
	contains(t, had[3].Message, "I ask for changes to `"+requirementsFile+"`", "In cents.")
	contains(t, had[4].Message, "\n# Stage 1 — ")
	for _, one := range had {
		if one.Session != "first-1" || one.Interactive != "turn" {
			t.Errorf("a turn is %+v", one)
		}
	}
}

// The person decides if the agent goes on after that.
func TestARejectionInAConversation(t *testing.T) {
	project, agent := newFeature(t)
	p := talks(t, project, sizes[0])
	p.says(wish)
	p.press(enter, letter('r'))
	p.says("Another feature first.")
	contains(t, p.screen(), "enter go on")
	if had := turns(t, agent); len(had) != 1 {
		t.Fatalf(manyTurns, len(had))
	}
	p.press(enter)
	contains(t, turns(t, agent)[1].Message, "I reject `"+requirementsFile+"`", "Another feature first.")

	// A decision from the home screen gets into the same conversation.
	p.press(escape, enter, letter('r'))
	p.says("Not now.")
	contains(t, p.screen(), toTalk)
	p.press(enter)
	contains(t, p.screen(), "enter go on")
	p.press(enter)
	last := turns(t, agent)[2]
	contains(t, last.Message, "I reject `"+requirementsFile+"`", "Not now.")
	if last.Session != "first-1" {
		t.Errorf("the turn is one of the conversation %s", last.Session)
	}
}

// The agent goes on behind the home screen, and enter shows it again.
func TestTheAgentGoesOnWithoutItsScreen(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[1])
	p.write(wish)
	answer := p.begins(ctrlS)
	contains(t, p.screen(), "The agent works…")
	lacks(t, p.screen(), "enter answer", "ctrl+s")
	p.press(enter) // there is nothing to do yet
	p.press(letter('w'))
	p.write("One more")
	p.press(ctrlS) // it works, so the text waits
	contains(t, p.screen(), "┃ One more")
	p.press(escape, escape)
	contains(t, p.screen(), "The agent works on "+tips+". enter shows it.")
	p.press(enter)
	contains(t, p.screen(), "The agent works…")
	p.press(escape)
	p.run(answer)
	contains(t, p.screen(), "there are no acceptance criteria")
	lacks(t, p.screen(), "The agent works")
	p.press(enter)
	contains(t, p.screen(), whole)
	p.press(enter)
	contains(t, p.screen(), "┃ One more")
	p.press(ctrlS)
	if had := turns(t, agent); len(had) != 2 || had[1].Message != "One more" {
		t.Errorf("the turns are %+v", had)
	}
}

// Nobody would hear the agent after the end of spl.
func TestTheEndStopsTheAgent(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Hangs: true})
	s := open(t, project, sizes[1], toTalk)
	s.press(enter)
	s.waitFor("What should be built?")
	s.app.Type(wish)
	s.press(ctrlS)
	s.waitFor("The agent works")
	s.press(ctrlC)
	s.last()
}

// Nobody knows if the agent has read the message, so it is there to send it again.
func TestAMessageThatMayBeLost(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole}, testagent.Step{Cause: "outage"})
	p := talks(t, project, sizes[1])
	p.says(wish)
	p.press(enter)
	p.says("Only whole ones.")
	contains(t, p.screen(), "✗ outage: The service is not available.", "enter answer")
	p.press(enter)
	contains(t, p.screen(), "┃ Only whole ones.")
	p.press(ctrlS)
	contains(t, p.screen(), canDecide)
	if had := turns(t, agent); len(had) != 3 || had[2].Message != "Only whole ones." {
		t.Errorf("the turns are %+v", had)
	}
}

func TestATurnThatCannotStart(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[1])
	p.says(wish)
	write(t, project, ".production-line/PROJECT.md", "# Project\n")
	p.press(enter)
	p.says("Yes.")
	contains(t, p.screen(), "Problem", "PROJECT.md", "┃ Yes.")
	if had := turns(t, agent); len(had) != 1 {
		t.Errorf(manyTurns, len(had))
	}
}

func TestAConversationThatCannotOpen(t *testing.T) {
	project, _ := planned(t, toTheAgent, testagent.Script{Tools: map[string]map[string]string{"first": {"interactive": "none", "resume": "no"}}})
	p := use(t, project, sizes[0])
	p.press(enter)
	contains(t, p.screen(), "Error", "first", "esc back")
	lacks(t, p.screen(), "w write", "enter")
	p.press(letter('w'), enter, down, escape)
	contains(t, p.screen(), toTalk)
}

// The person knows before the first session that the agent takes the whole terminal.
func TestAnAgentWithItsOwnScreen(t *testing.T) {
	project, agent := planned(t, toTheAgent, testagent.Script{Tools: map[string]map[string]string{"first": {"interactive": "screen", "resume": "no"}}})
	p := talks(t, project, sizes[0])
	contains(t, p.screen(), "does not work turn by turn, so it gets the whole")
	if had := turns(t, agent); len(had) != 0 {
		t.Errorf("there are %d sessions already", len(had))
	}
}

func TestScrollAConversation(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: strings.Repeat("Why?\n", 60) + whole})
	p := talks(t, project, sizes[0])
	p.says(wish)
	lacks(t, p.screen(), whole) // a long answer is read from its start
	p.press(end)
	contains(t, p.screen(), whole)
	p.press(start)
	contains(t, p.screen(), "The agent", "first (planning)")
	p.press(tab)
	p.resize(sizes[1])
	contains(t, p.screen(), "You")
	p.press(pageDown, pageUp, up, down, backTab)
	for _, small := range []size{{1, 1}, {20, 3}, {60, 5}} {
		p.resize(small)
		p.app.View()
	}
}

// What the agent and the person write must not change the terminal.
func TestAConversationDoesNoHarm(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: "\x1b[2JWhy?\u202e"})
	p := talks(t, project, sizes[1])
	p.send(tea.PasteMsg{Content: "Split\x1b[2J it.\nAll."})
	p.press(ctrlS)
	contains(t, p.screen(), "?[2JWhy??", "All.")
	if strings.Contains(p.colored(), "\x1b[2J") {
		t.Error("the terminal gets a command")
	}
}
