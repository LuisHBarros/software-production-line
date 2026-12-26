package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// recorded adds an attempt of a feature to the database of the project, and returns the path of that.
func recorded(t *testing.T, project repo, feature string) string {
	t.Helper()
	db, err := store.Open(t.Context(), project.root)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	run := store.Run{Kind: store.Loop, Feature: feature, Worktree: project.root, StartSHA: "a1", Adapter: new("stub"), StartedAt: at}
	if err := db.AddRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	attempt := store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: at, Outcome: new(store.Accepted)}
	if err := db.StartAttempt(t.Context(), &attempt); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return db.Path()
}

func TestReadMetrics(t *testing.T) {
	project := newRepo(t)
	const gone = "docs/gone"
	recorded(t, project, tips)
	recorded(t, project, gone)
	inside := filepath.Join(project.root, tips)
	for name, test := range map[string]struct {
		directory string
		feature   *string
		want      int
	}{
		"every feature":              {project.root, nil, 2},
		"a feature":                  {project.root, new(tips), 1},
		"from below the root":        {inside, new(tips), 1},
		"with a slash at the end":    {project.root, new(tips + "/"), 1},
		"an absolute path":           {project.root, &inside, 1},
		"a directory that is gone":   {project.root, new("./" + gone + "/"), 1},
		"an absolute one":            {project.root, new(filepath.Join(project.root, gone)), 1},
		"one that nobody worked on":  {project.root, new("docs/none"), 0},
		"attempts without a feature": {project.root, new(""), 0},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := app.ReadMetrics(t.Context(), test.directory, app.MetricsFilter{Feature: test.feature})
			if err != nil || got == nil {
				t.Fatalf("the metrics are %v, %v", got, err)
			}
			if len(got.Attempts) != test.want || got.FirstPass.Finished != test.want {
				t.Errorf("there are %d attempts and %d finished tasks, want %d", len(got.Attempts), got.FirstPass.Finished, test.want)
			}
		})
	}
}

func TestReadMetricsSaysWhyItCannot(t *testing.T) {
	project := newRepo(t)
	file := recorded(t, project, tips)
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	expectError := func(name, want string) {
		t.Helper()
		got, err := app.ReadMetrics(t.Context(), project.root, app.MetricsFilter{})
		if got != nil || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the metrics are %v, %v, want an error with %q", name, got, err, want)
		}
	}
	// It opens, and only the rows cannot be read.
	damaged := strings.ReplaceAll(string(text), "2026-12-26T", "2026-26-12T")
	if damaged == string(text) {
		t.Fatal("the database has no time to damage")
	}
	project.write(strings.TrimPrefix(file, project.root+"/"), damaged)
	expectError("a damaged row", file)
	project.write(strings.TrimPrefix(file, project.root+"/"), "no database")
	expectError("another file", file)

	if got, err := app.ReadMetrics(t.Context(), t.TempDir(), app.MetricsFilter{}); got != nil || err == nil {
		t.Errorf("outside a repository the metrics are %v, %v", got, err)
	}
}
