package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
)

// prepared is a file that the simulated agent writes in a stage.
func prepared(t *testing.T, name string) string {
	t.Helper()
	found, err := os.ReadFile(filepath.Join("../testagent/testdata/go", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(found)
}

// An agent that approves its own plan ends nothing: the conversation says why, and enter leads back to it from home.
func TestThePlanThatTheAgentApproves(t *testing.T) {
	for name, test := range map[string]struct {
		commits bool
		why     string
	}{
		"in the file": {false, "the Status is APPROVED, but not in the last commit"},
		"in a commit": {true, "A commit on top says that you have seen it"},
	} {
		t.Run(name, func(t *testing.T) {
			project, agent := newFeature(t, testagent.Step{}, testagent.Step{Commits: test.commits, Writes: map[string]string{
				planFile: strings.Replace(prepared(t, "1-plan/PLAN.md"), "PROPOSED", "APPROVED", 1), tasksFile: prepared(t, "1-plan/TASKS.md")}})
			p := talks(t, project, sizes[1])
			p.says(wish)
			p.press(enter, letter('a'))
			contains(t, p.screen(), "tips · 1-plan · first", "✗ ", test.why)
			lacks(t, p.screen(), canDecide)
			p.press(escape)
			contains(t, p.screen(), "2-test T01", stillOpen)
			if blocked := strings.Contains(p.screen(), "unseen: "); blocked != test.commits {
				t.Errorf("the home screen has the blocker: %t\n%s", blocked, p.screen())
			}
			p.press(enter)
			contains(t, p.screen(), "tips · 1-plan · first", test.why)
			if had := turns(t, agent); len(had) != 2 {
				t.Errorf(manyTurns, len(had))
			}
			commit(t, project, "I have seen it")
			p.press(escape, enter) // the person has approved it by hand, so it is over
			contains(t, p.screen(), "2-test T01")
			lacks(t, p.screen(), "Conversation", "unseen")
		})
	}
}

// A new start of spl knows the commit of the agent too. No key decides before the person has looked at it.
func TestADecisionAfterACommitOfTheAgent(t *testing.T) {
	asked := strings.Replace(prepared(t, "0-requirements/REQUIREMENTS.md"), "@REQUEST@", "> "+wish, 1)
	project, _ := newFeature(t, testagent.Step{Commits: true, Writes: map[string]string{requirementsFile: asked, "tips/new.txt": "x\n"}})
	p := talks(t, project, sizes[1])
	p.says(wish)
	before := message(t, project)

	const why = "A commit on top says that you have seen it"
	p = use(t, project, sizes[1])
	contains(t, p.screen(), "unseen: ", why)
	p.press(enter)
	contains(t, p.screen(), why)
	p.press(letter('a'))
	if after := message(t, project); after != before {
		t.Errorf("the last commit is %q", after)
	}
	commit(t, project, "I have seen it")
	p.press(escape, enter, letter('a'))
	contains(t, message(t, project), "docs: approve the requirements of tips")
}

// The old plan is still approved while the agent asks about the new one, and that is no reason to lose the conversation.
func TestAQuestionBesideAnOldPlan(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{}, testagent.Step{}, testagent.Step{}, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[1])
	p.says(wish)
	p.press(enter, letter('a'))
	p.press(enter, letter('a'))
	contains(t, p.screen(), "2-test T01")
	replace(t, project, requirementsFile, "- Status: APPROVED\n", "- Status: REJECTED\n")
	git(t, project, "commit", "-qam", "Not like this.")
	p.press(letter('r'), enter, enter)
	contains(t, p.screen(), canDecide)
	p.press(enter)
	contains(t, p.screen(), "After your approval the agent plans again")
	p.press(letter('a'))
	contains(t, p.screen(), "tips · 1-plan · first", whole)
	p.press(escape)
	contains(t, p.screen(), "2-test T01", stillOpen)
	p.press(enter, enter)
	p.says("Yes.")
	contains(t, p.screen(), canDecide)
	if had := turns(t, agent); len(had) != 5 || had[4].Message != "Yes." {
		t.Errorf("the turns are %+v", had)
	}
}

// Nobody approves words that are not theirs by accident.
func TestAChangedRequestFromTheHomeScreen(t *testing.T) {
	changed := strings.Replace(prepared(t, "0-requirements/REQUIREMENTS.md"), "@REQUEST@", "> Split the bill.", 1)
	project, _ := newFeature(t, testagent.Step{Writes: map[string]string{requirementsFile: changed}})
	before := message(t, project)
	p := talks(t, project, sizes[1])
	p.says(wish)
	const why = "the session changed your request. Your next message puts it back first"
	contains(t, p.screen(), why)
	p.press(escape, enter)
	contains(t, p.screen(), "tips · 0-requirements · first", why)
	p.press(letter('a'))
	if after := message(t, project); after != before {
		t.Errorf("the last commit is %q", after)
	}
	p.press(enter)
	p.says("These are not my words.")
	contains(t, text(t, project, requirementsFile), "> "+wish)
}

// An answer about a conversation that is not there any more changes nothing.
func TestALateAnswerOfAConversation(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: whole})
	p := use(t, project, sizes[1])
	app, late := p.app.Update(enter)
	p.app = app
	p.press(escape, enter)
	p.says(wish)
	p.run(late)
	contains(t, p.screen(), "enter answer")
	lacks(t, p.screen(), "What should be built?")
}

// The request is in the file already, so it is not there to send it again.
func TestARequestWithoutATurn(t *testing.T) {
	project, agent := newFeature(t)
	p := talks(t, project, sizes[1])
	prompts := filepath.Join(os.Getenv("SPL_FRAMEWORK_DIR"), "prompts")
	if err := os.Rename(prompts, prompts+"-hidden"); err != nil {
		t.Fatal(err)
	}
	p.says(wish)
	contains(t, p.screen(), "Problem", "Your request", "│ > "+wish, "enter go on")
	lacks(t, p.screen(), "┃")
	if err := os.Rename(prompts+"-hidden", prompts); err != nil {
		t.Fatal(err)
	}
	p.press(enter)
	contains(t, p.screen(), canDecide)
	if had := turns(t, agent); len(had) != 1 {
		t.Errorf(manyTurns, len(had))
	}
}

// What the person types meanwhile is newer than the message that may be lost.
func TestATextBesideALostMessage(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: whole}, testagent.Step{Cause: "outage"})
	p := talks(t, project, sizes[1])
	p.says(wish)
	p.press(enter)
	p.write("Yes.")
	answer := p.begins(ctrlS)
	p.press(letter('w'))
	p.write("Or no.")
	p.run(answer)
	contains(t, p.screen(), "outage: ", "┃ Or no.")
	lacks(t, p.screen(), "┃ Yes.")
}
