package store_test

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func TestAnAttemptCountsTheEarlierOnesOfItsTaskAndStage(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	start := func(feature string, task *string, stage string) store.Attempt {
		t.Helper()
		run := smallRun()
		run.Feature = feature
		check(t, db.AddRun(t.Context(), &run))
		attempt := store.Attempt{RunID: run.ID, Task: task, Stage: stage, BeforeSHA: "a1", StartedAt: started.UTC()}
		check(t, db.StartAttempt(t.Context(), &attempt))
		attempts, err := db.Attempts(t.Context(), run.ID)
		check(t, err)
		expect(t, "the attempts of the run", attempts, []store.Attempt{attempt})
		return attempt
	}
	for _, want := range []struct {
		feature string
		task    *string
		stage   string
		number  int
	}{
		{"docs/tips", new("T01"), "2-test", 1},
		{"docs/tips", new("T01"), "3-build", 1},
		{"docs/tips", new("T01"), "2-test", 2},
		{"docs/tips", new("T02"), "2-test", 1},
		{"docs/other", new("T01"), "2-test", 1},
		{"docs/tips", nil, "4-review", 1},
		{"docs/tips", nil, "4-review", 2},
		{"docs/tips", new("T01"), "2-test", 3},
	} {
		if got := start(want.feature, want.task, want.stage); got.Number != want.number {
			t.Errorf("%s %v %s has the number %d, want %d", want.feature, want.task, want.stage, got.Number, want.number)
		}
	}
}

// Two features in two worktrees share the database, and can have a task with the same ID.
func TestAttemptsThatStartAtTheSameTimeHaveDifferentNumbers(t *testing.T) {
	root, worktree := testrepo.New(t, "go"), filepath.Join(t.TempDir(), "worktree")
	git(t, root, "worktree", "add", "--quiet", "-b", "other", worktree)
	features := []string{"docs/tips", "docs/other"}
	const programs, each = 8, 50
	numbers := make([][]int, programs)
	begin := make(chan struct{}) // for all at once, because one alone is done before the next one starts
	var group sync.WaitGroup
	for program := range programs {
		// Two programs of each feature are in each worktree.
		db := open(t, []string{root, worktree}[program/2%2])
		run := smallRun()
		run.Feature = features[program%2]
		check(t, db.AddRun(t.Context(), &run))
		group.Go(func() {
			<-begin
			for range each {
				attempt := store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: started}
				if err := db.StartAttempt(t.Context(), &attempt); err != nil {
					t.Error(err)
					return
				}
				numbers[program] = append(numbers[program], attempt.Number)
			}
		})
	}
	close(begin)
	group.Wait()
	for i, feature := range features {
		var got, want []int
		for program := i; program < programs; program += 2 {
			got = append(got, numbers[program]...)
		}
		for number := range programs / 2 * each {
			want = append(want, number+1)
		}
		slices.Sort(got)
		expect(t, "the numbers of "+feature, got, want)
	}
}

func TestTheVerdictOfAnAttempt(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	verdict, err := db.RedVerdict(t.Context(), 1)
	check(t, err)
	if verdict != nil {
		t.Errorf("without a verdict there is %+v", verdict)
	}
	// The reasons come after the evidence, so the second one replaces the first.
	for _, want := range []store.RedVerdict{
		{AttemptID: 1, Evidence: "docs/tips T01: red is not valid\n"},
		{AttemptID: 1, Evidence: "docs/tips T01: red is not valid\n", Reasons: new("a test passes")},
		{AttemptID: 2, Valid: true, Evidence: ""},
	} {
		check(t, db.SetRedVerdict(t.Context(), want))
		verdict, err := db.RedVerdict(t.Context(), want.AttemptID)
		check(t, err)
		expect(t, "the verdict", verdict, &want)
	}
	if err := db.SetRedVerdict(t.Context(), store.RedVerdict{Valid: true}); err == nil {
		t.Error("a verdict of attempt 0 is no error")
	}
}

func TestAllAttemptsAreThoseOfEveryRun(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	var want []store.Attempt
	first, second := smallRun(), smallRun()
	second.Feature = "docs/other"
	check(t, db.AddRun(t.Context(), &first))
	check(t, db.AddRun(t.Context(), &second))
	for _, run := range []int64{second.ID, first.ID, second.ID} {
		attempt := store.Attempt{RunID: run, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: started.UTC(),
			Model: new("opus"), CostNanoUSD: new(run), CostSource: new(store.Estimated)}
		check(t, db.StartAttempt(t.Context(), &attempt))
		want = append(want, attempt)
	}
	got, err := db.AllAttempts(t.Context())
	check(t, err)
	expect(t, "the attempts", got, want)
}
