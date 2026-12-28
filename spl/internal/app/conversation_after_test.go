package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	seen = "A commit on top says that you have seen it"

	approvedRequirements = "# Requirements — tips\n\n- Status: APPROVED\n\n" + inFile + "\n## Acceptance Criteria\n\n- AC-01: A tip.\n"
)

// approving lets the agent write the plan with its approval, and commit both.
func approving(t *testing.T) testagent.Step {
	t.Helper()
	const prepared = "../testagent/testdata/go/1-plan/"
	return testagent.Step{Commits: true, Writes: map[string]string{
		goPlan: strings.Replace(text(t, prepared+"PLAN.md"), "PROPOSED", "APPROVED", 1), goTasks: text(t, prepared+"TASKS.md")}}
}

// refusesToOpen expects an error of a new conversation.
func (a alone) refusesToOpen(want string) {
	a.Helper()
	if _, err := app.OpenConversation(a.Context(), a.root, app.ConversationStart{Feature: goTips}); err == nil || !strings.Contains(err.Error(), want) {
		a.Errorf("the error is %v, want one with %q", err, want)
	}
}

// blocked says if the status names a commit that nobody has looked at.
func (a alone) blocked(want bool) {
	a.Helper()
	status, err := app.ReadStatus(a.Context(), a.root, goTips)
	if err != nil {
		a.Fatal(err)
	}
	found := false
	for _, one := range status.Next.Blockers {
		found = found || one.Kind == "unseen" && strings.Contains(one.Reason, seen)
	}
	if found != want {
		a.Errorf("the blockers of %s are %+v, want one about the commit: %t", status.Next.Stage, status.Next.Blockers, want)
	}
}

// A plan that the agent approves and commits does not end the conversation, and spl knows it after a new start too.
func TestAPlanThatTheAgentApproves(t *testing.T) {
	k := newTalk(t, testagent.Step{}, approving(t))
	k.says(request)
	k.decides("APPROVED", "")
	k.blocked(false)
	has(t, "the turn", k.says(""), "1-plan may not commit, but it made ")
	if now := k.stands(workflow.Plan, "", seen); now.Due {
		t.Errorf("it goes on without the person: %+v", now)
	}
	k.refusesToSend("Take it back.", seen)
	k.blocked(true)
	k.refusesToOpen(seen)
	k.write("docs/other/TASKS.md", "")
	if status, err := app.ReadStatus(t.Context(), k.root, "docs/other"); err != nil || len(status.Next.Blockers) > 0 {
		t.Errorf("another feature has %+v, %v", status, err)
	}
	if err := os.RemoveAll(filepath.Join(k.root, "docs")); err != nil {
		t.Fatal(err)
	}

	k.git("reset", "-q", "HEAD~")
	k.blocked(false)
	k.stands(workflow.Plan, "", uncommitted)
	k.git("add", "-A")
	k.git("commit", "-qm", "I want it")
	k.stands("", "", "T01 is open")
	k.refusesToOpen("T01 is open")
}

func TestRequirementsThatTheAgentApprovedBefore(t *testing.T) {
	k := newTalk(t, testagent.Step{Writes: map[string]string{goAsked: approvedRequirements}, Commits: true})
	k.says(request)
	k = k.alone.opens()
	k.stands(workflow.Plan, "", seen)
	k.refusesToSend("", seen)
	k.blocked(true)
	k.git("commit", "-q", "--allow-empty", "-m", "seen")
	k.blocked(false)
	k.stands(workflow.Plan, "", noPlan)
	k.says("")
	k.blocked(false)
}

// Without the conversation the old plan counts again. Sent back, it leads to stage 1.
func TestAnOldPlanAfterANewStart(t *testing.T) {
	k := newTalk(t)
	k.says(request)
	k.decides("APPROVED", "")
	k.says("")
	k.decides("APPROVED", "")
	k.replace(goAsked, "- Status: APPROVED\n", "- Status: REJECTED\n")
	k.git("commit", "-qam", "Not like this.")
	k.says("")
	k.decides("APPROVED", "")
	k.stands(workflow.Plan, "", "it is still the plan from before these requirements")
	k.refusesToOpen("T01 is open")
	k.alone.decides(goPlan, "Status", "PROPOSED", "The requirements are new.")
	k = k.alone.opens()
	if now := k.stands(workflow.Plan, "", "changes were requested in "); !now.Due {
		t.Errorf("it stands at %+v", now)
	}
	k.says("")
	has(t, "the message", k.messages()[3], stage1, "The requirements are new.")
}

// Reading the status leaves no database behind.
func TestTheStatusOfAProjectWithoutADatabase(t *testing.T) {
	a := newFeature(t, planning, testagent.Script{})
	a.blocked(false)
	if _, err := os.Stat(filepath.Join(a.root, ".git", "spl")); err == nil {
		t.Error("there is a directory of spl")
	}
}

func TestASettingThatIsTakenBack(t *testing.T) {
	k := newTalk(t, testagent.Step{Hangs: true})
	turn, err := k.Send(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	k.git("config", "user.nickname", "x")
	turn.Stop()
	has(t, "the turn", heard(t, turn), "the Git configuration or a hook changed")
	k.stands(workflow.Requirements, "", seen)
	k.git("config", "--unset", "user.nickname")
	k.stands(workflow.Requirements, "", "there are no acceptance criteria")
	k.says("Go on.")
	k.stands(workflow.Requirements, goAsked, "")
}

// Each turn gets what PROJECT.md allows now, and ends at its limit.
func TestTheSettingsOfATurn(t *testing.T) {
	k := newTalk(t, testagent.Step{Asks: whole}, testagent.Step{Asks: whole}, testagent.Step{Hangs: true})
	k.says(request)
	k.edit("- Allowed commands: go", "- Allowed commands: gofmt")
	k.edit("- Check: ", "- Stage timeout: 1s\n- Check: ")
	k.git("commit", "-qam", "other settings")
	k.says("Yes.")
	turns := k.turns()
	allowed := func(i int) string { return "\n" + strings.Join(turns[i].Allowed, "\n") + "\n" }
	has(t, "the first turn", allowed(0), "\ngo")
	has(t, "the second turn", allowed(1), "\ngofmt")
	if allowed(0) == allowed(1) {
		t.Errorf("both turns may run %q", turns[1].Allowed)
	}
	has(t, "the third turn", k.says("No."), "problem: the session took longer than 1s")
}

func TestAnAdapterThatNamesNoConversation(t *testing.T) {
	a := newFeature(t, "- Planning: silent, -, -\n", testagent.Script{Steps: []testagent.Step{{Asks: whole}}})
	first := filepath.Join(os.Getenv("SPL_FRAMEWORK_DIR"), "adapters", "first.sh")
	script := "#!/bin/sh\n# production-line-adapter: 2\nPL_SESSION_FILE=/dev/null exec '" + first + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(first), "silent.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	k := a.opens()
	has(t, "the turn", k.says(request), whole)
	k.refusesToSend("Yes.", "the adapter silent did not say which conversation this is")
	k.refusesToSend("Yes.", "Start spl again for a new one")
}

// What the person pastes can have anything.
func TestAMessageWithControlCharacters(t *testing.T) {
	k := newTalk(t, testagent.Step{Asks: whole})
	k.says("Split\x1b[2J a tip.\r\nAll.")
	has(t, "the file", k.read(goAsked), "> Split?[2J a tip.\n> All.\n")
	k.says("Yes\x1b[2J.\r\nAll.")
	same(t, k.messages()[1], "Yes?[2J.\nAll.")
}

func TestAMessageThatIsTooLongForAScreen(t *testing.T) {
	a := newFeature(t, planning, testagent.Script{Tools: map[string]map[string]string{"first": {"interactive": "screen"}}})
	k := a.opens()
	a.write(goAsked, "# Requirements — tips\n\n- Status: PROPOSED\n\n"+inFile)
	k.refusesToSend(strings.Repeat("x", 128<<10), "an agent with its own screen can get only 131071")
}

// A decision is told once, also if the agent only asks something then.
func TestADecisionIsToldOnce(t *testing.T) {
	k := newTalk(t, testagent.Step{}, testagent.Step{Asks: whole})
	k.says(request)
	k.decides("PROPOSED", "In cents.")
	k.says("")
	if now := k.stands(workflow.Requirements, "", "changes were requested in "); now.Due {
		t.Errorf("it stands at %+v", now)
	}
	k.says("Yes.")
	same(t, k.messages()[2], "Yes.")
}

// The request goes into a new file of the project, and not where a link leads.
func TestARequestBehindALink(t *testing.T) {
	a := newFeature(t, planning, testagent.Script{})
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.Symlink(outside, filepath.Join(a.root, goAsked)); err != nil {
		t.Fatal(err)
	}
	a.opens().refusesToSend(request, "file exists")
	if _, err := os.Stat(outside); err == nil {
		t.Error("the request is outside of the project")
	}
}

// Somebody can read what comes next while another session runs, and a fallback is only shown, so it needs no conversations.
func TestAConversationThatCanOpen(t *testing.T) {
	a := newFeature(t, "- Planning: first, large, high; second, -, -\n",
		testagent.Script{Steps: []testagent.Step{{Hangs: true}}, Tools: map[string]map[string]string{"second": {"interactive": "none", "resume": "no"}}})
	k := a.opens()
	turn, err := k.Send(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { turn.Stop() })
	same(t, a.opens().About().Fallbacks, []string{"second (planning), the tool decides, the tool decides"})
}
