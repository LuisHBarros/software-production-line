package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	planning = "- Planning: first, large, high\n"
	goPlan   = goTips + "/PLAN.md"
	goAsked  = goTips + "/REQUIREMENTS.md"

	request = "Split a tip.\n\n- Status: APPROVED"
	inFile  = "## Request\n\n> Split a tip.\n>\n> - Status: APPROVED\n"

	stage0 = "\n# Stage 0 — "
	stage1 = "\n# Stage 1 — "

	newOne      = "a new feature" // the commit before the conversation
	noPlan      = "there is no plan"
	waits       = "the Status is PROPOSED, not APPROVED"
	uncommitted = "the Status is APPROVED, but not in the last commit"

	whole  = "Whole percent only?"
	refuse = "Refuse a negative tip?"
	ready  = "Do you approve these requirements?"
)

// talk is a conversation about a new feature, with a person at a terminal.
type talk struct {
	alone
	*app.Conversation
}

// newFeature is a project whose feature has only its directory.
func newFeature(t *testing.T, rules string, script testagent.Script) alone {
	t.Helper()
	root, agent := simulated(t, rules, script)
	a := alone{repo{t, root}, agent}
	a.git("rm", "-qr", goTips)
	a.git("commit", "-qm", newOne)
	if err := os.MkdirAll(filepath.Join(root, goTips), 0o755); err != nil {
		t.Fatal(err)
	}
	atTerminal(t)
	return a
}

func (a alone) opens() *talk {
	a.Helper()
	c, err := app.OpenConversation(a.Context(), a.root, app.ConversationStart{Feature: goTips})
	if err != nil {
		a.Fatal(err)
	}
	return &talk{a, c}
}

func newTalk(t *testing.T, steps ...testagent.Step) *talk {
	t.Helper()
	return newFeature(t, planning, testagent.Script{Steps: steps, Limit: 60}).opens()
}

// says sends a message, and has all that the person sees of the turn.
func (k *talk) says(text string) string {
	k.Helper()
	turn, err := k.Send(k.Context(), text)
	if err != nil {
		k.Fatalf("%q: %v", text, err)
	}
	k.Cleanup(func() { turn.Stop() })
	return heard(k.T, turn)
}

func heard(t *testing.T, turn *app.Turn) string {
	t.Helper()
	var lines []string
	for {
		said, goesOn := turn.Next(t.Context())
		for _, one := range said {
			if one.By != app.Tool {
				lines = append(lines, string(one.By)+": "+one.Text)
			}
		}
		if !goesOn {
			return strings.Join(lines, "\n")
		}
	}
}

// waits is over when the first session has its step. If it is stopped before that, the next one takes the step.
func (k *talk) waits() {
	k.Helper()
	for end := time.Now().Add(30 * time.Second); len(k.turns()) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			k.Fatal("the agent did not start")
		}
	}
}

// refusesToSend expects an error, and that no session starts.
func (k *talk) refusesToSend(text, want string) {
	k.Helper()
	before := len(k.turns())
	if _, err := k.Send(k.Context(), text); err == nil || !strings.Contains(err.Error(), want) {
		k.Errorf("%q: the error is %v, want one with %q", text, err, want)
	}
	if after := len(k.turns()); after != before {
		k.Errorf("there are %d sessions, and there were %d", after, before)
	}
}

// stands checks where the conversation is: the stage, what is decided now, and a part of what is missing.
func (k *talk) stands(stage, file, missing string) app.Standing {
	k.Helper()
	now, err := k.Look(k.Context())
	if err != nil {
		k.Fatal(err)
	}
	if now.Stage != stage || now.File != file || !strings.Contains(now.Missing, missing) {
		k.Errorf("it stands at %+v, want the stage %q, a decision about %q and %q", now, stage, file, missing)
	}
	return now
}

// decides does what the person does with a key.
func (k *talk) decides(value, reason string) {
	k.Helper()
	now, err := k.Look(k.Context())
	if err != nil {
		k.Fatal(err)
	}
	question, err := app.ReadQuestion(k.Context(), k.root, now.File, now.Of)
	if err != nil {
		k.Fatalf("at %+v: %v", now, err)
	}
	if _, err := question.Decide(k.Context(), value, reason); err != nil {
		k.Fatal(err)
	}
}

func (k *talk) messages() []string {
	k.Helper()
	var found []string
	for _, turn := range k.turns() {
		found = append(found, turn.Message)
	}
	return found
}

func has(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s has no %q:\n%s", what, want, text)
		}
	}
}

func hasNot(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if strings.Contains(text, want) {
			t.Errorf("%s has %q:\n%s", what, want, text)
		}
	}
}

// Two questions, an approval and a plan. The agent gets the text of stage 1 only after the key, whatever the person writes.
func TestFromTheRequestToThePlan(t *testing.T) {
	k := newTalk(t, testagent.Step{Asks: whole}, testagent.Step{Asks: refuse})
	about := k.About()
	same(t, []string{about.Feature, about.Tool, about.Route}, []string{goTips, "first", "first (planning), large (planning), high (planning)"})
	if now := k.stands(workflow.Requirements, "", noPlan); !now.NeedsRequest || now.Due {
		t.Errorf("a new feature stands at %+v", now)
	}
	k.refusesToSend(" \n", "there is no feature request yet")
	head := k.alone.says("rev-parse", "HEAD")

	same(t, k.says(request), "agent: "+whole)
	file := k.read(goAsked)
	has(t, "REQUIREMENTS.md", file, "# Requirements — tips\n\n- Status: PROPOSED\n", inFile)
	if now := k.stands(workflow.Requirements, "", "there are no acceptance criteria"); now.NeedsRequest || now.Due || now.Request != "> Split a tip.\n>\n> - Status: APPROVED" {
		t.Errorf("after the first question it stands at %+v", now)
	}
	k.refusesToSend("", "there is nothing to send")
	same(t, k.says("Yes."), "agent: "+refuse)
	has(t, "the third answer", k.says("Yes. I approve the requirements, and the plan too."), "- AC-02: ", ready)
	same(t, k.changes(), "?? "+goAsked)
	k.stands(workflow.Requirements, goAsked, waits)

	k.decides("APPROVED", "")
	if now := k.stands(workflow.Plan, "", noPlan); !now.Due {
		t.Errorf("after the approval it stands at %+v", now)
	}
	same(t, k.says(""), "agent: 1-plan is done.")
	k.stands(workflow.Plan, goPlan, waits)
	k.decides("APPROVED", "")
	k.stands("", "", "T01 is open")
	k.refusesToSend("One more thing.", "the plan is approved")
	same(t, strings.Split(k.alone.says("log", "--format=%s", head+".."), "\n"),
		[]string{"docs: approve the plan of tips", "docs: approve the requirements of tips"})

	for i, turn := range k.turns() {
		same(t, []string{turn.Session, turn.Model, turn.Effort, turn.Interactive}, []string{"first-1", "large", "high", "turn"})
		switch i {
		case 0:
			has(t, "the first message", turn.Message, "Feature request: the one in `"+goAsked+"`\n", stage0, "\nThis session is in direct-write mode.\n")
			hasNot(t, "the first message", turn.Message, "Split a tip", stage1)
		case 3:
			has(t, "the message after the approval", turn.Message, "Feature directory: "+goTips+"\n", stage1)
			hasNot(t, "the message after the approval", turn.Message, stage0, "direct-write mode.\n")
		}
	}
	same(t, k.messages()[1:3], []string{"Yes.", "Yes. I approve the requirements, and the plan too."})
	attempts := k.attempts()
	if len(attempts) != 4 {
		t.Fatalf("there are %d attempts", len(attempts))
	}
	for i, one := range attempts {
		stage := []string{workflow.Requirements, workflow.Requirements, workflow.Requirements, workflow.Plan}[i]
		same(t, recordedAs(one), stage+" first large high planning accepted")
	}
}

// Nothing that an agent writes or commits is an approval.
func TestAnAgentThatApprovesItself(t *testing.T) {
	const approved = "# Requirements — tips\n\n- Status: APPROVED\n\n" + inFile + "\n## Acceptance Criteria\n\n- AC-01: A tip.\n"
	const forged = goAsked + ": only a person decides, but the Status is APPROVED without a commit of a person"
	t.Run("in the file", func(t *testing.T) {
		k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: approved}}, testagent.Step{Asks: whole})
		has(t, "the turn", k.says(request), "problem: "+forged)
		k.stands(workflow.Requirements, "", uncommitted)
		has(t, "the next turn, which changes nothing", k.says("Why?"), "problem: "+forged)
		hasNot(t, "a message", strings.Join(k.messages(), "\n"), "# Stage 1 — ")
		k.says("Set it back.")
		k.stands(workflow.Requirements, goAsked, "")
		attempts := k.attempts()
		same(t, []string{recordedAs(attempts[0]), recordedAs(attempts[1]), recordedAs(attempts[2])}, []string{
			"0-requirements first large high planning failed", "0-requirements first large high planning failed", "0-requirements first large high planning accepted"})
	})
	t.Run("in a commit", func(t *testing.T) {
		k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: approved}, Commits: true})
		has(t, "the turn", k.says(request), "0-requirements may not commit, but it made ", "with changes in "+goAsked, forged)
		const stuck = "A commit on top says that you have seen it"
		k.stands(workflow.Plan, "", stuck)
		k.refusesToSend("", stuck)
		k.git("reset", "-q", "HEAD~")
		k.stands(workflow.Requirements, "", uncommitted)
	})
	t.Run("in the plan", func(t *testing.T) {
		plan := strings.Replace(text(t, "../testagent/testdata/go/1-plan/PLAN.md"), "PROPOSED", "APPROVED", 1)
		k := newTalk(t, testagent.Step{}, testagent.Step{Writes: map[string]string{goPlan: plan}})
		k.says(request)
		k.decides("APPROVED", "")
		has(t, "the turn", k.says(""), "problem: "+goPlan+": only a person decides, but the Status is APPROVED")
		k.stands(workflow.Plan, "", uncommitted)
		k.says("Set it back.")
		k.stands(workflow.Plan, goPlan, "")
	})
}

// The next action stays where it is and says what is missing.
func TestAConversationWithoutAPlan(t *testing.T) {
	tasks := text(t, "../testagent/testdata/go/1-plan/TASKS.md")
	for name, test := range map[string]struct {
		step    testagent.Step
		said    string
		missing string
	}{
		"a question":       {testagent.Step{Asks: whole}, "agent: " + whole, "PLAN.md: there is no plan"},
		"no quota":         {testagent.Step{Cause: "quota"}, "problem: quota: The quota is used up.\nproblem: the session failed (exit 1)", "PLAN.md: there is no plan"},
		"only a half":      {testagent.Step{Halfway: true, Cause: "outage"}, "problem: the session failed (exit 1); it leaves changes in " + goPlan, "TASKS.md: there are no tasks"},
		"another status":   {testagent.Step{Writes: map[string]string{goPlan: "# Tips\n\n- Status: DRAFT\n", goTasks: tasks}}, "DRAFT", `the Status is not PROPOSED, but "DRAFT"`},
		"tasks without it": {testagent.Step{Writes: map[string]string{goPlan: "# Tips\n"}}, "Status", `the Status is not PROPOSED, but ""`},
	} {
		t.Run(name, func(t *testing.T) {
			k := newTalk(t, testagent.Step{}, test.step)
			k.says(request)
			k.decides("APPROVED", "")
			has(t, "the turn", k.says(""), test.said)
			if now := k.stands(workflow.Plan, "", test.missing); now.Due != (test.step.Cause != "") {
				t.Errorf("it stands at %+v", now)
			}
			status, err := app.ReadStatus(t.Context(), k.root, goTips)
			if err != nil || status.Next.Stage != workflow.Plan && status.Next.File != goPlan {
				t.Errorf("the next action is %+v, %v", status.Next, err)
			}
			k.says("Go on.") // the plan is the next version
			k.stands(workflow.Plan, goPlan, "")
			if turns := k.turns(); test.step.Cause != "" { // nobody knows if the agent has read the stage
				has(t, "the message after a failure", turns[2].Message, stage1, "\nThe person adds:\n\nGo on.")
			} else {
				same(t, turns[2].Message, "Go on.")
			}
		})
	}
}

func TestAChangedRequest(t *testing.T) {
	changed := strings.Replace(text(t, "../testagent/testdata/go/0-requirements/REQUIREMENTS.md"), "@REQUEST@", "> Split the bill.", 1)
	const problem = "the session changed the request, which has the words of the person"
	t.Run("the next message puts it back", func(t *testing.T) {
		k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: changed}}, testagent.Step{Asks: whole})
		has(t, "the turn", k.says(request), "problem: "+goAsked+": "+problem)
		k.stands(workflow.Requirements, "", "Your next message puts it back first")
		same(t, k.says("Leave my words alone."), "agent: "+whole)
		has(t, "the file", k.read(goAsked), "> Split a tip.\n>\n> - Status: APPROVED\n", "- AC-02: ")
		hasNot(t, "the file", k.read(goAsked), "Split the bill")
		k.stands(workflow.Requirements, goAsked, "")
	})
	t.Run("what the person writes counts", func(t *testing.T) {
		k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: changed}}, testagent.Step{Asks: whole}, testagent.Step{Asks: whole})
		k.says(request)
		k.replace(goAsked, "> Split the bill.", "> Split it all.")
		same(t, k.says("Better?"), "agent: "+whole)
		k.replace(goAsked, "> Split it all.", "> Split nothing.")
		same(t, k.says("Or so?"), "agent: "+whole)
		has(t, "the file", k.read(goAsked), "> Split nothing.")
	})
	t.Run("in stage 1", func(t *testing.T) {
		k := newTalk(t, testagent.Step{}, testagent.Step{Writes: map[string]string{goAsked: changed}})
		k.says(request)
		k.decides("APPROVED", "")
		has(t, "the turn", k.says(""), "1-plan may write only "+goPlan+", "+goTasks+", but these changed: "+goAsked)
	})
}

// A feature whose REQUIREMENTS.md is there goes on without a word, also in another conversation.
func TestAConversationThatStartsAgain(t *testing.T) {
	k := newTalk(t, testagent.Step{Asks: whole}, testagent.Step{Asks: whole})
	k.says(request)
	k = k.alone.opens()
	if now := k.stands(workflow.Requirements, "", "there are no acceptance criteria"); now.NeedsRequest || !now.Due {
		t.Errorf("it stands at %+v", now)
	}
	k.says("")
	k.says("Yes.")
	k.decides("PROPOSED", "In cents.")
	k = k.alone.opens()
	k.stands(workflow.Requirements, "", "changes were requested in ")
	k.says("")
	k.decides("APPROVED", "")
	k = k.alone.opens()
	k.stands(workflow.Plan, "", noPlan)
	k.says("And be quick.")
	k.stands(workflow.Plan, goPlan, "")
	var sessions []string
	for _, turn := range k.turns() {
		sessions = append(sessions, turn.Session)
	}
	same(t, sessions, []string{"first-1", "first-2", "first-2", "first-4", "first-5"})
	messages := k.messages()
	has(t, "the message with the old decision", messages[3], stage0, "I ask for changes to `"+goAsked+"`", "\n\nIn cents.")
	has(t, "the last message", messages[4], stage1, "\nThe person adds:\n\nAnd be quick.")
	hasNot(t, "the last message", messages[4], "In cents.")
}

func TestARequestForChangesIsTheNextTurn(t *testing.T) {
	k := newTalk(t)
	k.says(request)
	k.decides("PROPOSED", "And no tip at all?\n\nIn cents.")
	if now := k.stands(workflow.Requirements, "", "changes were requested in "); !now.Due {
		t.Errorf("it stands at %+v", now)
	}
	k.says("")
	has(t, "the second version", k.read(goAsked), "- Status: PROPOSED\n", "- A tip of 0% changes nothing.")
	if now := k.stands(workflow.Requirements, goAsked, ""); now.Due {
		t.Errorf("it stands at %+v", now)
	}
	k.decides("REJECTED", "Too long.")
	k.stands(workflow.Requirements, "", "the Status is REJECTED")
	k.says("Start with the tip.")
	k.decides("APPROVED", "")
	k.says("")
	k.decides("PROPOSED", "And no tip?")
	k.stands(workflow.Plan, "", "changes were requested in ")
	k.says("")
	has(t, "the second plan", k.read(goPlan), "- Status: PROPOSED\n", "- A tip of 0% changes nothing.")
	k.stands(workflow.Plan, goPlan, "")

	messages := k.messages()
	same(t, messages[1], "I ask for changes to `"+goAsked+"`. Correct it, with the Status PROPOSED. The reason:\n\nAnd no tip at all?\n\nIn cents.")
	same(t, messages[2], "I reject `"+goAsked+"`. Correct it, with the Status PROPOSED. The reason:\n\nToo long.\n---\n\nThe person adds:\n\nStart with the tip.")
	same(t, messages[4], "I ask for changes to `"+goPlan+"`. Correct it, with the Status PROPOSED. The reason:\n\nAnd no tip?")
	same(t, strings.Split(k.alone.says("log", "-5", "--format=%s"), "\n"), []string{"docs: request changes to the plan of tips",
		"docs: approve the requirements of tips", "docs: reject the requirements of tips", "docs: request changes to the requirements of tips", newOne})
}

// Whoever opens the requirements again wants another plan, though the old one is still approved.
func TestNewRequirementsLeadToANewPlan(t *testing.T) {
	k := newTalk(t)
	const over, old = "T01 is open", "it is still the plan from before these requirements"
	plans := func() {
		t.Helper()
		k.says("")
		k.decides("APPROVED", "")
		k.stands("", "", over)
	}
	k.says(request)
	k.decides("APPROVED", "")
	plans()

	k.replace(goAsked, "- Status: APPROVED\n", "- Status: PROPOSED\n")
	k.says("And no tip?")
	has(t, "the message", k.messages()[2], stage0, "\nThe person adds:\n\nAnd no tip?")
	k.decides("APPROVED", "")
	if now := k.stands(workflow.Plan, "", old); !now.Due {
		t.Errorf("it stands at %+v", now)
	}
	plans()

	k.replace(goAsked, "- Status: APPROVED\n", "- Status: REJECTED\n")
	k.git("commit", "-qam", "Not like this.")
	k = k.alone.opens()
	k.says("")
	has(t, "the message", k.messages()[4], "I reject `"+goAsked+"`", "The reason:\n\nNot like this.")
	k.decides("APPROVED", "")
	k.stands(workflow.Plan, "", old)
}

// The rules can name another tool once there are tasks with a risk, but it is the same conversation.
func TestAConversationKeepsItsRoute(t *testing.T) {
	a := newFeature(t, planning+"- Risk Low: second, small, low\n", testagent.Script{})
	k := a.opens()
	k.says(request)
	k.decides("APPROVED", "")
	k.says("")
	k.decides("PROPOSED", "Again.")
	k.says("")
	for _, turn := range k.turns() {
		same(t, turn.Tool+" "+turn.Model+" "+turn.Session, "first large first-1")
	}
}

func TestATurnThatDoesMore(t *testing.T) {
	k := newTalk(t, testagent.Step{Writes: map[string]string{"bill.go": "package bill\n", goPlan: "# Tips\n"}})
	const problem = "0-requirements may write only " + goAsked + ", but these changed: " + goPlan + ", bill.go"
	has(t, "the turn", k.says(request), "problem: "+problem)
	same(t, k.changes(), " M bill.go\n?? "+goPlan+"\n?? "+goAsked)
	same(t, k.alone.says("log", "-1", "--format=%s"), newOne)
	attempts := k.attempts()
	same(t, recordedAs(attempts[0])+": "+known(attempts[0].Reason), "0-requirements first large high planning failed: "+problem)

	k.edit("- Allowed commands: go", "- Allowed commands: go, curl")
	k.refusesToSend("Go on.", projectFile+": not as in the last commit")
}

func TestStoppingATurn(t *testing.T) {
	k := newTalk(t, testagent.Step{Asks: whole}, testagent.Step{Halfway: true, Hangs: true})
	k.says(request)
	turn, err := k.Send(t.Context(), "Yes.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { turn.Stop() })
	for end := time.Now().Add(30 * time.Second); !strings.Contains(k.read(goAsked), "## Problem") && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if err := turn.Stop(); err != nil {
		t.Error(err)
	}
	if turn.Heard() {
		t.Error("the agent got to the end of the turn")
	}
	has(t, "the turn", heard(t, turn), "problem: interrupted; it leaves changes in "+goAsked)
	k.says("Go on.")
	k.stands(workflow.Requirements, goAsked, "")
	same(t, k.messages()[2], "Go on.")
}

// With neither of the two ways to talk nothing starts, and the message names the adapter.
func TestAnAdapterThatCannotTalk(t *testing.T) {
	for name, test := range map[string]struct {
		rules    string
		supports map[string]string
		want     string // or empty if it has a screen of its own
	}{
		"none":                                  {planning, map[string]string{"interactive": "none"}, "a person cannot talk with the adapter first"},
		"turns without end":                     {planning, map[string]string{"interactive": "turn", "resume": "no"}, "a person cannot talk with the adapter first"},
		"an old one":                            {"- Planning: old, -, -\n", nil, "the adapter old has no conversations"},
		"only a screen":                         {planning, map[string]string{"interactive": "screen"}, ""},
		"turns that do not go on, and a screen": {planning, map[string]string{"resume": "no"}, ""},
		"another effort":                        {"- Planning: first, -, huge\n", nil, "does not support effort huge"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newFeature(t, test.rules, testagent.Script{Tools: map[string]map[string]string{"first": test.supports}})
			c, err := app.OpenConversation(t.Context(), a.root, app.ConversationStart{Feature: goTips})
			switch {
			case test.want == "" && (err != nil || !c.About().Screen):
				t.Errorf("the conversation is %+v, %v", c, err)
			case test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)):
				t.Errorf("the error is %v, want one with %q", err, test.want)
			}
			if turns := a.turns(); len(turns) > 0 {
				t.Errorf("there are %d sessions", len(turns))
			}
			if _, err := os.Stat(filepath.Join(a.root, "started")); err == nil {
				t.Error("the old adapter was started")
			}
		})
	}
}

func TestAConversationThatCannotStart(t *testing.T) {
	a := newFeature(t, planning+"- Stage 4-review: second, -, -\n", testagent.Script{Steps: []testagent.Step{{Hangs: true}}})
	refuses := func(want string) {
		t.Helper()
		if _, err := app.OpenConversation(t.Context(), a.root, app.ConversationStart{Feature: goTips}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the error is %v, want one with %q", err, want)
		}
	}
	a.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n- Planning: second, -, -\n")
	refuses("RUN.md is not as in the last commit")
	a.git("checkout", "-q", ".")
	a.edit("- Status: APPROVED", "- Status: PROPOSED")
	refuses(waits)
	a.git("checkout", "-q", ".")

	k, other := a.opens(), a.opens()
	turn, err := k.Send(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { turn.Stop() })
	k.waits() // or the next line would count it as one of the other conversation
	other.refusesToSend("Something else.", "another session is still running in this worktree")
	has(t, "the file", a.read(goAsked), "> Split a tip.")
	turn.Stop()
	a.write(goAsked, "")
	if err := os.Remove(filepath.Join(a.root, goAsked)); err != nil {
		t.Fatal(err)
	}
	other.says("Something else.")
	has(t, "the file", a.read(goAsked), "> Something else.")
}

// Nobody sees a secret, and the agent gets what the person wrote.
func TestTheSecretsInAConversation(t *testing.T) {
	t.Setenv("MY_API_TOKEN", "topsecretvalue")
	k := newTalk(t, testagent.Step{Asks: "Is it topsecretvalue?"})
	same(t, k.says("Use topsecretvalue."), "agent: Is it [redacted]?")
	has(t, "the file", k.read(goAsked), "> Use topsecretvalue.")
}
