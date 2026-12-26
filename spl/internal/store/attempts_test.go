package store_test

import (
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

func TestAttemptsThatStartAtTheSameTimeHaveDifferentNumbers(t *testing.T) {
	root := testrepo.New(t, "go")
	run := smallRun()
	check(t, open(t, root).AddRun(t.Context(), &run))
	const programs, each = 4, 5
	var numbers []int
	var mutex sync.Mutex
	var group sync.WaitGroup
	for range programs {
		db := open(t, root)
		group.Go(func() {
			for range each {
				attempt := store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "2-test", BeforeSHA: "a1", StartedAt: started}
				if err := db.StartAttempt(t.Context(), &attempt); err != nil {
					t.Error(err)
				}
				mutex.Lock()
				numbers = append(numbers, attempt.Number)
				mutex.Unlock()
			}
		})
	}
	group.Wait()
	slices.Sort(numbers)
	for i, number := range numbers {
		if number != i+1 {
			t.Fatalf("the numbers are %v", numbers)
		}
	}
	expect(t, "how many attempts there are", len(numbers), programs*each)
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
