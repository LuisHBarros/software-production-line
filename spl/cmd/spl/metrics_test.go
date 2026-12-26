package main_test

import (
	"fmt"
	"os"
	"path/filepath"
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
