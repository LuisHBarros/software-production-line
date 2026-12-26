package store_test

import (
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const elsewhere = "docs/other" // another feature than the one of smallRun

func TestTheDatabaseRefusesWhatWouldFalsifyTheMetrics(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	run, again, other := smallRun(), smallRun(), smallRun()
	other.Feature = elsewhere
	for _, one := range []*store.Run{&run, &again, &other} {
		check(t, db.AddRun(t.Context(), one))
	}
	attempt := func(run store.Run, number int, change func(*store.Attempt)) store.Attempt {
		one := smallAttempt(run.ID)
		one.Number = number
		if change != nil {
			change(&one)
		}
		return one
	}
	task := func(id string) func(*store.Attempt) { return func(one *store.Attempt) { one.Task = &id } }
	cost := func(cost *int64, source *store.CostSource) func(*store.Attempt) {
		return func(one *store.Attempt) { one.CostNanoUSD, one.CostSource = cost, source }
	}
	var want []store.Attempt
	for name, one := range map[string]store.Attempt{
		"the first one":           attempt(run, 1, nil),
		"the next number":         attempt(run, 2, nil),
		"a task":                  attempt(run, 1, task("T01")),
		"another task":            attempt(run, 1, task("T02")),
		"another feature":         attempt(other, 1, task("T01")),
		"another run":             attempt(again, 2, task("T01")),
		"another stage":           attempt(run, 1, func(one *store.Attempt) { one.Stage = "2-test" }),
		"a cost with its source":  attempt(run, 3, cost(new(int64(1)), new(store.Reported))),
		"nothing, which is known": attempt(run, 4, cost(new(int64(0)), new(store.Estimated))),
	} {
		if err := db.AddAttempt(t.Context(), &one); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if one.RunID == run.ID {
			want = append(want, one)
		}
	}

	last := want[len(want)-1]
	last.CostNanoUSD, last.CostSource = new(int64(5)), nil
	for name, test := range map[string]struct {
		err  error
		want string
	}{
		"a number twice in a run":      {add(t, db, attempt(run, 2, nil)), "UNIQUE"},
		"a number twice in a feature":  {add(t, db, attempt(again, 1, task("T01"))), "UNIQUE"},
		"a cost without a source":      {add(t, db, attempt(run, 9, cost(new(int64(1)), nil))), "CHECK"},
		"a source without a cost":      {add(t, db, attempt(run, 9, cost(nil, new(store.Reported)))), "CHECK"},
		"a cost below 0":               {add(t, db, attempt(run, 9, cost(new(int64(-1)), new(store.Reported)))), "CHECK"},
		"an update without the source": {db.UpdateAttempt(t.Context(), last), "CHECK"},
	} {
		if test.err == nil || !strings.Contains(test.err.Error(), test.want) {
			t.Errorf("%s: the error is %v, want one with %q", name, test.err, test.want)
		}
	}
	attempts, err := db.Attempts(t.Context(), run.ID)
	check(t, err)
	expect(t, "how many attempts there are", len(attempts), len(want))
}

func add(t *testing.T, db *store.Store, attempt store.Attempt) error {
	return db.AddAttempt(t.Context(), &attempt)
}

func TestOnlyAnImportHasNoAdapter(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	imported := smallRun()
	imported.Kind, imported.Adapter = store.Import, nil
	check(t, db.AddRun(t.Context(), &imported))
	for _, kind := range []store.RunKind{store.Loop, store.Stage, store.Eval, store.Replay} {
		run := smallRun()
		run.Kind, run.Adapter = kind, nil
		if err := db.AddRun(t.Context(), &run); err == nil || !strings.Contains(err.Error(), "adapter") {
			t.Errorf("a %s without an adapter: the error is %v", kind, err)
		}
		run.ID = imported.ID
		if err := db.UpdateRun(t.Context(), run); err == nil || !strings.Contains(err.Error(), "adapter") {
			t.Errorf("an update to a %s without an adapter: the error is %v", kind, err)
		}
	}
	runs, err := db.Runs(t.Context())
	check(t, err)
	expect(t, "the runs", runs, []store.Run{imported})
}

// Numbers can be missing, because AddAttempt takes any that is free.
func TestTheNextNumberIsFreeAlsoAfterAGap(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	run := smallRun()
	check(t, db.AddRun(t.Context(), &run))
	for _, number := range []int{1, 3} {
		attempt := smallAttempt(run.ID)
		attempt.Number = number
		check(t, db.AddAttempt(t.Context(), &attempt))
	}
	for _, want := range []int{4, 5} {
		attempt := smallAttempt(run.ID)
		check(t, db.StartAttempt(t.Context(), &attempt))
		expect(t, "the number", attempt.Number, want)
	}
}

func TestAnAttemptHasTheFeatureOfItsRun(t *testing.T) {
	root := testrepo.New(t, "go")
	db := open(t, root)
	run, other := smallRun(), smallRun()
	other.Feature = elsewhere
	check(t, db.AddRun(t.Context(), &run))
	check(t, db.AddRun(t.Context(), &other))
	attempt := smallAttempt(run.ID)
	check(t, db.StartAttempt(t.Context(), &attempt))
	sql := raw(t, file(t, root))
	feature := func() string { return ask[string](t, sql, "SELECT feature FROM attempts") }
	expect(t, "the feature", feature(), "docs/tips")

	run.Feature = "docs/renamed"
	check(t, db.UpdateRun(t.Context(), run))
	expect(t, "the feature after the run changed", feature(), "docs/renamed")
	attempt.RunID = other.ID
	check(t, db.UpdateAttempt(t.Context(), attempt))
	expect(t, "the feature in another run", feature(), elsewhere)
}

func TestAnInterventionIsThereOnce(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	small := store.Intervention{Feature: "docs/tips", At: started.UTC(), Kind: store.Restart, Source: store.Inferred,
		Evidence: "run 2 began after run 1 FAILED", Ref: "2"}
	commit := store.Intervention{Feature: "docs/tips", At: started.Add(-time.Hour).UTC(), Kind: store.Decision,
		Source: store.Explicit, Evidence: "docs/tips/PLAN.md:3: APPROVED", Ref: "b2", SHA: new("b2")}
	kind, feature := commit, commit
	kind.Kind, feature.Feature = store.ManualCommit, elsewhere
	want := []store.Intervention{small, commit, kind, feature}
	for i := range want {
		check(t, db.AddIntervention(t.Context(), &want[i]))
	}

	// What spl reads again can look different by then. The first one stays.
	for i := range want {
		again := want[i]
		again.ID, again.At, again.Source, again.Evidence, again.SHA = 0, started.Add(time.Hour), store.Inferred, "other", new("c3")
		check(t, db.AddIntervention(t.Context(), &again))
		expect(t, "the ID of the one that was there", again.ID, want[i].ID)
	}
	found, err := db.Interventions(t.Context())
	check(t, err)
	expect(t, "the interventions", found, want)

	for name, change := range map[string]func(*store.Intervention){
		"time":     func(one *store.Intervention) { one.At = time.Time{} },
		"kind":     func(one *store.Intervention) { one.Kind = "" },
		"source":   func(one *store.Intervention) { one.Source = "" },
		"evidence": func(one *store.Intervention) { one.Evidence = "" },
		"ref":      func(one *store.Intervention) { one.Ref = "" },
	} {
		one := small
		one.Ref = "9"
		change(&one)
		if err := db.AddIntervention(t.Context(), &one); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without its %s: the error is %v", name, err)
		}
	}
	found, err = db.Interventions(t.Context())
	check(t, err)
	expect(t, "the interventions after the errors", len(found), len(want))
}
