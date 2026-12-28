package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
)

// without is a project with an agent and no PROJECT.md. Its check script is not in Git either.
func without(t *testing.T, step testagent.Step) alone {
	t.Helper()
	a := newAlone(t, step)
	atTerminal(t)
	a.git("rm", "-q", projectFile, checkScript)
	a.git("commit", "-qm", "a new project")
	return a
}

func (a alone) onboarding() app.Onboarding {
	a.Helper()
	found, err := app.ReadOnboarding(a.Context(), a.root)
	if err != nil {
		a.Fatal(err)
	}
	return found
}

// AC-01, up to the key.
func TestOnboardAProject(t *testing.T) {
	a := without(t, testagent.Step{Writes: map[string]string{checkScript: "#!/bin/sh\n"}})
	same(t, a.onboarding(), app.Onboarding{})
	turn, err := app.StartDiscovery(t.Context(), a.root, "")
	if err != nil {
		t.Fatal(err)
	}
	if said := heard(t, turn); !strings.HasPrefix(said, "agent: ") {
		t.Errorf("the person sees %q", said)
	}
	if err := turn.Failed(); err != nil {
		t.Fatal(err)
	}
	same(t, a.onboarding(), app.Onboarding{File: projectFile})

	question := a.asks(projectFile, statusField)
	want := []app.Setting{{Name: "Check", Value: checkScript}, {Name: "Test report", Value: "bash " + reportScript},
		{Name: "Allowed commands", Value: "go"}, {Name: "Test paths", Value: "*_test.go"}, {Name: "Gate paths", Value: "go.mod, " + checkScript}}
	if !slices.Equal(question.Settings, want) {
		t.Errorf("the settings are %+v", question.Settings)
	}
	has(t, "the note", question.Note, "commits only "+projectFile, "also runs "+checkScript+",", "commit them yourself")
	decided, err := question.Decide(t.Context(), app.Approved, "")
	if err != nil {
		t.Fatal(err)
	}
	has(t, "what is left", decided.Problem, "also runs "+checkScript+".")
	same(t, a.says("show", "--format=%s", "--name-only", "HEAD"), "docs: approve PROJECT.md\n\n"+projectFile)
	same(t, a.changes(), "?? "+checkScript)
	same(t, a.onboarding(), app.Onboarding{File: projectFile, Decided: true})
}

func TestNothingIsLeftIfTheScriptsAreInGit(t *testing.T) {
	r := newProposal(t)
	question := r.asks(projectFile, statusField)
	same(t, len(question.Settings), 5)
	same(t, question.Note, "")
	decided, err := question.Decide(t.Context(), app.Approved, "")
	if err != nil {
		t.Fatal(err)
	}
	same(t, decided.Problem, "")
	if settings := r.asks(requestFile, statusField).Settings; settings != nil {
		t.Errorf("the requirements have the settings %+v", settings)
	}
}

func TestADiscoveryThatApprovesItself(t *testing.T) {
	a := without(t, testagent.Step{Writes: map[string]string{projectFile: "# Project — bill\n\n- Status: APPROVED\n"}})
	turn, err := app.StartDiscovery(t.Context(), a.root, "")
	if err != nil {
		t.Fatal(err)
	}
	has(t, "the turn", heard(t, turn), "only a person decides, but the session set Status APPROVED")
	if turn.Failed() == nil {
		t.Error("the session is accepted")
	}
	same(t, a.onboarding(), app.Onboarding{File: projectFile})
}

// PROJECT.md names the commit that it describes, so a session in an empty repository would be for nothing.
func TestOnboardWithoutACommit(t *testing.T) {
	r := repo{t, t.TempDir()}
	r.git("init", "-q")
	if _, err := app.ReadOnboarding(t.Context(), r.root); err == nil || !strings.Contains(err.Error(), "there is no commit yet") {
		t.Errorf("the error is %v", err)
	}
}
