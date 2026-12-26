package main_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// The session ticks its box, but the check fails. A person corrects the code, and the next loop accepts the task
// without a new session.
func TestMetricsCountATaskThatAPersonCorrected(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `[[ $PL_TASK-$PL_STAGE != T01-3-build ]] || { code build; git rm -q src/T01; git commit -q --amend --no-edit; exit 0; }; work`)
	starts(t, project, program, "loop", "--agent", agent, tips)
	firstPass := func() string {
		t.Helper()
		found, err := app.ReadMetrics(t.Context(), project, app.MetricsFilter{Feature: new(tips)})
		if err != nil || found == nil {
			t.Fatalf("the metrics are %v, %v", found, err)
		}
		return fmt.Sprintf("%d of %d", found.FirstPass.Passed, found.FirstPass.Finished)
	}
	expect(t, "the first run", onlyRecord(t, project).summary(), redValid+"\nT01 3-build 1 failed: the checks fail")
	expect(t, "the first pass after a failure", firstPass(), "0 of 0")

	if err := os.MkdirAll(filepath.Join(project, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, project, "src/T01", "")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-qm", "correct it")
	starts(t, project, program, "loop", "--agent", agent, tips)

	expect(t, "the second run", records(t, project)[1].summary(), "FIX-001 6-fix-execution 1 accepted")
	expect(t, "the first pass after the correction", firstPass(), "1 of 2")
}

// measures runs spl metrics, which has to end with 0, and returns its warnings too.
func measures(t *testing.T, project, program string, options ...string) (stdout, stderr string) {
	t.Helper()
	stdout, stderr, code := runIn(t, project, program, "", append([]string{"metrics"}, options...)...)
	if code != 0 {
		t.Fatalf("spl metrics %q: exit code %d, stderr %q, want 0", options, code, stderr)
	}
	return stdout, stderr
}

// exports are what spl metrics prints in a project with these options, in JSON and in CSV, without a warning.
func exports(t *testing.T, project, program string, options ...string) (asJSON, asCSV string) {
	t.Helper()
	return exportsWith(t, "", project, program, options...)
}

// exportsWith expects this on stderr for both formats. It checks that both can be read.
func exportsWith(t *testing.T, warning, project, program string, options ...string) (asJSON, asCSV string) {
	t.Helper()
	export := func(format string) string {
		stdout, stderr := measures(t, project, program, append([]string{"--export", format}, options...)...)
		expect(t, "the warning with "+format, stderr, warning)
		return stdout
	}
	asJSON, asCSV = export("json"), export("csv")
	if !json.Valid([]byte(asJSON)) {
		t.Errorf("this is no JSON:\n%s", asJSON)
	}
	if _, err := csv.NewReader(strings.NewReader(asCSV)).ReadAll(); err != nil {
		t.Errorf("this is no CSV: %v\n%s", err, asCSV)
	}
	return asJSON, asCSV
}

// attemptsIn has the task, the stage and the outcome of each attempt in an export to JSON.
func attemptsIn(t *testing.T, export string) string {
	t.Helper()
	var found struct {
		Attempts []struct{ Task, Stage, Outcome string }
	}
	if err := json.Unmarshal([]byte(export), &found); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, one := range found.Attempts {
		lines = append(lines, one.Task+" "+one.Stage+" "+one.Outcome)
	}
	return strings.Join(lines, "\n")
}

func TestMetricsExportsWhatTheLoopRecorded(t *testing.T) {
	program := build(t)
	project := quick(t)
	starts(t, project, program, "loop", "--agent", player(t, "work"), tips)
	for name, test := range map[string]struct {
		options       []string
		want, warning string
	}{
		"everything": {want: "T01 2-test red_valid\nT01 3-build accepted\nFIX-001 6-fix-execution accepted"},
		"a stage":    {options: []string{"--stage", "3-build"}, want: "T01 3-build accepted"},
		"with =":     {options: []string{"--stage=2-test", "--feature=" + tips + "/"}, want: "T01 2-test red_valid"},
		"another feature": {options: []string{"--feature", "docs/other"},
			warning: "spl: warning: no attempt or intervention has the feature \"docs/other\", only \"" + tips + "\"\n"},
		"another risk": {options: []string{"--risk", "None"},
			warning: "spl: warning: no attempt has the risk \"None\", only \"Low\"\n"},
		"an unknown model": {options: []string{"--model", "", "--stage", "6-fix-execution"},
			want: "FIX-001 6-fix-execution accepted"},
	} {
		t.Run(name, func(t *testing.T) {
			asJSON, asCSV := exportsWith(t, test.warning, project, program, test.options...)
			expect(t, "the attempts", attemptsIn(t, asJSON), test.want)
			expect(t, "the number of them in CSV", strings.Count(asCSV, "\nattempt,"), len(strings.Fields(test.want))/3)
		})
	}
	t.Run("from a directory below", func(t *testing.T) {
		all, _ := exports(t, project, program)
		below, _ := exports(t, filepath.Join(project, tips), program)
		expect(t, "the export", below, all)
	})
}

func TestMetricsExportsAProjectWithoutARun(t *testing.T) {
	asJSON, asCSV := exports(t, quick(t), build(t))
	for _, want := range []string{`"attempts": []`, `"interventions": []`, `"rate": null`, `"total": null`} {
		if !strings.Contains(asJSON, want) {
			t.Errorf("the JSON does not have %s:\n%s", want, asJSON)
		}
	}
	if !strings.HasPrefix(asCSV, "record,name,value,") || !strings.Contains(asCSV, "\nfigure,total_cost_usd,,0,0,false,") {
		t.Errorf("the CSV is\n%s", asCSV)
	}
}

// counted adds attempts to the database of a project: some of which nobody knows the cost, some whose cost is
// estimated, and some of an import. The task T02 has only imported sessions, and T03 has one of them.
func counted(t *testing.T, project string) {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	runOf := func(kind store.RunKind, feature string) store.Run {
		return store.Run{Kind: kind, Feature: feature, Worktree: project, StartSHA: "a1", StartedAt: at, EndedAt: &at}
	}
	attemptAt := func(task, stage string, outcome store.AttemptOutcome) store.Attempt {
		return store.Attempt{Task: &task, Stage: stage, BeforeSHA: "a1", StartedAt: at, Outcome: &outcome}
	}
	add := func(feature string, one store.Attempt, risk, model string, took time.Duration, nano int64, source store.CostSource) {
		t.Helper()
		run := runOf(store.Loop, feature)
		run.Adapter = new("stub")
		check(db.AddRun(t.Context(), &run))
		one.RunID, one.Risk, one.Model, one.EndedAt = run.ID, &risk, &model, new(at.Add(took))
		if source != "" {
			one.CostNanoUSD, one.CostSource = &nano, &source
		}
		check(db.StartAttempt(t.Context(), &one))
	}
	const other = "docs/archive"
	add(other, attemptAt("T01", "3-build", store.TimedOut), "High", "sonnet", time.Hour, 2_000_000_000, store.Reported)
	add(tips, attemptAt("T01", "2-test", store.RedValid), "Low", "opus", 42*time.Second, 12_345_678, store.Estimated)
	add(tips, attemptAt("T01", "3-build", store.Failed), "Low", "opus", 250*time.Second, 1_000_000_000, store.Reported)
	add(tips, attemptAt("T01", "3-build", store.Accepted), "Low", "opus", 750*time.Second, 0, "")
	imported := runOf(store.Import, tips)
	check(db.AddImport(t.Context(), &imported,
		[]store.Attempt{attemptAt("T02", "3-build", store.Accepted), attemptAt("T03", "2-test", store.RedValid)}, 4))
	add(tips, attemptAt("T03", "3-build", store.Accepted), "High", "sonnet", time.Minute, 1_000_000_000, store.Reported)
	add(tips, attemptAt("T04", "3-build", store.Accepted), "Low", "opus", 30*time.Second, 500_000_000, store.Estimated)

	for i, one := range []store.Intervention{
		{Feature: other, Kind: store.Decision, Source: store.Explicit}, {Feature: tips, Kind: store.Decision, Source: store.Explicit},
		{Feature: tips, Kind: store.Restart, Source: store.Inferred},
	} {
		one.At, one.Evidence, one.Ref = at, "seen", fmt.Sprint(i)
		check(db.AddIntervention(t.Context(), &one))
	}
}

// expectFigures compares the text with the figures that the screen reads.
func expectFigures(t *testing.T, text string, found *app.Metrics) {
	t.Helper()
	first, durations, cost := found.FirstPass, found.Durations, found.Cost
	oneLine := strings.Join(strings.Fields(text), " ") + " "
	for _, want := range []string{
		fmt.Sprintf("Attempts %d · %d retry ", len(found.Attempts), found.Retries),
		fmt.Sprintf(" %d accepted · ", found.Outcomes.Accepted),
		fmt.Sprintf(" %d failed ", found.Outcomes.Failed),
		fmt.Sprintf("First pass %s · %d of %d finished tasks ", app.Percent(*first.Rate), first.Passed, first.Finished),
		fmt.Sprintf("Duration median %s · p95 %s · %d of %d attempts ", app.Took(*durations.Median), app.Took(*durations.P95),
			durations.Attempts, durations.Attempts+durations.Unknown),
		fmt.Sprintf("Per task %s · partial · partly estimated · %d tasks ", app.Dollars(*cost.PerTask), cost.Tasks),
		fmt.Sprintf("Cost %s · partial · %d of %d attempts ", app.Dollars(*cost.Total), cost.Attempts, cost.Attempts+cost.Unknown),
		fmt.Sprintf(" %d reported %s · %d estimated %s ", cost.Reported.Attempts, app.Dollars(*cost.Reported.NanoUSD),
			cost.Estimated.Attempts, app.Dollars(*cost.Estimated.NanoUSD)),
		fmt.Sprintf("Decisions %d explicit ", len(found.Decisions)),
		fmt.Sprintf("Inferred %d intervention ", len(found.Inferred)),
	} {
		if !strings.Contains(oneLine, want) {
			t.Errorf("the text does not have %q:\n%s", want, text)
		}
	}
}

func TestMetricsPrintsTheFigures(t *testing.T) {
	program := build(t)
	project := quick(t)
	counted(t, project)
	for name, test := range map[string]struct {
		options []string
		filter  app.MetricsFilter
	}{
		"metrics": {},
		"metrics-filter": {[]string{"--feature", tips, "--risk=Low", "--stage", "3-build", "--model", "opus"},
			app.MetricsFilter{Feature: new(tips), Risk: new("Low"), Stage: new("3-build"), Model: new("opus")}},
	} {
		t.Run(name, func(t *testing.T) {
			got := succeeds(t, project, program, append([]string{"metrics"}, test.options...)...)
			if want := read(t, filepath.Join("testdata", name+".txt")); got != want {
				t.Errorf("it prints\n%s\nwant\n%s", got, want)
			}
			found, err := app.ReadMetrics(t.Context(), project, test.filter)
			if err != nil {
				t.Fatal(err)
			}
			expectFigures(t, got, found)
		})
	}
}

// The value of a filter can be anything, and a name can be longer than a line.
func TestMetricsPrintsAnyFilterIn80Columns(t *testing.T) {
	feature := strings.Repeat("long-name/", 12) + "tips"
	got, _ := measures(t, quick(t), build(t), "--feature", feature, "--risk", "", "--model", "red\x1b[31m")
	for line := range strings.Lines(got) {
		if width := lipgloss.Width(strings.TrimSuffix(line, "\n")); width > 80 {
			t.Errorf("%d columns: %s", width, line)
		}
	}
	joined := strings.Join(strings.Fields(got), "")
	if want := "Filterfeature" + feature + "·unknownrisk·modelred?[31mAttempts0·0retries"; !strings.HasPrefix(joined, want) {
		t.Errorf("without the spaces it does not start with %q:\n%s", want, got)
	}
}

// A value that is not there can be a typing error, or a feature that nobody has worked on yet. What spl prints on
// stdout is the same as without the warning.
func TestMetricsWarnsAboutAValueThatNothingHas(t *testing.T) {
	program := build(t)
	project := quick(t)
	counted(t, project)
	const (
		start    = "spl: warning: no attempt "
		features = "or intervention has the feature %q, only \"" + tips + "\", \"docs/archive\"\n"
		risks    = "has the risk %q, only \"\" (unknown), \"High\", \"Low\"\n"
		stages   = "has the stage %q, only \"2-test\", \"3-build\"\n"
		models   = "has the model %q, only \"\" (unknown), \"opus\", \"sonnet\"\n"
	)
	warning := func(rest, value string) string { return start + fmt.Sprintf(rest, value) }
	for _, test := range []struct {
		options []string
		want    string
	}{
		{[]string{"--feature", "tips"}, warning(features, "tips")},
		{[]string{"--risk", "low"}, warning(risks, "low")},
		{[]string{"--stage", "test"}, warning(stages, "test")},
		{[]string{"--model", "Opus"}, warning(models, "Opus")},
		{[]string{"--stage", ""}, start + "has the stage \"\" (unknown), only \"2-test\", \"3-build\"\n"},
		{[]string{"--model", "gpt", "--stage", "3-build", "--risk", "Lo", "--feature", "docs"},
			warning(features, "docs") + warning(risks, "Lo") + warning(models, "gpt")},
		{[]string{"--feature", tips}, ""},
		{[]string{"--risk", "Low"}, ""},
		{[]string{"--risk", ""}, ""},
		{[]string{"--stage", "2-test"}, ""},
		{[]string{"--model", "sonnet"}, ""},
		{[]string{"--feature", "docs/archive", "--risk", "Low", "--stage", "2-test"}, ""}, // never together
	} {
		var filter app.MetricsFilter
		values := map[string]**string{"--feature": &filter.Feature, "--risk": &filter.Risk, "--stage": &filter.Stage, "--model": &filter.Model}
		for i := 0; i < len(test.options); i += 2 {
			*values[test.options[i]] = &test.options[i+1]
		}
		found, err := app.ReadMetrics(t.Context(), project, filter)
		if err != nil {
			t.Fatal(err)
		}
		text, stderr := measures(t, project, program, test.options...)
		expect(t, fmt.Sprintf("the warning for %q", test.options), stderr, test.want)
		if want := fmt.Sprintf("Attempts   %d · ", len(found.Attempts)); !strings.Contains(text, want) {
			t.Errorf("spl metrics %q does not print %q:\n%s", test.options, want, text)
		}
		for _, format := range []string{"json", "csv"} {
			export, err := app.ExportMetrics(t.Context(), project, filter, format)
			if err != nil {
				t.Fatal(err)
			}
			stdout, stderr := measures(t, project, program, append([]string{"--export", format}, test.options...)...)
			expect(t, fmt.Sprintf("the warning for %q in %s", test.options, format), stderr, test.want)
			expect(t, fmt.Sprintf("the %s for %q", format, test.options), stdout, string(export))
		}
	}
}

func TestMetricsWarnsWithoutAnyAttempt(t *testing.T) {
	program := build(t)
	project := quick(t)
	warnings := func() string {
		t.Helper()
		_, stderr := measures(t, project, program, "--feature", tips, "--risk", "Low")
		return stderr
	}
	const noRisk = "spl: warning: no attempt has the risk \"Low\", because there is no attempt yet\n"
	expect(t, "the warnings without anything", warnings(), "spl: warning: no attempt or intervention has the feature \""+tips+
		"\", because there is no attempt or intervention yet\n"+noRisk)

	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	decision := store.Intervention{Feature: tips, Kind: store.Decision, Source: store.Explicit, At: time.Now(), Evidence: "seen", Ref: "a1"}
	if err := db.AddIntervention(t.Context(), &decision); err != nil {
		t.Fatal(err)
	}
	expect(t, "the warnings with only a decision", warnings(), noRisk)
}

// The values of old rows can have a secret, and any value can have what a terminal obeys.
func TestMetricsWarnsWithoutSecretsAndControlCharacters(t *testing.T) {
	project := quick(t)
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now()
	run := store.Run{Kind: store.Loop, Feature: tips, Worktree: project, StartSHA: "a1", Adapter: new("stub"), StartedAt: at}
	if err := db.AddRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	token := "ghp" + "_" + strings.Repeat("MADEUP", 6)
	t.Setenv("DEPLOY_PASSWORD", "made up password")
	for _, model := range []string{"a " + token, "b\x1b[31m\u202e\nred"} {
		attempt := store.Attempt{RunID: run.ID, Stage: "4-review", BeforeSHA: "a1", StartedAt: at, Model: &model}
		if err := db.StartAttempt(t.Context(), &attempt); err != nil {
			t.Fatal(err)
		}
	}
	_, stderr := measures(t, project, build(t), "--model", "c\tmade up password\n")
	expect(t, "the warning", stderr, "spl: warning: no attempt has the model \"c?"+mark+"?\", only \"a "+mark+"\", \"b?[31m??red\"\n")
}

func TestMetricsPrintsAProjectWithoutARun(t *testing.T) {
	want := "Filter     every feature\n" +
		"Attempts   0 · 0 retries\n" +
		"First pass unknown · no finished task\n" +
		"Duration   unknown · 0 of 0 attempts\n" +
		"Per task   unknown cost · 0 tasks\n" +
		"Cost       unknown · 0 of 0 attempts\n" +
		"Decisions  0 explicit\n" +
		"Inferred   0 interventions\n"
	expect(t, "the text", succeeds(t, quick(t), build(t), "metrics"), want)
}

func TestMetricsReadsItsArguments(t *testing.T) {
	program := build(t)
	project := quick(t)
	for _, args := range [][]string{{"more"}, {"--feature"}, {"--stage", "a", "--stage", "b"}, {"--stages", "a"},
		{"--export"}, {"--export", "xml"}, {"--export", ""},
		{"--export", "json", "--export", "csv"}, {"--export", "json", "more"}, {"--export", "json", "--stage"},
		{"--export", "json", "--stage", "a", "--stage", "b"}, {"--export", "json", "--stages", "a"}, {"-h"}} {
		stdout, stderr, code := runIn(t, project, program, "", append([]string{"metrics"}, args...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "spl metrics [--export json|csv] [--feature <dir>]") ||
			!strings.Contains(stderr, "only --feature") {
			t.Errorf("spl metrics %q: exit code %d, stdout %q, stderr %q, want 2 and the usage on stderr", args, code, stdout, stderr)
		}
	}
}

func TestMetricsSaysWhyItCannot(t *testing.T) {
	program := build(t)
	project := quick(t)
	write(t, project, ".git/spl", "") // a file where the directory should be
	for _, args := range [][]string{{"metrics"}, {"metrics", "--export", "csv"}} {
		stdout, stderr, code := runIn(t, project, program, "", args...)
		if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "spl: ") || !strings.Contains(stderr, filepath.Join(project, ".git", "spl")) {
			t.Errorf("spl %q: exit code %d, stdout %q, stderr %q, want 1 and the path on stderr", args, code, stdout, stderr)
		}
	}
}

// The agent prints a secret in two pieces, names it as its model and fails. A rejected Red has it in the reason, and a
// person used it in the subject of a commit before the restart.
func TestMetricsExportsNoSecret(t *testing.T) {
	program := build(t)
	project := quick(t)
	token := "ghp" + "_" + strings.Repeat("MADEUP", 6)
	prints := `printf 'the token is ` + token[:10] + `'; sleep 0.2; echo '` + token[10:] + `'
printf '{"task":"%s","stage":"%s","model":"%s"}\n' "$PL_TASK" "$PL_STAGE" "` + token + `" >>"$PL_USAGE_FILE"
`
	got := starts(t, project, program, "loop", "--agent", player(t, prints+"exit 3"), tips, "--", "--token", token)
	if !strings.Contains(got.stdout, token) {
		t.Fatalf("the agent does not print the secret:\n%s", got.stdout)
	}
	changes(t, project, "bill.go", "package", "// Ours.\npackage", "use "+token)
	starts(t, project, program, "loop", "--agent", player(t, prints+`: >"tests/`+token+`"; work`), tips)

	asJSON, asCSV := exports(t, project, program)
	expect(t, "the attempts", attemptsIn(t, asJSON), "T01 2-test failed\nT01 2-test red_rejected")
	for name, export := range map[string]string{"JSON": asJSON, "CSV": asCSV} {
		if strings.Contains(export, "MADEUP") {
			t.Errorf("a part of the secret is in the %s:\n%s", name, export)
		}
		// Two models, the reason of the second attempt and the subject of the commit.
		if count := strings.Count(export, mark); count != 4 {
			t.Errorf("the %s hides %d texts, want 4:\n%s", name, count, export)
		}
	}
}
