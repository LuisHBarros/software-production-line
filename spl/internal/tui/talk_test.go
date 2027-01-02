package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	requirementsFile = tips + "/REQUIREMENTS.md"
	runFile          = ".production-line/RUN.md"

	wish  = "Split a tip."
	whole = "Whole percent only?"

	toTalk    = "enter opens the conversation"
	canDecide = "enter decide"
	manyTurns = "there are %d turns"
	stillOpen = "enter goes back to it"
)

// framework gives spl a framework whose adapters are those of an agent that plays this script, and no settings of the
// person who runs the tests.
func framework(t *testing.T, script testagent.Script) testagent.Agent {
	t.Helper()
	clone, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	script.Limit = 60
	agent, directory := testagent.Install(t, program, script), t.TempDir()
	// The loop finds the adapters beside its own directory, also behind a link.
	if err := os.CopyFS(filepath.Join(directory, "scripts"), os.DirFS(filepath.Join(clone, "scripts"))); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"prompts", "skills", "templates", "production-line.md"} {
		if err := os.Symlink(filepath.Join(clone, part), filepath.Join(directory, part)); err != nil {
			t.Fatal(err)
		}
	}
	agent.Adapter(t, "second")
	if err := os.Symlink(filepath.Dir(agent.Adapter(t, "first")), filepath.Join(directory, "adapters")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPL_FRAMEWORK_DIR", directory)
	for _, name := range []string{"GOCACHE", "GOMODCACHE"} { // which Go would look for in the new home
		cache, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(cache)))
	}
	t.Setenv("HOME", t.TempDir()) // the person who runs the tests can have a default route
	return agent
}

// planned is the Go fixture with a new feature, and with an agent that plays these steps. The person sits at a terminal.
func planned(t *testing.T, rules string, script testagent.Script) (project string, agent testagent.Agent) {
	t.Helper()
	script.Fixture = "go"
	return plannedFor(t, tips, rules, script)
}

// plannedFor is the same for the fixture of the script, where the feature has this directory.
func plannedFor(t *testing.T, feature, rules string, script testagent.Script) (project string, agent testagent.Agent) {
	t.Helper()
	project = testrepo.New(t, script.Fixture)
	agent = framework(t, script)
	atTerminal(t)
	git(t, project, "switch", "-q", "-c", "feature/"+filepath.Base(feature))
	write(t, project, runFile, "# Run\n\n## Routing\n\n"+rules)
	git(t, project, "rm", "-qr", feature)
	commit(t, project, "docs: a new feature")
	if err := os.MkdirAll(filepath.Join(project, feature), 0o755); err != nil {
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

// hearsLater waits for the answer at the end of the test, because a turn writes its files until then.
func (p *person) hearsLater(answer tea.Cmd) { p.Cleanup(func() { p.run(answer) }) }

// letsGo is how long a person takes to press a key anew. A key that comes again earlier is held down, and lets no agent start.
func letsGo() { time.Sleep(time.Second) }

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
		"works":  func(p *person) { p.write(wish); p.hearsLater(p.begins(ctrlS)) },
		"asks":   func(p *person) { p.write(wish); p.hearsLater(p.begins(ctrlS)); p.press(letter('x')) },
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

	// The home screen leads back to the conversation, and the decision is made there.
	p.press(escape)
	contains(t, p.screen(), "decide", stillOpen)
	lacks(t, p.screen(), "enter opens")
	p.press(enter)
	contains(t, p.screen(), canDecide)
	p.press(enter, letter('r'))
	p.says("Not now.")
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
	app, asks := p.app.Update(enter)
	if p.app = app; asks != nil {
		t.Error("spl asks the conversation something while the agent works")
	}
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

// hangs starts a turn that goes on until somebody cancels it. What it returns waits for its end.
func hangs(t *testing.T, project string, agent testagent.Agent) (p *person, answer tea.Cmd) {
	t.Helper()
	p = talks(t, project, sizes[0])
	p.write(wish)
	answer = p.begins(ctrlS)
	works(t, agent, 1)
	return p, answer
}

// works waits until the agent has the text of so many turns.
func works(t *testing.T, agent testagent.Agent, count int) {
	t.Helper()
	for range 200 {
		if len(turns(t, agent)) >= count {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the agent does not start")
}

const (
	asksForTheAgent = "Cancel the agent? " + asks
	agentWorks      = "The agent works"
	youCancelled    = "You cancelled the agent"
	cancelling      = "Cancelling the agent…"
)

// quits says if a key ends the app.
func (p *person) quits(key tea.KeyPressMsg) bool {
	p.Helper()
	app, cmd := p.app.Update(key)
	if p.app = app; cmd == nil {
		return false
	}
	_, ends := cmd().(tea.QuitMsg)
	return ends
}

// asksAfter fails if the app does not ask about the agent after a key.
func (p *person) asksAfter(key tea.KeyPressMsg) {
	p.Helper()
	if p.quits(key) {
		p.Fatal("the app ends without a question")
	}
	contains(p.T, p.screen(), asksForTheAgent)
}

// goesOnAfterNo presses a key that asks if the agent should be cancelled, and says no.
func (p *person) goesOnAfterNo(key tea.KeyPressMsg, before string) {
	p.Helper()
	p.asksAfter(key)
	p.press(letter('q'), enter) // no answer
	contains(p.T, p.screen(), asksForTheAgent)
	p.press(letter('n'))
	if got := p.screen(); got != before {
		p.Errorf("after no the screen is\n%s\nwant\n%s", got, before)
	}
}

// waitsForTheCancel presses the keys that could ask or end the app.
func (p *person) waitsForTheCancel() {
	p.Helper()
	for _, key := range []tea.KeyPressMsg{ctrlC, letter('q'), letter('x')} {
		if p.quits(key) {
			p.Errorf("%s ends the app while the agent is cancelled", key)
		}
		lacks(p.T, p.screen(), asks)
	}
}

// While the agent works no key ends the app or the turn without a question, and leaving the screen ends nothing.
func TestTheAgentIsCancelledAfterAQuestion(t *testing.T) {
	for name, test := range map[string]struct {
		before []tea.KeyPressMsg
		key    tea.KeyPressMsg
	}{
		"x":                           {nil, letter('x')},
		"q":                           {nil, letter('q')},
		"q on the home screen":        {[]tea.KeyPressMsg{escape}, letter('q')},
		"q in the metrics":            {[]tea.KeyPressMsg{escape, letter('m')}, letter('q')},
		"q in the help":               {[]tea.KeyPressMsg{help}, letter('q')},
		"Ctrl+C while a person types": {[]tea.KeyPressMsg{letter('w'), letter('q'), letter('x')}, ctrlC},
	} {
		t.Run(name, func(t *testing.T) {
			project, agent := newFeature(t, testagent.Step{Hangs: true, Leaves: true})
			p, answer := hangs(t, project, agent)
			p.press(test.before...)
			before := p.screen()
			lacks(t, before, asks)
			p.goesOnAfterNo(test.key, before)
			p.goesOnAfterNo(test.key, before) // it asks again
			p.press(test.key)
			stops := p.start(letter('y'))
			contains(t, p.screen(), "tips · 0-requirements · first", cancelling)
			p.waitsForTheCancel()
			p.run(stops)
			p.run(answer)
			contains(t, p.screen(), youCancelled, "press enter") // the request is in its file
			lacks(t, p.screen(), "your message is still there", cancelling, agentWorks, asks)
			if left := turns(t, agent)[0].Left; left == 0 || isAlive(left) {
				t.Errorf("the process %d of the agent goes on", left)
			}
			if got := outcomes(t, project); got != "CANCELLED cancelled" {
				t.Errorf("the record is %s", got)
			}
			expectFree(t, project)
		})
	}
}

// After a cancel the person goes on with the same message, or quits without a question.
func TestAfterACancelOfTheAgent(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole}, testagent.Step{Hangs: true})
	p := talks(t, project, sizes[1])
	p.says(wish)
	p.press(enter)
	p.write("Only whole ones.")
	answer := p.begins(ctrlS)
	contains(t, p.screen(), "x cancel")
	works(t, agent, 2)
	p.press(letter('x'))
	p.press(letter('y'))
	p.run(answer)
	contains(t, p.screen(), youCancelled, "your message is still there")
	lacks(t, p.screen(), "x cancel")
	p.press(letter('x'))
	lacks(t, p.screen(), asks)
	p.press(enter)
	contains(t, p.screen(), "┃ Only whole ones.")
	p.press(ctrlS)
	contains(t, p.screen(), canDecide)
	lacks(t, p.screen(), agentWorks, cancelling)
	if had := turns(t, agent); len(had) != 3 || had[2].Message != "Only whole ones." {
		t.Errorf("the turns are %+v", had)
	}
	if !p.quits(letter('q')) {
		t.Errorf("q does not end the app:\n%s", p.screen())
	}
}

// A turn can end by itself while the question is on the screen. Then there is nothing to cancel.
func TestTheQuestionGoesWithTheTurn(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[1])
	p.write(wish)
	answer := p.begins(ctrlS)
	p.press(letter('x'))
	contains(t, p.screen(), asksForTheAgent)
	for !strings.Contains(p.screen(), "Looking at the files") { // step by step until the turn is over
		msg := answer()
		p.app, answer = p.app.Update(msg)
	}
	lacks(t, p.screen(), asks)
	if !p.quits(letter('q')) {
		t.Errorf("q does not end the app while spl only looks at the files:\n%s", p.screen())
	}
	p.run(answer)
	p.press(letter('y'))
	contains(t, p.screen(), whole)
	lacks(t, p.screen(), cancelling, "You cancelled")
}

// spl reads a lot before the session starts. A cancel in that time comes in time.
func TestCancelBeforeTheAgentStarts(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[1])
	p.write(wish)
	starts := p.start(ctrlS)
	p.asksAfter(letter('q'))
	p.press(letter('y'))
	contains(t, p.screen(), cancelling)
	p.run(starts)
	contains(t, p.screen(), youCancelled, "┃ "+wish)
	lacks(t, p.screen(), "Problem", cancelling)
	if had := turns(t, agent); len(had) != 0 {
		t.Errorf(manyTurns, len(had))
	}
	p.press(ctrlS)
	contains(t, p.screen(), whole)
}

// What a person types about a decision stays, also if the agent that is cancelled works on something else.
func TestCancelTheAgentDuringADecision(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Hangs: true})
	git(t, project, "checkout", "-q", "HEAD^", "--", tips)
	write(t, project, requirementsFile, "# Requirements — tips\n\n- Status: PROPOSED\n\n## Request\n\n> Split a tip.\n")
	commit(t, project, "docs: new requirements")
	p := talks(t, project, sizes[0])
	letsGo()
	answer := p.begins(enter)
	works(t, agent, 1)
	p.press(escape, letter('f'), enter, enter)
	contains(t, p.screen(), "R-001", "a approve")
	before := p.screen()
	p.asksAfter(letter('q'))
	stops := p.start(letter('y'))
	contains(t, p.screen(), "R-001", cancelling)
	p.run(stops)
	p.run(answer)
	if got := p.screen(); got != before {
		t.Errorf("after the cancel the screen is\n%s\nwant\n%s", got, before)
	}
	p.press(escape)
	contains(t, p.screen(), "R-001")
	lacks(t, p.screen(), youCancelled) // that is on another screen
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
	contains(t, p.screen(), "does not work turn by turn, so it gets the whole", "What should be built?")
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
