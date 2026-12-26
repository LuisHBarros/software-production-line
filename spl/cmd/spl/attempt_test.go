package main_test

import (
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// The evidence is the one that the loop left: its lines, its verdict, the output of the session and the commits.
func TestTheEvidenceOfARealLoop(t *testing.T) {
	program := build(t)
	project := quick(t)
	starts(t, project, program, "loop", "--agent", player(t, "echo hello from $PL_STAGE; work"), tips)
	found, err := app.ReadMetrics(t.Context(), project, app.MetricsFilter{})
	if err != nil || found == nil || len(found.Attempts) < 2 {
		t.Fatalf("the metrics are %v, %v", found, err)
	}
	for i, attempt := range found.Attempts[:2] {
		record, err := app.ReadAttempt(t.Context(), project, attempt)
		if err != nil || record == nil {
			t.Fatalf("the evidence is %v, %v", record, err)
		}
		expect(t, "the first event", record.Events[0].Text, "== T01 "+attempt.Stage)
		expect(t, "the verdict", record.Verdict != nil && record.Verdict.Valid, i == 0)
		if log := strings.Join(record.Log.Lines, "\n"); !strings.Contains(log, "hello from "+attempt.Stage) {
			t.Errorf("the log of %s is %+v", attempt.Stage, record.Log)
		}
		files, err := app.Compare(t.Context(), project, record.Before, record.After, false)
		if err != nil || len(files) == 0 {
			t.Errorf("the commits of %s change %v, %v", attempt.Stage, files, err)
		}
	}
}
