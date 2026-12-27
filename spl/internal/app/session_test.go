package app_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const goTips = ".production-line/features/tips" // the feature of the Go fixture

// simulated is the Go fixture with these rules, and a framework whose tools are a simulated agent.
func simulated(t *testing.T, rules string, script testagent.Script) (root string, agent testagent.Agent) {
	t.Helper()
	clone, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	script.Fixture = "go"
	root, agent = testrepo.New(t, "go"), testagent.Install(t, program, script)
	framework := filepath.Join(t.TempDir(), "line")
	for _, part := range []string{"scripts", "prompts"} {
		if err := os.CopyFS(filepath.Join(framework, part), os.DirFS(filepath.Join(clone, part))); err != nil {
			t.Fatal(err)
		}
	}
	r := repo{t, framework}
	for _, tool := range []string{"first", "second"} {
		r.write("adapters/"+tool+".sh", text(t, agent.Adapter(t, tool)))
	}
	r.write("adapters/old.sh", "#!/bin/sh\necho started >started\n")
	for _, tool := range []string{"first", "second", "old"} {
		if err := os.Chmod(filepath.Join(framework, "adapters", tool+".sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SPL_FRAMEWORK_DIR", framework)
	for _, name := range []string{"GOCACHE", "GOMODCACHE"} { // which Go would look for in the new home
		cache, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(cache)))
	}
	t.Setenv("HOME", t.TempDir()) // the person who runs the tests can have a default route
	project := repo{t, root}
	project.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n"+rules)
	project.git("add", "-A")
	project.git("commit", "-qm", "routes")
	return root, agent
}

func text(t *testing.T, path string) string {
	t.Helper()
	found, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(found)
}

func question(stage string) app.SessionStart {
	return app.SessionStart{RouteQuestion: app.RouteQuestion{Stage: stage, Feature: goTips}, Message: "Feature directory: " + goTips + "\n"}
}

func TestASessionStartsWithItsRoute(t *testing.T) {
	root, agent := simulated(t, "- Stage 4-review: second, large, high; first, -, -\n- Planning: first, small, low\n",
		testagent.Script{Steps: []testagent.Step{{Asks: "Which?"}}})
	review := question(workflow.Review)
	review.Agent = "first"
	plan := question(workflow.Plan)
	plan.Conversation = true
	directory := filepath.Join(root, ".production-line") // also from below the root

	first, err := app.StartSession(t.Context(), directory, plan)
	if err != nil {
		t.Fatal(err)
	}
	first.Wait()
	second, err := app.AnswerSession(first, "This one.")
	if err != nil {
		t.Fatal(err)
	}
	second.Wait()
	for _, start := range []app.SessionStart{question(workflow.Review), review} {
		one, err := app.StartSession(t.Context(), directory, start)
		if err != nil {
			t.Fatal(err)
		}
		if end := one.Wait(); end != (session.End{}) {
			t.Errorf("it ends with %+v", end)
		}
	}

	turns, err := agent.Turns()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, turn := range turns {
		got = append(got, strings.Join([]string{turn.Stage, turn.Session, turn.Model, turn.Effort, turn.Interactive}, " "))
		if len(turn.Allowed) < 2 || !strings.HasSuffix(turn.Allowed[len(turn.Allowed)-1], "/scripts/test-report.sh") {
			t.Errorf("it may run %q", turn.Allowed)
		}
	}
	same(t, got, []string{"1-plan first-1 small low turn", "1-plan first-1 small low turn", "4-review second-3 large high ", "4-review first-4   "})
}

// AC-05: nothing starts, and there is no other tool in its place.
func TestASessionIsRefusedBeforeItStarts(t *testing.T) {
	root, agent := simulated(t, "- Stage 4-review: first, -, huge\n- Stage 7-verification: old, -, -\n- Stage 8-learn: second, -, -\n",
		testagent.Script{Tools: map[string]map[string]string{"second": {"interactive": "screen"}}})
	for stage, want := range map[string]string{
		workflow.Review:       "does not support effort huge",
		workflow.Verification: "the adapter old has no conversations",
		workflow.Learn:        "does not support interactive turn",
	} {
		start := question(stage)
		start.Conversation = stage != workflow.Review
		if _, err := app.StartSession(t.Context(), root, start); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the error is %v, want one with %q", stage, err, want)
		}
	}
	project := repo{t, root}
	project.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n- Stage 4-review: first, -, -\n")
	if _, err := app.StartSession(t.Context(), root, question(workflow.Review)); err == nil || !strings.Contains(err.Error(), "RUN.md is not as in the last commit") {
		t.Errorf("with rules that are not committed: %v", err)
	}
	if turns, err := agent.Turns(); err != nil || len(turns) > 0 {
		t.Errorf("there are %d sessions, %v", len(turns), err)
	}
	if _, err := os.Stat(filepath.Join(root, "started")); err == nil {
		t.Error("the old adapter was started")
	}
}

// Nothing of the loop reaches the terminal if whoever starts it has a screen.
func TestALoopWithoutStreams(t *testing.T) {
	root, _ := simulated(t, "- Stage 2-test: first, -, -\n- Stage 3-build: second, -, -\n", testagent.Script{Steps: []testagent.Step{{Hangs: true}}})
	spl := filepath.Join(t.TempDir(), "spl")
	if out, err := exec.Command("go", "build", "-o", spl, "../../cmd/spl").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	clone, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"adapters/route.sh", "production-line.md"} { // the loop needs them
		path := filepath.Join(os.Getenv("SPL_FRAMEWORK_DIR"), name)
		if err := os.WriteFile(path, []byte(text(t, filepath.Join(clone, name))), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(os.Getenv("SPL_FRAMEWORK_DIR"), "skills"), os.DirFS(filepath.Join(clone, "skills"))); err != nil {
		t.Fatal(err)
	}

	one, err := app.StartLoop(root, []string{goTips, "1"}, spl, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Stop()
	review := question(workflow.Review)
	review.Agent = "first"
	if _, err := app.StartSession(t.Context(), root, review); !errors.Is(err, session.ErrBusy) {
		t.Errorf("a stage beside the loop: %v", err)
	}
	for seen, found := 0, false; !found; {
		var events []session.Event
		if events, seen = one.Next(t.Context(), seen); len(events) == 0 {
			t.Fatal("the agent did not start")
		}
		for _, event := range events {
			found = found || event.Agent != nil && event.Task+" "+event.Stage == "T01 2-test"
		}
	}
	if err := one.Stop(); err != nil {
		t.Error(err)
	}
	same(t, one.Wait(), session.End{Code: 1, Stopped: true})
	metrics, err := app.ReadMetrics(t.Context(), root, app.MetricsFilter{})
	if err != nil || len(metrics.Attempts) != 1 || metrics.Attempts[0].Tool == nil || *metrics.Attempts[0].Tool != "first" ||
		metrics.Attempts[0].Outcome == nil || *metrics.Attempts[0].Outcome != "cancelled" {
		t.Errorf("the record is %+v, %v", metrics, err)
	}
}
