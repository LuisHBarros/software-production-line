package store_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// Each row is an attempt in the order in which it started, in a run of its own.
func TestARetryComesAfterAnAttemptThatDidNotWork(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	want := map[int64]string{}
	for _, row := range []struct {
		about   string // "<feature> <task> <stage>"
		outcome store.AttemptOutcome
		retry   string // why, or empty
	}{
		{"docs/tips T01 2-test", store.RedRejected, ""},
		{"docs/tips T01 2-test", store.RedValid, "after a rejected Red"},
		{"docs/tips T01 2-test", store.Failed, ""}, // after a valid Red the stage starts from the beginning
		{"docs/tips T01 3-build", store.Failed, ""},
		{"docs/tips T02 3-build", store.TimedOut, ""},
		{"docs/other T01 3-build", store.Cancelled, ""},
		{"docs/tips T01 3-build", "", "after a failure"},
		{"docs/tips T01 3-build", store.Accepted, "after one whose end nobody saw"},
		{"docs/tips T01 3-build", store.Accepted, ""},
		{"docs/tips T02 3-build", store.Accepted, "after a timeout"},
		{"docs/other T01 3-build", store.Accepted, "after a cancel"},
		{"docs/tips  4-review", store.Failed, ""},
		{"docs/tips  4-review", store.Accepted, "of a stage without a task"},
	} {
		about := strings.Split(row.about, " ")
		run := smallRun()
		run.Feature = about[0]
		check(t, db.AddRun(t.Context(), &run))
		attempt := store.Attempt{RunID: run.ID, Stage: about[2], BeforeSHA: "a1", StartedAt: started.UTC()}
		if about[1] != "" {
			attempt.Task = &about[1]
		}
		if row.outcome != "" {
			attempt.Outcome = &row.outcome
		}
		check(t, db.StartAttempt(t.Context(), &attempt))
		if row.retry != "" {
			want[attempt.ID] = row.retry
		}
	}
	for range 2 {
		found, err := db.Retries(t.Context())
		check(t, err)
		got := map[int64]string{}
		for _, one := range found {
			got[one.ID] = want[one.ID]
			if one.Number < 2 {
				t.Errorf("the attempt %+v is the first one", one)
			}
		}
		expect(t, "the retries", got, want)
	}
}

func TestManyInterventionsAreAddedTogetherOrNotAtAll(t *testing.T) {
	db := open(t, testrepo.New(t, "go"))
	intervention := func(ref string) store.Intervention {
		return store.Intervention{Feature: "docs/tips", At: started.UTC(), Kind: store.Restart, Source: store.Inferred, Evidence: "why", Ref: ref}
	}
	refs := func() (refs []string) {
		found, err := db.Interventions(t.Context())
		check(t, err)
		for _, one := range found {
			refs = append(refs, one.Ref)
		}
		return refs
	}
	if err := db.AddInterventions(t.Context(), []store.Intervention{intervention("1"), intervention("")}); err == nil || !strings.Contains(err.Error(), "ref") {
		t.Errorf("without a ref the error is %v", err)
	}
	expect(t, "the interventions after an error", refs(), []string(nil))
	for range 2 {
		check(t, db.AddInterventions(t.Context(), []store.Intervention{intervention("1"), intervention("2"), intervention("1")}))
		expect(t, "the interventions", refs(), []string{"1", "2"})
	}
}

// Two runs find the same at the same time, and each looks first what the database has.
func TestInterventionsAreChosenWithoutAnotherProgramInBetween(t *testing.T) {
	root := testrepo.New(t, "go")
	var group sync.WaitGroup
	for number := range 8 {
		db := open(t, root)
		group.Go(func() {
			err := db.ChooseInterventions(t.Context(), func(known []store.Intervention) []store.Intervention {
				time.Sleep(10 * time.Millisecond)
				if len(known) > 0 {
					return nil
				}
				return []store.Intervention{{Feature: fmt.Sprint("docs/", number), At: started.UTC(), Kind: store.ManualCommit,
					Source: store.Inferred, Evidence: "why", Ref: "a1", SHA: new("a1")}}
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	found, err := open(t, root).Interventions(t.Context())
	check(t, err)
	expect(t, "how many there are", len(found), 1)
}
