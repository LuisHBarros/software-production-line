package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// follows reads the log of a session until its end, and has a line for each entry.
func follows(t *testing.T, root, feature string, one *app.Session) (log string, ending app.Ending) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	follower := app.Follow(root, feature, one)
	var lines []string
	for {
		entries, end := follower.Next(ctx)
		for _, entry := range entries {
			where := strings.TrimSpace(entry.Task + " " + entry.Stage)
			lines = append(lines, where+" "+string(entry.Kind)+": "+strings.Join(entry.Lines, " | "))
			if entry.At.IsZero() {
				t.Errorf("nobody knows when %q was", lines[len(lines)-1])
			}
		}
		if end != nil {
			if more, _ := follower.Next(ctx); len(more) > 0 {
				t.Errorf("after the end there is %+v", more)
			}
			return strings.Join(lines, "\n"), *end
		}
		if ctx.Err() != nil || len(entries) == 0 {
			t.Fatalf("the log has no end:\n%s", strings.Join(lines, "\n"))
		}
	}
}

// startsLoop starts the loop for the feature of the Go fixture, for one task.
func startsLoop(t *testing.T, root string, agent testagent.Agent) *app.Session {
	t.Helper()
	one, err := app.StartLoop(root, []string{"--agent", agent.Adapter(t, "first"), goTips, "1"}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { one.Stop() })
	return one
}

func hasAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("there is no %q in\n%s", want, text)
		}
	}
}

func TestTheLogOfAStage(t *testing.T) {
	a := newAlone(t)
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	log, ending := follows(t, a.root, goTips, one)
	first, rest, _ := strings.Cut(log, "\n")
	same(t, first, "4-review session: 4-review")
	hasAll(t, rest, "4-review log: The agent uses the model large", "4-review tool: edit", "4-review output: ", "4-review log: 1000 tokens in, 100 out")
	if strings.Contains(log, " printed: ") || strings.Count(log, "tool: edit") != 1 {
		t.Errorf("something is there twice:\n%s", log)
	}
	same(t, ending.Outcome+": "+ending.Text, "DONE: DONE: 4-review")
	if ending.Missed != nil || ending.Problem != nil || len(ending.Steps) == 0 {
		t.Errorf("the end is %+v", ending)
	}
}

func TestTheLogOfALoop(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{})
	log, ending := follows(t, root, goTips, startsLoop(t, root, agent))
	var kinds []string
	for line := range strings.Lines(log) {
		kind, _, _ := strings.Cut(line, ":")
		if len(kinds) == 0 || kinds[len(kinds)-1] != kind {
			kinds = append(kinds, kind)
		}
	}
	same(t, kinds, []string{"T01 2-test session", "T01 2-test tool", "T01 2-test output", "T01 2-test log", "T01 2-test red", "T01 2-test accepted",
		"T01 3-build session", "T01 3-build tool", "T01 3-build output", "T01 3-build log", "T01 3-build accepted"})
	same(t, ending.Outcome+": "+ending.Text, "LIMIT: LIMIT: 1 tasks finished, next is FIX-001")
	hasAll(t, strings.Join(ending.Steps, "\n"), "Start the loop again")
}

// The cause that the agent names is in the text for the person, and what it says is there once.
func TestTheLogOfASessionThatFails(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{Steps: []testagent.Step{{Cause: "quota"}}})
	log, ending := follows(t, root, goTips, startsLoop(t, root, agent))
	hasAll(t, log, "T01 2-test failure: The quota is used up.")
	same(t, ending.Outcome+": "+ending.Text, "FAILED: FAILED T01 2-test: the session failed (exit 1)")
	hasAll(t, strings.Join(ending.Steps, "\n"), "quota")

	a := newAlone(t, testagent.Step{Cause: "auth"})
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	log, ending = follows(t, a.root, goTips, one)
	if strings.Count(log, testagent.Causes["auth"]) != 1 {
		t.Errorf("the log does not have the reason once:\n%s", log)
	}
	hasAll(t, strings.Join(ending.Steps, "\n"), "Sign in", "Start the stage again")
}

// The person who stops a session sees that, also if the session says something else last.
func TestTheEndAfterAStop(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{Limit: 60, Steps: []testagent.Step{{Hangs: true}}})
	one := startsLoop(t, root, agent)
	follower := app.Follow(root, goTips, one)
	for heard := false; !heard; {
		entries, ending := follower.Next(t.Context())
		if ending != nil || len(entries) == 0 {
			t.Fatalf("it ends with %+v", ending)
		}
		for _, entry := range entries {
			heard = heard || entry.Kind == app.EntrySession
		}
	}
	if err := one.Stop(); err != nil {
		t.Fatal(err)
	}
	_, ending := follows(t, root, goTips, one)
	same(t, ending.Outcome+": "+ending.Text, "CANCELLED: CANCELLED T01 2-test: interrupted")
}

// An adapter of a project can have no events. Then what it prints is the log.
func TestTheLogOfAnAdapterWithoutEvents(t *testing.T) {
	a := newAlone(t)
	r := repo{t, os.Getenv("SPL_FRAMEWORK_DIR")}
	r.write("adapters/plain.sh", "#!/bin/sh\ncat >/dev/null\necho first\nprintf 'a\\033[31mb\\007\\n' >&2\nexit 3\n")
	if err := os.Chmod(filepath.Join(r.root, "adapters/plain.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n- Stage 4-review: plain, -, -\n")
	a.git("commit", "-qam", "another tool")
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	log, ending := follows(t, a.root, goTips, one)
	hasAll(t, log, "4-review printed: first", "4-review printed: ab?")
	same(t, ending.Outcome, "FAILED")
}

// Without a record spl does not hear what the loop does, but the person still learns how it ended.
func TestTheEndOfALoopWithoutARecord(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{})
	repo{t, root}.write(".git/spl", "no directory")
	_, ending := follows(t, root, goTips, startsLoop(t, root, agent))
	if ending.Outcome != "UNKNOWN" || ending.Missed == nil || !strings.Contains(ending.Text, "exit 0") || len(ending.Steps) == 0 {
		t.Errorf("the end is %+v", ending)
	}
}
