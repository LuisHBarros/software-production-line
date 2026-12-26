package main_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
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

// exports are what spl metrics prints in a project with these options, in JSON and in CSV. It checks that both can be
// read.
func exports(t *testing.T, project, program string, options ...string) (asJSON, asCSV string) {
	t.Helper()
	export := func(format string) string {
		return succeeds(t, project, program, append([]string{"metrics", "--export", format}, options...)...)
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
		options []string
		want    string
	}{
		"everything":      {nil, "T01 2-test red_valid\nT01 3-build accepted\nFIX-001 6-fix-execution accepted"},
		"a stage":         {[]string{"--stage", "3-build"}, "T01 3-build accepted"},
		"with =":          {[]string{"--stage=2-test", "--feature=" + tips + "/"}, "T01 2-test red_valid"},
		"another feature": {[]string{"--feature", "docs/other"}, ""},
		"another risk":    {[]string{"--risk", "None"}, ""},
		"an unknown model": {[]string{"--model", "", "--stage", "6-fix-execution"},
			"FIX-001 6-fix-execution accepted"},
	} {
		t.Run(name, func(t *testing.T) {
			asJSON, asCSV := exports(t, project, program, test.options...)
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

func TestMetricsReadsItsArguments(t *testing.T) {
	program := build(t)
	project := quick(t)
	for _, args := range [][]string{nil, {"--export"}, {"--export", "xml"}, {"--export", ""}, {"--export", "json", "more"},
		{"--export", "json", "--stage"}, {"--export", "json", "--stage", "a", "--stage", "b"}, {"--export", "json", "--stages", "a"},
		{"-h"}, {"--feature", tips}} {
		stdout, stderr, code := runIn(t, project, program, "", append([]string{"metrics"}, args...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "spl metrics --export json|csv") ||
			!strings.Contains(stderr, "only --feature") {
			t.Errorf("spl metrics %q: exit code %d, stdout %q, stderr %q, want 2 and the usage on stderr", args, code, stdout, stderr)
		}
	}
}

func TestMetricsSaysWhyItCannot(t *testing.T) {
	program := build(t)
	project := quick(t)
	write(t, project, ".git/spl", "") // a file where the directory should be
	stdout, stderr, code := runIn(t, project, program, "", "metrics", "--export", "csv")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "spl: ") || !strings.Contains(stderr, filepath.Join(project, ".git", "spl")) {
		t.Errorf("exit code %d, stdout %q, stderr %q, want 1 and the path on stderr", code, stdout, stderr)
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
