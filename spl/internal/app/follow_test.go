package app_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// follows reads the log of a session until its end, and has a line for each entry.
func follows(t *testing.T, root, feature string, one *app.Session) (log string, ending app.Ending) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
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
		if len(entries) == 0 {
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

// hears waits for an entry of that kind while the session runs.
func hears(t *testing.T, follower *app.Follower, kind app.EntryKind) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for {
		entries, ending := follower.Next(ctx)
		if slices.ContainsFunc(entries, func(entry app.Entry) bool { return entry.Kind == kind }) {
			return
		}
		if ending != nil || ctx.Err() != nil {
			t.Fatalf("while it runs, the log has no entry of the kind %s. Its end is %+v", kind, ending)
		}
	}
}

// endOf is nil if the time is over first.
func endOf(ctx context.Context, follower *app.Follower) (ending *app.Ending) {
	for ending == nil && ctx.Err() == nil {
		_, ending = follower.Next(ctx)
	}
	return ending
}

// The person who stops a session sees that, also if the session says something else last.
func TestTheEndAfterAStop(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{Limit: 60, Steps: []testagent.Step{{Hangs: true}}})
	one := startsLoop(t, root, agent)
	follower := app.Follow(root, goTips, one)
	hears(t, follower, app.EntrySession)
	ends := make(chan *app.Ending, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for range cap(ends) { // at its end the app asks too, while the screen that is gone still waits
		go func() { ends <- endOf(ctx, follower) }()
	}
	if err := one.Stop(); err != nil {
		t.Fatal(err)
	}
	for range cap(ends) {
		if ending := <-ends; ending == nil {
			t.Error("one of them does not hear of the end")
		} else {
			same(t, ending.Outcome+": "+ending.Text, "CANCELLED: CANCELLED T01 2-test: interrupted")
		}
	}
	if _, ending := follower.Next(ctx); ending == nil {
		t.Error("who asks after the end does not hear of it")
	}
}

// An adapter of a project can have no events. Then what it prints is the log, also while it still runs.
func TestTheLogOfAnAdapterWithoutEvents(t *testing.T) {
	a := newAlone(t)
	r := repo{t, os.Getenv("SPL_FRAMEWORK_DIR")}
	read := filepath.Join(t.TempDir(), "read")
	r.write("adapters/plain.sh", "#!/bin/sh\ncat >/dev/null\necho first\nuntil [ -e '"+read+"' ]; do sleep 0.1; done\nprintf 'a\\033[31mb\\007\\n' >&2\nexit 3\n")
	if err := os.Chmod(filepath.Join(r.root, "adapters/plain.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.write(".production-line/RUN.md", "# Run\n\n## Routing\n\n- Stage 4-review: plain, -, -\n")
	a.git("commit", "-qam", "another tool")
	one, err := a.starts(workflow.Review)
	if err != nil {
		t.Fatal(err)
	}
	hears(t, app.Follow(a.root, goTips, one), app.EntryPrinted)
	if err := os.WriteFile(read, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log, end := follows(t, a.root, goTips, one)
	hasAll(t, log, "4-review printed: first", "4-review printed: ab")
	if strings.ContainsAny(log, "\x1b\a") {
		t.Errorf("the log has a command for the terminal: %q", log)
	}
	same(t, end.Outcome, "FAILED")
}

// The loop runs such adapters too. What it prints itself is there once, and the output of the checks only if somebody needs it.
func TestTheLogOfALoopWithoutEventsOfTheAgent(t *testing.T) {
	root, _ := simulated(t, "", testagent.Script{})
	directory := t.TempDir()
	adapter := func(text string) *app.Session {
		path := filepath.Join(directory, "plain.sh")
		if err := os.WriteFile(path, []byte("#!/bin/bash\ncat >/dev/null\n"+text+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		one, err := app.StartLoop(root, []string{"--agent", path, goTips, "1"}, "", nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { one.Stop() })
		return one
	}
	read := filepath.Join(directory, "read")
	one := adapter(`echo first; until [[ -e ` + read + ` ]]; do sleep 0.1; done; echo last >&2; exit 127`)
	hears(t, app.Follow(root, goTips, one), app.EntryPrinted)
	if err := os.WriteFile(read, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log, ending := follows(t, root, goTips, one)
	same(t, log, "T01 2-test session: T01 2-test\nT01 2-test printed: first\nT01 2-test printed: last")
	same(t, ending.Outcome, "FAILED")

	// An agent that spoke before does not hide what the next adapter says.
	if err := os.Remove(read); err != nil {
		t.Fatal(err)
	}
	one = adapter(`[[ $PL_STAGE == 2-test ]] || { echo "unsupported: effort huge"; until [[ -e ` + read + ` ]]; do sleep 0.1; done; exit 64; }
printf '{"v":1,"event":"output","task":"T01","stage":"2-test","text":"I write it"}\n' >>"$PL_SESSION_FILE"; echo "I write it"; echo "noise of the tool"
printf 'package bill\n\nimport "testing"\n\nfunc TestTips(t *testing.T) { t.Fatal("no tips") }\n' >tips_test.go
git add -A; git commit -qm test -m "Production-Line: tips/T01 test"`)
	hears(t, app.Follow(root, goTips, one), app.EntryPrinted)
	if err := os.WriteFile(read, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log, ending = follows(t, root, goTips, one)
	hasAll(t, log, "T01 2-test output: I write it", "T01 2-test red: ", "T01 3-build printed: unsupported: effort huge")
	if strings.Contains(log, "noise") || strings.Count(log, "I write it") != 1 || strings.Contains(log, "no tips") {
		t.Errorf("the log has more than that:\n%s", log)
	}
	same(t, ending.Text, "FAILED T01 3-build: the session failed (exit 64)")

	// Before the first session, only a failure shows what the checks print.
	root, _ = simulated(t, "", testagent.Script{})
	repo{t, root}.write("bill_test.go", "package bill\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"no bill\") }\n")
	repo{t, root}.git("commit", "-qam", "a broken test")
	log, ending = follows(t, root, goTips, adapter("exit 1"))
	hasAll(t, log, " printed: ", "no bill")
	hasAll(t, ending.Text, "FAILED")
}

// The loop writes that a session starts before it prints that. What comes in between is from the checks before it.
func TestWhatTheChecksPrintIsOfNoSession(t *testing.T) {
	root, framework := testrepo.New(t, "go"), t.TempDir()
	r := repo{t, framework}
	r.write("production-line.md", "")
	r.write("scripts/ralph.sh", `#!/bin/bash
says() { printf '{"v":1,"event":"%s","task":"T01","stage":"%s","text":"%s"}\n' "$@" >>"$PL_SESSION_FILE"; }
does() { printf '{"v":1,"event":"%s","task":"T01","stage":"%s","sha":"'"$(git rev-parse HEAD)"'"}\n' "$@" >>"$PL_EVENTS_FILE"; }
echo '{"v":1,"event":"start"}' >>"$PL_EVENTS_FILE"; does session 2-test; echo "== T01 2-test"
says output 2-test "I write it"; sleep 0.5; does accepted 2-test; echo "one test"
does session 3-build; sleep 0.5; echo "another test"; echo "== T01 3-build"; echo "an old adapter"; echo "== T01 3-build"; sleep 2; echo "the last word"; exit 3
`)
	if err := os.Chmod(filepath.Join(framework, "scripts", "ralph.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPL_FRAMEWORK_DIR", framework)
	one, err := app.StartLoop(root, []string{"--agent", "/bin/true", goTips}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	log, _ := follows(t, root, goTips, one)
	hasAll(t, log, "2-test output: I write it", "3-build printed: an old adapter", "3-build printed: == T01 3-build", "3-build printed: the last word")
	if strings.Contains(log, " test\n") {
		t.Errorf("the log has what the checks print:\n%s", log)
	}
}

// The names of files can have secrets, and stand in the steps.
func TestNoSecretInTheSteps(t *testing.T) {
	const secret = "k3yOfNobody42"
	root, _ := simulated(t, "", testagent.Script{})
	t.Setenv("BILL_TOKEN", secret)
	path := filepath.Join(t.TempDir(), "plain.sh")
	if err := os.WriteFile(path, []byte("#!/bin/bash\ncat >/dev/null\necho \"$BILL_TOKEN\"; echo >\"left-$BILL_TOKEN\"; exit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	one, err := app.StartLoop(root, []string{"--agent", path, goTips, "1"}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	log, ending := follows(t, root, goTips, one)
	all := log + "\n" + strings.Join(ending.Steps, "\n")
	hasAll(t, all, "printed: [redacted]", "not committed: left-[redacted]")
	if strings.Contains(all, secret) {
		t.Errorf("the secret is in\n%s", all)
	}
}

// Without a repository there is no record that says that the loop was cancelled.
func TestTheEndOfACancelThatNobodyRecords(t *testing.T) {
	directory, framework := t.TempDir(), t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(directory))
	repo{t, framework}.write("scripts/ralph.sh", "#!/bin/bash\necho ready; sleep 60\n")
	repo{t, framework}.write("production-line.md", "")
	if err := os.Chmod(filepath.Join(framework, "scripts", "ralph.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPL_FRAMEWORK_DIR", framework)
	one, err := app.StartLoop(directory, []string{goTips}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := one.Stop(); err != nil {
		t.Fatal(err)
	}
	_, ending := follows(t, directory, goTips, one)
	same(t, ending.Outcome+": "+ending.Text, "CANCELLED: CANCELLED: interrupted")
}

// A run that is not in the database says so, and has the same end.
func TestTheEndOfALoopThatIsNotRecorded(t *testing.T) {
	root, agent := simulated(t, "", testagent.Script{})
	repo{t, root}.write(".git/spl", "no directory")
	_, ending := follows(t, root, goTips, startsLoop(t, root, agent))
	if ending.Outcome != "LIMIT" || ending.Missed == nil {
		t.Errorf("the end is %+v", ending)
	}
}

// Without a repository spl cannot listen to the loop, which cannot do anything there either.
func TestTheEndOfALoopThatSaysNothing(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(directory))
	one, err := app.StartLoop(directory, []string{goTips}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	log, ending := follows(t, directory, goTips, one)
	if ending.Outcome != "UNKNOWN" || !strings.HasPrefix(ending.Text, "The loop ended (exit ") || ending.Missed == nil {
		t.Errorf("the end is %+v after\n%s", ending, log)
	}
}
