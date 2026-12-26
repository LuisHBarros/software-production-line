package app_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// recordedCosts adds an accepted attempt for each of these costs in billionths of a dollar, reported and estimated in
// turn, at three tasks. Each takes a third of a second longer than the one before it.
func recordedCosts(t *testing.T, project repo, costs ...int64) {
	t.Helper()
	db, err := store.Open(t.Context(), project.root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	run := store.Run{Kind: store.Loop, Feature: tips, Worktree: project.root, StartSHA: "a1", Adapter: new("stub"), StartedAt: at}
	if err := db.AddRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	for i, cost := range costs {
		source := []store.CostSource{store.Reported, store.Estimated}[i%2]
		attempt := store.Attempt{RunID: run.ID, Task: new(fmt.Sprintf("T0%d", i%3+1)), Stage: "3-build", BeforeSHA: "a1", StartedAt: at,
			EndedAt: new(at.Add(time.Duration(i+1) * time.Second / 3)), Outcome: new(store.Accepted), CostNanoUSD: &cost, CostSource: &source}
		if err := db.StartAttempt(t.Context(), &attempt); err != nil {
			t.Fatal(err)
		}
	}
}

// rounded has the figures of an export as the screen would show them.
type rounded struct {
	firstPass, median, p95, total, reported, estimated, perTask string
}

func roundedFrom(t *testing.T, value func(name string) string) rounded {
	t.Helper()
	billionths := func(name string) int64 {
		number, ok := agents.NanoUSD(value(name))
		if !ok {
			t.Fatalf("%s is %q, which is no decimal number", name, value(name))
		}
		return number
	}
	dollars := func(name string) string { return app.Dollars(billionths(name)) }
	took := func(name string) string { return app.Took(time.Duration(billionths(name))) }
	rate, err := strconv.ParseFloat(value("first_pass_rate"), 64)
	if err != nil {
		t.Fatal(err)
	}
	return rounded{app.Percent(rate), took("median_duration_seconds"), took("p95_duration_seconds"), dollars("total_cost_usd"),
		dollars("reported_cost_usd"), dollars("estimated_cost_usd"), dollars("cost_per_finished_task_usd")}
}

// The export has more digits than the screen, and rounded in the same way they are the same. The costs are close to
// where the rounding changes, so a figure that was rounded before would show.
func TestTheExportsHaveTheFiguresOfTheScreen(t *testing.T) {
	project := newRepo(t)
	recordedCosts(t, project, 1_004_999_999, 333_333_333, 49_999, 1, 2_000_000_001)
	export := func(format string) string {
		t.Helper()
		text, err := app.ExportMetrics(t.Context(), project.root, app.MetricsFilter{}, format)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	screen, err := app.ReadMetrics(t.Context(), project.root, app.MetricsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	cost := screen.Cost
	want := rounded{app.Percent(*screen.FirstPass.Rate), app.Took(*screen.Durations.Median), app.Took(*screen.Durations.P95),
		app.Dollars(*cost.Total), app.Dollars(*cost.Reported.NanoUSD), app.Dollars(*cost.Estimated.NanoUSD), app.Dollars(*cost.PerTask)}
	if known := (rounded{"100%", "1s", "1.7s", "$3.34", "$3.01", "$0.3333", "$1.11"}); want != known {
		t.Errorf("the screen has %+v, want %+v", want, known)
	}

	rows, err := csv.NewReader(strings.NewReader(export("csv"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	fromCSV := func(name string) string {
		for _, row := range rows {
			if row[0] == "figure" && row[1] == name {
				return row[2]
			}
		}
		return ""
	}
	if got := roundedFrom(t, fromCSV); got != want {
		t.Errorf("the CSV has %+v, want %+v", got, want)
	}

	var object map[string]any
	decoder := json.NewDecoder(strings.NewReader(export("json")))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		t.Fatal(err)
	}
	places := map[string]string{"first_pass_rate": "first_pass rate", "median_duration_seconds": "duration_seconds median",
		"p95_duration_seconds": "duration_seconds p95", "total_cost_usd": "cost_usd total", "reported_cost_usd": "cost_usd reported total",
		"estimated_cost_usd": "cost_usd estimated total", "cost_per_finished_task_usd": "cost_usd per_finished_task"}
	fromJSON := func(name string) string {
		value := object["figures"]
		for step := range strings.FieldsSeq(places[name]) {
			inside, _ := value.(map[string]any)
			value = inside[step]
		}
		return fmt.Sprint(value)
	}
	if got := roundedFrom(t, fromJSON); got != want {
		t.Errorf("the JSON has %+v, want %+v", got, want)
	}
}

// spl stored these rows before it hid secrets, or after. Hiding them again must not change what is hidden already.
func TestExportMetricsHidesTheSecretsOfOldRows(t *testing.T) {
	project := newRepo(t)
	recordedCosts(t, project, 1)
	const mark = "[redacted]"
	password, token := `made "up" & $1/`, "ghp"+"_"+strings.Repeat("MADEUP", 6)
	t.Setenv("DEPLOY_PASSWORD", password)
	reasons := map[string]string{
		"a new test did not fail: tests/" + token:                                         "a new test did not fail: tests/" + mark,
		"it says " + password + ", twice":                                                 "it says " + mark + ", twice",
		"Authorization: Bearer abc.def-123 ends":                                          "Authorization: Bearer " + mark + " ends",
		"-----BEGIN PRIVATE " + "KEY-----\nMADEUP\n-----END PRIVATE " + "KEY-----\nafter": mark + "\nafter",
		"nothing to hide": "nothing to hide",
	}
	db, err := store.Open(t.Context(), project.root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{}
	for reason, hidden := range reasons {
		for _, text := range []string{reason, hidden} {
			attempt := store.Attempt{RunID: 1, Stage: "4-review", BeforeSHA: "a1", StartedAt: time.Now(), Reason: &text, Model: &text}
			if err := db.StartAttempt(t.Context(), &attempt); err != nil {
				t.Fatal(err)
			}
			want[int(attempt.ID)] = hidden
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	asCSV, err := app.ExportMetrics(t.Context(), project.root, app.MetricsFilter{}, "csv")
	if err != nil || strings.Contains(string(asCSV), "MADEUP") || strings.Contains(string(asCSV), "made ") {
		t.Errorf("the CSV has a secret, or there is an error: %v\n%s", err, asCSV)
	}
	asJSON, err := app.ExportMetrics(t.Context(), project.root, app.MetricsFilter{Stage: new("4-review")}, "json")
	if err != nil {
		t.Fatal(err)
	}
	var found struct {
		Attempts []struct {
			ID            int
			Reason, Model string
		}
	}
	if err := json.Unmarshal(asJSON, &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Attempts) != len(want) {
		t.Fatalf("there are %d attempts, want %d", len(found.Attempts), len(want))
	}
	for _, one := range found.Attempts {
		if one.Reason != want[one.ID] || one.Model != want[one.ID] {
			t.Errorf("the reason is %q and the model %q, want %q", one.Reason, one.Model, want[one.ID])
		}
	}
}

func TestExportMetricsSaysWhyItCannot(t *testing.T) {
	if got, err := app.ExportMetrics(t.Context(), t.TempDir(), app.MetricsFilter{}, "json"); got != nil || err == nil {
		t.Errorf("outside a repository the export is %q, %v", got, err)
	}
	if got, err := app.ExportMetrics(t.Context(), newRepo(t).root, app.MetricsFilter{}, "xml"); got != nil || err == nil {
		t.Errorf("in another format the export is %q, %v", got, err)
	}
}
