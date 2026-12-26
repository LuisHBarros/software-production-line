package store_test

import (
	"errors"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func importRun() store.Run {
	run := smallRun()
	run.Kind, run.Adapter = store.Import, nil
	return run
}

func TestAnImportGetsTheNextNumbers(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	loop := smallRun()
	check(t, db.AddRun(t.Context(), &loop))
	first := store.Attempt{RunID: loop.ID, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: started.UTC()}
	check(t, db.StartAttempt(t.Context(), &first))

	run := importRun()
	attempts := []store.Attempt{
		{Task: new("T01"), Stage: "2-test", BeforeSHA: "a1", StartedAt: started.UTC()},
		{Task: new("T01"), Stage: "3-build", BeforeSHA: "a2", StartedAt: started.UTC()},
		{Task: new("T01"), Stage: "3-build", BeforeSHA: "a3", StartedAt: started.UTC()},
	}
	check(t, db.AddImport(t.Context(), &run, attempts, first.ID))

	got, err := db.Attempts(t.Context(), run.ID)
	check(t, err)
	expect(t, "the attempts", got, attempts)
	var numbers []int
	for _, one := range got {
		numbers = append(numbers, one.Number)
	}
	expect(t, "the numbers", numbers, []int{1, 2, 3})
	runs, err := db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{loop, run})
}

func TestAnImportThatCannotBeAddedLeavesNothing(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	loop := smallRun()
	check(t, db.AddRun(t.Context(), &loop))
	first := store.Attempt{RunID: loop.ID, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: started.UTC()}
	check(t, db.StartAttempt(t.Context(), &first))
	good := store.Attempt{Task: new("T02"), Stage: "3-build", BeforeSHA: "a1", StartedAt: started.UTC()}
	bad := good
	bad.StartedAt = bad.StartedAt.AddDate(20000, 0, 0)
	noAdapter := smallRun()
	noAdapter.Adapter = nil
	for name, test := range map[string]struct {
		run      store.Run
		attempts []store.Attempt
		last     int64
		changed  bool
	}{
		"an attempt that nobody looked at": {run: importRun(), attempts: []store.Attempt{good}, last: first.ID - 1, changed: true},
		"a time that cannot be stored":     {run: importRun(), attempts: []store.Attempt{good, bad}, last: first.ID},
		"a loop without an adapter":        {run: noAdapter, attempts: []store.Attempt{good}, last: first.ID},
	} {
		err := db.AddImport(t.Context(), &test.run, test.attempts, test.last)
		if err == nil || errors.Is(err, store.ErrChanged) != test.changed || test.run.ID != 0 || test.attempts[0].Number != 0 {
			t.Errorf("%s: the error is %v, and the run and its attempts are %+v and %+v", name, err, test.run, test.attempts)
		}
		runs, err := db.Runs(t.Context())
		check(t, err)
		all, err := db.AllAttempts(t.Context())
		check(t, err)
		if len(runs) != 1 || len(all) != 1 {
			t.Errorf("%s: there are %d runs and %d attempts", name, len(runs), len(all))
		}
	}
}
