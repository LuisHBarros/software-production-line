package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

const (
	tips       = ".production-line/features/tips"
	archive    = "docs/archive"
	buildStage = "3-build"
	redStage   = "2-test"
)

// begin is when the first attempt of a test starts.
var begin = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

// The screens show the time of the person.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}

// history adds to the database of a project.
type history struct {
	*testing.T
	project string
	db      *store.Store
	at      time.Time
}

func historyOf(t *testing.T, project string) *history {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &history{t, project, db, begin}
}

func (h *history) check(err error) {
	h.Helper()
	if err != nil {
		h.Fatal(err)
	}
}

// add adds an attempt of a run of its own, an hour after the one before it.
func (h *history) add(feature, task, stage string, change func(*store.Attempt)) store.Attempt {
	h.Helper()
	run := store.Run{Kind: store.Loop, Feature: feature, Worktree: h.project, StartSHA: "a1", Adapter: new("stub"), StartedAt: h.at}
	h.check(h.db.AddRun(h.Context(), &run))
	attempt := store.Attempt{RunID: run.ID, Task: &task, Stage: stage, BeforeSHA: "a1", StartedAt: h.at}
	if change != nil {
		change(&attempt)
	}
	h.check(h.db.StartAttempt(h.Context(), &attempt))
	h.at = h.at.Add(time.Hour)
	return attempt
}

// imported adds what an import found: an attempt that started at a time, of a run that has just been added.
func (h *history) imported(task, stage string, outcome store.AttemptOutcome, at time.Time) {
	h.Helper()
	run := store.Run{Kind: store.Import, Feature: tips, Worktree: h.project, StartSHA: "a1", StartedAt: h.at, EndedAt: &h.at}
	attempts := []store.Attempt{{Task: &task, Stage: stage, BeforeSHA: "a1", StartedAt: at, Outcome: &outcome}}
	all, err := h.db.AllAttempts(h.Context())
	h.check(err)
	h.check(h.db.AddImport(h.Context(), &run, attempts, int64(len(all))))
}

func (h *history) intervene(feature string, kind store.InterventionKind, source store.InterventionSource, evidence string) {
	h.Helper()
	one := store.Intervention{Feature: feature, At: h.at, Kind: kind, Source: source, Evidence: evidence, Ref: evidence}
	h.check(h.db.AddIntervention(h.Context(), &one))
	h.at = h.at.Add(time.Minute)
}

// ended says how an attempt ended, and after how long.
func ended(outcome store.AttemptOutcome, took time.Duration) func(*store.Attempt) {
	return func(a *store.Attempt) { a.Outcome, a.EndedAt = &outcome, new(a.StartedAt.Add(took)) }
}

func costs(nano int64, source store.CostSource) func(*store.Attempt) {
	return func(a *store.Attempt) { a.CostNanoUSD, a.CostSource = &nano, &source }
}

func about(risk, model string) func(*store.Attempt) {
	return func(a *store.Attempt) { a.Risk, a.Model = &risk, &model }
}

func all(changes ...func(*store.Attempt)) func(*store.Attempt) {
	return func(a *store.Attempt) {
		for _, change := range changes {
			change(a)
		}
	}
}

// log writes the log of an attempt.
func (h *history) log(name, text string) func(*store.Attempt) {
	h.Helper()
	directory, err := store.Directory(h.project)
	h.check(err)
	h.check(os.MkdirAll(filepath.Join(directory, "logs"), 0o700))
	h.check(os.WriteFile(filepath.Join(directory, "logs", name), []byte(text), 0o600))
	return func(a *store.Attempt) { a.LogPath = new("logs/" + name) }
}

// measured is a project with some history: the feature of the branch, and an older one whose directory is gone.
func measured(t *testing.T) string {
	t.Helper()
	project := ready(t)
	before := head(t, project)
	write(t, project, "tip.go", "package bill\n\nfunc Tip(total int) int { return total / 10 }\n")
	commit(t, project, "feat: tips\n\nProduction-Line: tips/T01 build")
	after := head(t, project)

	h := historyOf(t, project)
	h.add(archive, "T01", buildStage, all(ended(store.TimedOut, time.Hour), about("High", "sonnet"), costs(2_000_000_000, store.Reported)))
	red := h.add(tips, "T01", redStage, all(ended(store.RedValid, 42*time.Second), about("Low", "opus"), costs(12_345_678, store.Estimated)))
	h.check(h.db.SetRedVerdict(t.Context(), store.RedVerdict{AttemptID: red.ID, Valid: true, Evidence: "tips T01: red is valid\n\nfail\tTestTip\n"}))
	h.add(tips, "T01", buildStage, all(ended(store.Failed, 250*time.Second), about("Low", "opus"), costs(1_000_000_000, store.Reported),
		func(a *store.Attempt) { a.Reason = new("the checks fail") }))
	h.intervene(tips, store.Restart, store.Inferred, "run 4 started after run 3 had FAILED, and its input was a terminal")
	h.intervene(tips, store.Decision, store.Explicit, "0123456789 sets "+tips+"/PLAN.md:3 Status APPROVED")
	h.intervene(archive, store.Decision, store.Explicit, "9876543210 sets docs/archive/PLAN.md:3 Status APPROVED")
	built := h.add(tips, "T01", buildStage, all(ended(store.Accepted, 750*time.Second), about("Low", "opus"),
		h.log("T01.log", "go test ./...\nok bill 0.01s\n\x1b[32mpassed\x1b[0m\n"),
		func(a *store.Attempt) {
			a.BeforeSHA, a.AfterSHA, a.Tool, a.TokensIn, a.TokensOut = before, &after, new("claude"), new(int64(1200)), new(int64(34))
		}))
	for i, text := range []string{"== T01 3-build", "ralph: warning: the session made no commit", "ralph: finished T01: " + after[:7]} {
		kind := []string{"session", "warning", "finished"}[i]
		event := store.Event{RunID: built.RunID, AttemptID: &built.ID, At: h.at.Add(time.Duration(i) * time.Second), Kind: kind, Text: text}
		h.check(h.db.AddEvent(t.Context(), &event))
	}
	h.check(h.db.AddEvent(t.Context(), &store.Event{RunID: built.RunID, At: h.at, Kind: "result", Text: "ralph: DONE: of the run"}))
	rejected := h.add(tips, "T02", redStage, all(ended(store.RedRejected, 90*time.Second), about("High", "sonnet")))
	h.check(h.db.SetRedVerdict(t.Context(), store.RedVerdict{AttemptID: rejected.ID, Reasons: new("TestTax passes\nTestVat was there before"),
		Evidence: "tips T02: red is not valid\n"}))
	h.add(tips, "T02", redStage, nil)
	h.check(h.db.Close()) // so that all of it is in one file
	return project
}

// measure opens the metrics of a project.
func measure(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	p.press(letter('m'))
	if !strings.Contains(p.screen(), "─ Metrics ─") {
		t.Fatalf("m does not open the metrics:\n%s", p.screen())
	}
	return p
}

// openAttempt chooses an attempt by the start of its line, and opens it.
func (p *person) openAttempt(name string) {
	p.Helper()
	p.press(start)
	for range 20 {
		if strings.Contains(p.screen(), "> "+name) {
			p.press(enter)
			contains(p.T, p.screen(), "─ "+name+" ─")
			return
		}
		p.press(down)
	}
	p.Fatalf("there is no attempt %s:\n%s", name, p.screen())
}

func TestMetricsViews(t *testing.T) {
	project := measured(t)
	measure(t, project, sizes[0]) // fails at once if there is no such screen
	for name, test := range map[string]struct {
		keys []tea.KeyPressMsg
		wait string // for what the app reads after the keys, if anything
	}{
		"list":          {nil, ""},
		"interventions": {[]tea.KeyPressMsg{end}, ""},
		"attempt":       {[]tea.KeyPressMsg{down, down, enter}, "claude"},
		"log":           {[]tea.KeyPressMsg{down, down, enter}, "claude"},
		"diff":          {[]tea.KeyPressMsg{down, down, enter}, "claude"},
		"filter":        {[]tea.KeyPressMsg{letter('f')}, ""},
		"values":        {[]tea.KeyPressMsg{letter('f'), down, down, enter, down}, ""},
		"help":          {[]tea.KeyPressMsg{help}, ""},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				s := open(t, project, size, "Blockers")
				s.press(letter('m'))
				s.waitFor("First pass")
				s.press(test.keys...)
				if test.wait != "" {
					s.waitFor(test.wait)
				}
				switch name {
				case "log":
					s.press(end)
				case "diff":
					s.press(letter('d'))
					s.waitFor("added tip.go")
				}
				s.press(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
				golden.RequireEqual(t, withoutSHAs(s.last()))
			})
		}
	}
}

func TestTheFiguresOfAFeature(t *testing.T) {
	p := measure(t, measured(t), sizes[1])
	contains(t, p.screen(), "Filter     feature "+tips+" ",
		"Attempts   5 · 2 retries", "1 accepted · 1 expected Red · 1 rejected Red · 1 failed · 1 unknown",
		"First pass 0% · 0 of 1 finished task", "median 2m 50s · p95 12m 30s · 4 of 5 attempts",
		"Per task   $1.01 · partial · partly estimated · 1 task",
		"Cost       $1.01 · partial · 2 of 5 attempts",
		"1 reported $1.00 · 1 estimated $0.0123", "Decisions  1 explicit", "Inferred   1 intervention",
		"> T02 2-test #2 · unknown · unknown risk", "unknown time · unknown cost · unknown model",
		"T01 2-test #1 · expected Red · Low", "Dec 26 10:00 · 42s · $0.0123 estimated · opus",
		"─ Explicit decisions · 1 ─", "─ Inferred interventions · 1 ─")
	lacks(t, p.screen(), "archive", "$0 ")
}

// Git hides the sessions that failed, so tasks that an import shows are not in the rate as if nothing had failed.
func TestTheFiguresSayWhichTasksAnImportLeavesOut(t *testing.T) {
	project := ready(t)
	h := historyOf(t, project)
	h.imported("T01", buildStage, store.Accepted, h.at)
	p := measure(t, project, sizes[1])
	contains(t, p.screen(), "First pass unknown · 1 imported task, left out ",
		"Per task   unknown cost · 0 tasks · 1 task with an imported session, left out ")

	h.imported("T02", buildStage, store.Accepted, h.at)
	h.imported("T03", redStage, store.RedValid, h.at)
	h.add(tips, "T03", buildStage, all(ended(store.Accepted, time.Minute), costs(1_000_000_000, store.Reported)))
	h.add(tips, "T04", buildStage, all(ended(store.Accepted, time.Minute), costs(2_000_000_000, store.Reported)))
	p = measure(t, project, sizes[1])
	contains(t, p.screen(), "First pass 50% · 1 of 2 finished tasks · 1 partly imported, so not passed · 2 imported tasks, left out ",
		"Per task   $3.00 · 1 task · 3 tasks with an imported session, left out ", "Cost       $3.00 · partial · 2 of 5 attempts ")

	h.add(tips, "T04", buildStage, ended(store.Failed, time.Minute))
	p = measure(t, project, sizes[0])
	contains(t, p.screen(), "First pass 50% · 1 of 2 finished tasks · 1 partly", "Per task   $3.00 · partial · 1 task · 3 tasks with")
}

// The import comes last, but its session was the first one.
func TestAnImportedAttempt(t *testing.T) {
	project := ready(t)
	h := historyOf(t, project)
	h.add(tips, "T02", buildStage, all(ended(store.Accepted, time.Minute), about("Low", "opus"), costs(1_000_000_000, store.Reported)))
	h.imported("T01", buildStage, store.Accepted, begin.Add(-24*time.Hour))
	h.check(h.db.Close()) // so that all of it is in one file
	for name, test := range map[string]struct {
		keys []tea.KeyPressMsg
		wait string // for what the app reads after the keys, if anything
	}{
		"list":    {[]tea.KeyPressMsg{down}, ""},
		"attempt": {[]tea.KeyPressMsg{down, enter}, "Outcome"},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				s := open(t, project, size, "Blockers")
				s.press(letter('m'))
				s.waitFor("First pass")
				s.press(test.keys...)
				if test.wait != "" {
					s.waitFor(test.wait)
				}
				s.press(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
				golden.RequireEqual(t, withoutSHAs(s.last()))
			})
		}
	}
}

// Those that started at the same time have the one that was added last at the top.
func TestTheAttemptThatStartedLastIsAtTheTop(t *testing.T) {
	project := ready(t)
	h := historyOf(t, project)
	add := func(task string, at time.Time) {
		t.Helper()
		h.at = at
		h.add(tips, task, buildStage, ended(store.Accepted, time.Minute))
	}
	add("T03", begin.Add(time.Hour))
	add("T05", begin.Add(3*time.Hour))
	add("T04", begin.Add(2*time.Hour))
	h.imported("FIX-001", redStage, store.RedValid, begin)
	h.imported("FIX-001", buildStage, store.Accepted, begin)
	p := measure(t, project, sizes[0])
	for i, want := range []struct{ name, line, started string }{
		{"T05 3-build #1", " · accepted · unknown risk ", "12:00:00"},
		{"T04 3-build #1", " · accepted · unknown risk ", "11:00:00"},
		{"T03 3-build #1", " · accepted · unknown risk ", "10:00:00"},
		{"FIX-001 3-build #1", " · accepted · imported · ", "09:00:00"},
		{"FIX-001 2-test #1", " · expected Red · imported · ", "09:00:00"},
	} {
		if i > 0 {
			p.press(down)
		}
		contains(t, p.screen(), "> "+want.name+want.line)
		p.press(enter)
		contains(t, p.screen(), "─ "+want.name+" ─", "Started  2026-12-26 "+want.started)
		if strings.Contains(want.line, "imported") {
			contains(t, p.screen(), "│ Imported from the commits")
		} else {
			lacks(t, p.screen(), "Imported")
		}
		p.press(escape)
	}
}

// Without a feature they are about the whole project. Then each line says which feature it is about.
func TestTheFiguresOfAProject(t *testing.T) {
	project := measured(t)
	git(t, project, "switch", "-qc", "feature/other")
	p := use(t, project, size{120, 60})
	contains(t, p.screen(), "Choose one", "m metrics")
	p.press(letter('m'))
	contains(t, p.screen(), "Filter     every feature ", "Attempts   6", "1 timed out", "$3.01", "    "+archive, "    "+tips,
		"Decisions  2 explicit", "decision · Dec 26 12:02 · "+archive)
	p.press(escape)
	contains(t, p.screen(), "Choose one")
}

func TestMetricsWithoutAnyAttempt(t *testing.T) {
	p := measure(t, ready(t), sizes[0])
	contains(t, p.screen(), "Attempts   0 · 0 retries", "First pass unknown · no finished task", "Duration   unknown · 0 of 0 attempts",
		"Per task   unknown cost · 0 tasks", "Cost       unknown · 0 of 0 attempts", "─ Attempts · 0 ─")
	lacks(t, p.screen(), "enter open", "$", "partial")
	p.press(enter, tab, backTab, pageDown, pageUp, end)
	contains(t, p.screen(), "─ Inferred interventions · 0 ─", "╰")
	p.press(start)
	contains(t, p.screen(), "─ Metrics ─")
	p.press(escape)
	contains(t, p.screen(), "Next action", "m metrics")
}

func TestMoveInTheMetrics(t *testing.T) {
	p := measure(t, measured(t), sizes[0])
	const last = "> restart"
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{
		{up, "> T02 2-test #2"}, {down, "> T02 2-test #1"}, {letter('j'), "> T01 3-build #2"}, {letter('k'), "> T02 2-test #1"},
		{tab, "> decision"}, {tab, last}, {tab, last}, {backTab, "> decision"}, {down, last}, {down, last},
		{backTab, "> decision"}, {backTab, "> T02 2-test #2"}, {end, last}, {up, "> decision"}, {up, "> T01 2-test #1"},
		{backTab, "> T02 2-test #2"}, {pageDown, last}, {pageDown, last}, {pageUp, "> T02 2-test #2"},
		{start, "─ Metrics ─"},
	} {
		p.press(step.key)
		if !strings.Contains(p.screen(), step.want) {
			t.Fatalf("step %d: %q is not there:\n%s", i, step.want, p.screen())
		}
	}
}

// The figures do not fit on such a screen. The arrows come to all lines, and enter opens only what can be seen.
func TestTheFiguresInALowTerminal(t *testing.T) {
	p := measure(t, measured(t), sizes[0])
	p.resize(size{60, 8})
	seen := p.screen()
	lacks(t, seen, "enter open", ">")
	p.press(enter)
	contains(t, p.screen(), "─ Metrics ─")
	for range 200 {
		p.press(down)
		seen += p.screen()
	}
	contains(t, seen, "First pass", "Decisions  1", "> T02 2-test #2", "> T01 2-test #1", "> restart", "was a terminal", "enter open")
	contains(t, p.screen(), "╰")
	for range 200 {
		p.press(up)
	}
	contains(t, p.screen(), "─ Metrics ─")
}

func TestTheListStaysOnTheScreen(t *testing.T) {
	p := measure(t, measured(t), sizes[0])
	p.press(end)
	for _, larger := range []size{{120, 24}, {120, 30}, sizes[0], {120, 12}} {
		p.resize(larger)
		contains(t, p.screen(), "> restart")
		if p.row(p.size.height-2) == "" {
			t.Errorf("there are empty rows below the list:\n%s", p.screen())
		}
	}
}

func TestFilterTheMetrics(t *testing.T) {
	p := measure(t, measured(t), sizes[1])
	p.press(letter('f'))
	contains(t, p.screen(), "─ Filter by ─", "> feature "+tips, "  every risk", "  every stage", "  every model", "enter values")
	p.press(up, down, enter)
	contains(t, p.screen(), "─ Filter by risk ─", "> every risk", "  unknown risk", "  High", "  Low", "enter take")
	p.press(escape)
	contains(t, p.screen(), "─ Filter by ─", "> every risk")
	p.press(enter, down, down, down, down, down, enter)
	contains(t, p.screen(), "─ Metrics ─", "risk Low", "Attempts   3 · 1 retry", "Per task   $1.01",
		"The filters for risk, stage and model do not count here", "Decisions  1 explicit")
	lacks(t, p.screen(), "T02")

	// What is unknown is a value too.
	p.press(letter('f'), down, enter)
	contains(t, p.screen(), "> Low")
	p.press(up, up, enter)
	contains(t, p.screen(), "feature "+tips+" · unknown risk ", "Attempts   1 ", "> T02 2-test #2")

	p.press(letter('f'), down, enter, up, up, enter, letter('f'), enter)
	contains(t, p.screen(), "─ Filter by feature ─", "> "+tips, "  "+archive, "  every feature")
	p.press(down, down, down, up, up, up, up, down, enter)
	contains(t, p.screen(), "feature "+tips+"  ")
	p.press(letter('f'), escape)
	contains(t, p.screen(), "─ Metrics ─", "Attempts   5")
	p.press(escape)
	contains(t, p.screen(), "Next action")
}

// Nobody has worked on this feature, but it stays among the values.
func TestFilterFromAFeatureWithoutAttempts(t *testing.T) {
	project := ready(t)
	historyOf(t, project).add(archive, "T01", buildStage, ended(store.Accepted, time.Minute))
	p := measure(t, project, sizes[1])
	contains(t, p.screen(), "Attempts   0")
	p.press(letter('f'), enter)
	contains(t, p.screen(), "> "+tips, "  "+archive)
	p.press(down, enter)
	contains(t, p.screen(), "Attempts   1", "100% · 1 of 1 finished task", "> T01 3-build #1 · accepted")
}

func TestAnAttemptShowsWhatItWasAskedForAndWhatItUsed(t *testing.T) {
	project := ready(t)
	h := historyOf(t, project)
	asked := func(model, reported, rule string) func(*store.Attempt) {
		return func(a *store.Attempt) {
			a.Tool, a.Model, a.ReportedModel, a.RouteRule = new("claude"), &model, &reported, &rule
		}
	}
	h.add(tips, "T01", redStage, all(ended(store.RedValid, time.Minute), asked("opus", "opus-5", "stage 2-test")))
	h.add(tips, "T01", buildStage, all(ended(store.Accepted, time.Minute), asked("opus-5", "opus-5", "risk\x1b[31m Low")))
	p := measure(t, project, size{120, 60})
	if screen := p.screen(); strings.Count(screen, "unknown cost · opus-5") != 2 {
		t.Errorf("the list does not have the model of both attempts\n%s", screen)
	}
	p.openAttempt("T01 2-test #1")
	contains(t, p.screen(), "Agent    claude · opus-5 · unknown effort", "Asked    opus ", "Route    stage 2-test ")
	p.press(escape)
	p.openAttempt("T01 3-build #1")
	contains(t, p.screen(), "Agent    claude · opus-5 · unknown effort", "Route    risk?[31m Low")
	if screen := p.screen(); strings.Contains(screen, "Asked") {
		t.Errorf("it says twice what it was asked for\n%s", screen)
	}
}

func TestOpenAnAttempt(t *testing.T) {
	p := measure(t, measured(t), size{120, 60})
	p.openAttempt("T01 3-build #2")
	contains(t, p.screen(), "Outcome  accepted", "Feature  "+tips, "Risk     Low", "Started  2026-12-26 12:03:00", "Duration 12m 30s",
		"Cost     unknown ", "Tokens   1200 in · 34 out", "Agent    claude · opus · unknown effort",
		"Retry    the attempt before it did not work", "─ Events · 3 ─", "13:03:00 session: == T01 3-build",
		"13:03:01 warning: ralph: warning: the session made no commit", "─ Red evidence ─", "│ none", ".git/spl/logs/T01.log", "ok bill 0.01s",
		"│ passed ")
	lacks(t, p.screen(), "of the run", "[32m")

	p.press(letter('d'))
	contains(t, p.row(pointsRow), "Before ", " → After ")
	p.expectRow(firstRow, "added tip.go")
	contains(t, p.screen(), "+ func Tip(total int) int")
	p.press(escape)
	contains(t, p.screen(), "─ T01 3-build #2 ─")
	p.press(escape)
	contains(t, p.screen(), "> T01 3-build #2")
}

func TestTheRedEvidenceOfAnAttempt(t *testing.T) {
	p := measure(t, measured(t), sizes[1])
	p.openAttempt("T01 2-test #1")
	contains(t, p.screen(), "Outcome  expected Red", "│ valid ", "tips T01: red is valid", "fail    TestTip", "Cost     $0.0123 estimated",
		"─ Events · 0 ─", "Before   Git no longer has the commit a1", "After    nobody knows the commit")
	lacks(t, p.screen(), "d diff")
	p.press(letter('d'))
	contains(t, p.screen(), "─ T01 2-test #1 ─")
	p.press(escape)
	p.openAttempt("T02 2-test #1")
	contains(t, p.screen(), "Outcome  rejected Red", "│ not valid ", "│ TestTax passes ", "│ TestVat was there before ")
	p.press(escape)
	p.openAttempt("T01 3-build #1")
	contains(t, p.screen(), "Outcome  failed: the checks fail", "Cost     $1.00 reported")
}

// numberedLog is a project with an attempt whose log has many lines.
func numberedLog(t *testing.T, lines int, line string) string {
	t.Helper()
	project := ready(t)
	h := historyOf(t, project)
	var text strings.Builder
	for i := range lines {
		fmt.Fprintf(&text, line+"\n", i+1)
	}
	h.add(tips, "T01", buildStage, all(ended(store.Accepted, time.Minute), h.log("long.log", text.String())))
	return project
}

func TestScrollAnAttempt(t *testing.T) {
	p := measure(t, numberedLog(t, 100, "line %d"), sizes[0])
	p.openAttempt("T01 3-build #1")
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string // in the first row
	}{
		{up, "╭─ T01 3-build #1 ─"}, {down, "│ Outcome  accepted"}, {letter('k'), "╭─ T01 3-build #1 ─"}, {tab, "╭─ Events"},
		{tab, "╭─ Red evidence"}, {tab, "╭─ Log"}, {tab, "╭─ Log"}, {down, "│ .git/spl/logs/long.log"}, {down, "│   "}, {down, "│ line 1 "},
		{pageDown, "│ line 20 "}, {pageUp, "│ line 1 "}, {backTab, "╭─ Log"}, {letter('G'), "│ line 83 "}, {down, "│ line 83 "},
		{backTab, "╭─ Log"}, {backTab, "╭─ Red evidence"}, {letter('g'), "╭─ T01 3-build #1 ─"},
	} {
		p.press(step.key)
		if got := p.row(0); !strings.HasPrefix(got, step.want) {
			t.Errorf("step %d: the first row is %q, want %q", i, got, step.want)
		}
	}
	// In another width the same line stays at the top.
	p.press(tab, tab, tab, down, down, down, pageDown)
	p.expectRow(0, "│ line 20 ")
	p.resize(size{30, 20})
	p.expectRow(0, "│ line 20 ")
	p.resize(size{120, 200})
	p.expectRow(0, "╭─ T01 3-build #1 ─")
}

// A line can be longer than the screen, and nothing in it controls the terminal.
func TestALogWithLongAndStrangeLines(t *testing.T) {
	p := measure(t, numberedLog(t, 40, strings.Repeat("料金 word ", 30)+"\x1b[2J\x1b]0;title\a %d"), sizes[0])
	p.openAttempt("T01 3-build #1")
	p.press(end)
	contains(t, strings.ReplaceAll(p.screen(), " │\n│ ", ""), "^[[2J^[]0;title^G 40")
	if strings.Contains(p.colored(), "\x1b[2J") {
		t.Error("the log can clear the screen")
	}
	for range 30 {
		p.press(pageUp)
		p.screen()
	}
	p.expectRow(0, "╭─ T01 3-build #1 ─")
}

// Another program can have locked or damaged the database. The rest of the app still works.
func TestTheMetricsShowAnError(t *testing.T) {
	project := measured(t)
	p := use(t, project, sizes[0])
	directory, err := store.Directory(project)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(directory, "spl.db")
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	damage := func() {
		t.Helper()
		move(file, file+"-kept")
		if err := os.WriteFile(file, []byte(strings.Repeat("no database", 100)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	damage()
	p.press(letter('m'))
	contains(t, p.screen(), "─ Error ─", "spl.db", "esc back")
	lacks(t, p.screen(), "filter", "open")
	p.press(down, up, enter, letter('f'), tab)
	contains(t, p.screen(), "─ Error ─")
	p.press(escape)
	contains(t, p.screen(), "Next action")

	move(file+"-kept", file)
	p.press(letter('m'))
	contains(t, p.screen(), "> T02 2-test #2")
	damage()
	p.press(enter)
	contains(t, p.screen(), "─ Error ─", "esc back")
	lacks(t, p.screen(), "d diff")
	p.press(down, up, letter('d'), escape)
	contains(t, p.screen(), "> T02 2-test #2")
	p.press(escape, letter('f'), escape, letter('d'))
	p.expectRow(firstRow, "added tip.go")
}

// The answer comes after the person went on. It must not change what they see now.
func TestOldAnswersDoNotChangeTheMetrics(t *testing.T) {
	p := measure(t, measured(t), sizes[1])
	late := func(key tea.KeyPressMsg) tea.Cmd {
		t.Helper()
		app, answer := p.app.Update(key)
		if p.app = app; answer == nil {
			t.Fatalf("%s asks for nothing", key)
		}
		return answer
	}
	first := late(enter)
	contains(t, p.screen(), "Reading the attempt…", "esc back")
	p.press(escape)
	p.run(first)
	contains(t, p.screen(), "─ Metrics ─")
	p.press(down)
	second := late(enter)
	p.run(first)
	contains(t, p.screen(), "Reading the attempt…")
	p.run(second)
	contains(t, p.screen(), "─ T02 2-test #1 ─")

	p.press(escape, escape)
	first = late(letter('m'))
	contains(t, p.screen(), "Reading the metrics…", "esc back")
	p.press(letter('f'), enter, tab, escape)
	p.run(first)
	contains(t, p.screen(), "Next action")
	second = late(letter('m'))
	p.run(first)
	contains(t, p.screen(), "Reading the metrics…")
	p.run(second)
	contains(t, p.screen(), "─ Metrics ─")
}

func TestHelpOfTheMetrics(t *testing.T) {
	p := measure(t, measured(t), sizes[1])
	p.press(help)
	contains(t, p.screen(), "Keys", "filter by feature, risk, stage or model")
	p.press(escape, enter, help)
	contains(t, p.screen(), "Keys", "show what its commits change")
	p.press(help)
	contains(t, p.screen(), "─ T02 2-test #2 ─")
}

func TestTheMetricsInATinyTerminal(t *testing.T) {
	p := measure(t, measured(t), sizes[0])
	for _, tiny := range []size{{1, 1}, {5, 2}, {20, 5}, {200, 1}, {0, 0}} {
		p.send(tea.WindowSizeMsg{Width: tiny.width, Height: tiny.height})
		p.press(down, up, tab, end, backTab, pageUp, pageDown, start, letter('f'), enter, down, escape, escape,
			enter, tab, end, letter('d'), escape, escape, help, help)
		p.colored()
	}
	p.resize(sizes[0])
	p.press(escape, escape, escape, letter('m'))
	contains(t, p.screen(), "─ Metrics ─")
}
