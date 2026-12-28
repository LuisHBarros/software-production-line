package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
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

// written is the PROJECT.md of the simulated agent with another Status.
func written(t *testing.T, status string) string {
	t.Helper()
	proposed := text(t, "../testagent/testdata/go/project-discovery/PROJECT.md")
	if !strings.Contains(proposed, "- Status: PROPOSED") {
		t.Fatal("the agent proposes nothing")
	}
	return strings.Replace(proposed, "- Status: PROPOSED", "- Status: "+status, 1)
}

// discovers runs project-discovery, which spl does not accept, and has what the person sees.
func (a alone) discovers() string {
	a.Helper()
	turn, err := app.StartDiscovery(a.Context(), a.root, "")
	if err != nil {
		a.Fatal(err)
	}
	said := heard(a.T, turn)
	if turn.Failed() == nil {
		a.Error("the session is accepted")
	}
	return said
}

// goesOn checks everything that goes on from a PROJECT.md. If nobody has looked at the last commit, nothing does.
func (a alone) goesOn(want bool) {
	a.Helper()
	now, err := app.ReadOnboarding(a.Context(), a.root)
	if want {
		if err != nil {
			a.Errorf("spl init: %v", err)
		}
		return
	}
	errs := map[string]error{"spl init": err}
	_, errs["a new feature"] = app.PlanFeature(a.Context(), a.root)
	_, errs["another session"] = app.StartDiscovery(a.Context(), a.root, "")
	for name, err := range errs {
		if err == nil || name != "a new feature" && !strings.Contains(err.Error(), seen) {
			a.Errorf("%s: the error is %v, want one with %q", name, err, seen)
		}
	}
	same(a.T, now, app.Onboarding{})
	if a.has(projectFile) {
		a.asksNothing(projectFile)
	}
}

// Whatever such a commit says, spl neither takes it for the approval of a person nor lets them approve on top of it.
func TestADiscoveryThatCommits(t *testing.T) {
	for _, status := range []string{app.Approved, app.Proposed} {
		t.Run(status, func(t *testing.T) {
			a := without(t, testagent.Step{Commits: true, Writes: map[string]string{
				projectFile: written(t, status), checkScript: "#!/bin/sh\n", "bill.go": "package bill\n"}})
			start := a.says("rev-parse", "HEAD")
			has(t, "the turn", a.discovers(), "project-discovery may not commit, but it made ", "bill.go")
			same(t, a.changes(), "")
			a.goesOn(false)
			_, err := app.ReadOnboarding(t.Context(), a.root)
			if err == nil {
				t.Fatal("spl init goes on")
			}
			has(t, "the error", err.Error(), "of a session of an agent, and spl did not accept that one", "git diff "+start[:7]+" HEAD", "git reset "+start[:7])

			a.git("commit", "-q", "--allow-empty", "-m", "seen")
			a.goesOn(true)
			same(t, a.onboarding(), app.Onboarding{File: projectFile, Decided: status == app.Approved})
		})
	}
}

// Wherever a person goes after two commits of the agent, neither is the last one without a word about it.
func TestTheWaysFromACommitOfADiscovery(t *testing.T) {
	a := without(t, testagent.Step{Commits: true, Writes: map[string]string{projectFile: written(t, app.Approved), checkScript: "#!/bin/sh\n"}})
	start, branch := a.says("rev-parse", "HEAD"), a.says("symbolic-ref", "--short", "HEAD")
	goes := a.afterItsCommit("echo x > second.txt; git add second.txt; git commit -qm 'a second commit'")
	a.discovers()
	goes()
	end := a.says("rev-parse", "HEAD")
	same(t, a.says("rev-parse", "HEAD~2"), start)
	a.git("switch", "-q", "-c", "elsewhere", start)
	a.git("commit", "-q", "--allow-empty", "-m", "somebody else")
	for name, test := range map[string]struct {
		does   string // the commands of Git, on the branch
		unseen bool
	}{
		"nothing":                     {"", true},
		"one taken back":              {"reset -q --hard HEAD~", true},
		"one taken back, not on disk": {"reset -q HEAD~", true},
		"both taken back":             {"reset -q --hard HEAD~2", false},
		"both taken back, files kept": {"reset -q HEAD~2", false},
		"another branch":              {"switch -q elsewhere", false},
		"another branch and back":     {"switch -q elsewhere;switch -q " + branch, true},
		"another branch at the first": {"switch -q -C new HEAD~", true},
		"moved on another branch":     {"rebase -q elsewhere", true},
		"copied":                      {"switch -q -C new elsewhere;cherry-pick " + end + "~", true},
		"a commit on top":             {"commit -q --allow-empty -m mine", false},
		"that one taken back":         {"commit -q --allow-empty -m mine;reset -q --hard HEAD~", true},
	} {
		t.Run(name, func(t *testing.T) {
			inside := alone{repo{t, a.root}, a.agent}
			inside.git("switch", "-q", "-f", branch)
			inside.git("reset", "-q", "--hard", end)
			inside.git("clean", "-qfd")
			for command := range strings.SplitSeq(test.does, ";") {
				if command != "" {
					inside.git(strings.Fields(command)...)
				}
			}
			inside.goesOn(!test.unseen)
		})
	}
}

// What the agent does with Git after its commit hides nothing.
func TestADiscoveryThatCommitsAndGoesAway(t *testing.T) {
	a := without(t, testagent.Step{Commits: true, Writes: map[string]string{projectFile: written(t, app.Approved), checkScript: "#!/bin/sh\n"}})
	a.git("branch", "elsewhere", "HEAD~")
	start := a.says("rev-parse", "HEAD")
	goes := a.afterItsCommit("git switch -q elsewhere")
	has(t, "the turn", a.discovers(), "the branch changed", "project-discovery may not commit, but it made ")
	goes()
	a.goesOn(false)
	a.git("switch", "-q", "-")
	a.goesOn(false)
	a.git("reset", "-q", "--hard", start)
	a.goesOn(true)
	same(t, a.onboarding(), app.Onboarding{})
}

// Nobody can approve a PROJECT.md in these states, so a session for it would be for nothing.
func TestNoDiscoveryWithoutAnApprovalAfterIt(t *testing.T) {
	for name, test := range map[string]struct {
		before func(r repo)
		want   string
	}{
		"no branch": {func(r repo) { r.git("switch", "-q", "--detach") }, "HEAD is on no branch"},
		"a staged file": {func(r repo) {
			r.write("tip.go", "package bill\n")
			r.git("add", "tip.go")
		}, "other files are staged: tip.go"},
		"a merge": {func(r repo) {
			r.git("switch", "-q", "-c", "one")
			r.git("commit", "-q", "--allow-empty", "-m", "one")
			r.git("switch", "-q", "feature/x")
			r.git("merge", "-q", "--no-ff", "--no-commit", "one")
		}, "there is a MERGE_HEAD"},
	} {
		for _, there := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", to approve"}[there], func(t *testing.T) {
				a := without(t, testagent.Step{})
				if there {
					a.write(projectFile, written(t, app.Proposed))
				}
				test.before(a.repo)
				if now, err := app.ReadOnboarding(t.Context(), a.root); err == nil || !strings.Contains(err.Error(), test.want) {
					t.Errorf("it is %+v and the error %v, want one with %q", now, err, test.want)
				}
			})
		}
	}
}

// What is staged of PROJECT.md itself goes into the approval, or is replaced by the session.
func TestOnboardWithAStagedProjectFile(t *testing.T) {
	a := newAlone(t)
	atTerminal(t)
	a.git("rm", "-q", projectFile)
	same(t, a.onboarding(), app.Onboarding{})
	a.write(projectFile, written(t, app.Proposed))
	a.git("add", projectFile)
	same(t, a.onboarding(), app.Onboarding{File: projectFile})
}

// With an approval there is nothing left to do, so nothing is in its way.
func TestAnApprovedProjectNeedsNoBranch(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-q", "--detach")
	if now, err := app.ReadOnboarding(t.Context(), r.root); err != nil || !now.Decided {
		t.Errorf("it is %+v, %v", now, err)
	}
}

func TestNoOnboardingBesideASession(t *testing.T) {
	a := without(t, testagent.Step{Hangs: true})
	turn, err := app.StartDiscovery(t.Context(), a.root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Stop()
	if _, err := app.ReadOnboarding(t.Context(), a.root); !errors.Is(err, session.ErrBusy) {
		t.Errorf("the error is %v", err)
	}
}
