package metrics_test

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

var begin = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

func open(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), testrepo.New(t, "go"))
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	return db
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%+v\nwant:\n%+v", name, got, want)
	}
}

// addRun adds a run of a feature. "docs/tips@other" is one on another branch, in another worktree, and
// "docs/tips@feature/x@other" one on the same branch in another worktree.
func addRun(t *testing.T, db *store.Store, about string, outcome store.RunOutcome) store.Run {
	t.Helper()
	names := strings.Split(about, "@")
	if len(names) == 1 {
		names = append(names, "feature/x")
	}
	run := store.Run{Kind: store.Loop, Feature: names[0], Branch: names[1], Worktree: "/work/" + names[len(names)-1], StartSHA: "a1",
		Adapter: new("stub"), StartedAt: begin}
	if outcome != "" {
		run.Outcome = &outcome
	}
	check(t, db.AddRun(t.Context(), &run))
	return run
}

// maybe is nil for "-", which is how a row writes what nobody knows.
func maybe(value string) *string {
	if value == "-" {
		return nil
	}
	return &value
}

// seed adds what each line says, in this order:
//
//	<feature> <task> <stage> <outcome> <risk> <model> <duration> <cost: 12r reported, 12e estimated>
//	import <the same as above>   an attempt that was imported
//	run <feature> <outcome>      a run without a session
//
// Every attempt gets a run of its own.
func seed(t *testing.T, db *store.Store, rows string) {
	t.Helper()
	for line := range strings.Lines(rows) {
		words := strings.Fields(line)
		switch {
		case len(words) == 0:
		case words[0] == "run":
			addRun(t, db, words[1], store.RunOutcome(words[2]))
		case len(words) == 9 && words[0] == "import":
			run := addRun(t, db, words[1], "")
			run.Kind, run.Adapter = store.Import, nil
			check(t, db.UpdateRun(t.Context(), run))
			addAttempt(t, db, run, words[2:])
		case len(words) == 8:
			addAttempt(t, db, addRun(t, db, words[0], ""), words[1:])
		default:
			t.Fatalf("the row %q is not complete", line)
		}
	}
}

func addAttempt(t *testing.T, db *store.Store, run store.Run, words []string) {
	t.Helper()
	attempt := store.Attempt{RunID: run.ID, Task: maybe(words[0]), Stage: words[1], BeforeSHA: "a1", StartedAt: begin,
		Risk: maybe(words[3]), Model: maybe(words[4])}
	if words[2] != "-" {
		attempt.Outcome = new(store.AttemptOutcome(words[2]))
	}
	if words[5] != "-" {
		took, err := time.ParseDuration(words[5])
		check(t, err)
		attempt.EndedAt = new(begin.Add(took))
	}
	if words[6] != "-" {
		source := store.Reported
		if strings.HasSuffix(words[6], "e") {
			source = store.Estimated
		}
		cost, err := strconv.ParseInt(words[6][:len(words[6])-1], 10, 64)
		check(t, err)
		attempt.CostNanoUSD, attempt.CostSource = &cost, &source
	}
	check(t, db.StartAttempt(t.Context(), &attempt))
}

func read(t *testing.T, db *store.Store, filter metrics.Filter) *metrics.Metrics {
	t.Helper()
	found, err := metrics.Read(t.Context(), db, filter)
	check(t, err)
	if found == nil {
		t.Fatal("there are no metrics")
	}
	expect(t, "the filter", found.Filter, filter)
	return found
}

// known writes a value of a figure, and "unknown" for nil.
func known[T any](value *T) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprint(*value)
}

func firstPass(m *metrics.Metrics) string {
	return fmt.Sprintf("%d of %d, %s", m.FirstPass.Passed, m.FirstPass.Finished, known(m.FirstPass.Rate))
}

func durations(m *metrics.Metrics) string {
	d := m.Durations
	return fmt.Sprintf("median %s, p95 %s of %d, %d unknown", known(d.Median), known(d.P95), d.Attempts, d.Unknown)
}

func cost(m *metrics.Metrics) string {
	c := m.Cost
	partial := ""
	if c.Partial {
		partial = " partial"
	}
	return fmt.Sprintf("%s = %s of %d reported + %s of %d estimated, %d known, %d unknown, %s for each of %d%s", known(c.Total),
		known(c.Reported.NanoUSD), c.Reported.Attempts, known(c.Estimated.NanoUSD), c.Estimated.Attempts,
		c.Attempts, c.Unknown, known(c.PerTask), c.Tasks, partial)
}

func TestFirstPass(t *testing.T) {
	for name, test := range map[string]struct{ rows, want string }{
		"no attempt": {"", "0 of 0, unknown"},
		"an expected Red is a success": {`
			docs/tips T01 2-test  red_valid - - 1m -
			docs/tips T01 3-build accepted  - - 1m -`, "1 of 1, 1"},
		"a task that is not finished does not count": {`
			docs/tips T01 2-test  red_valid - - 1m -
			docs/tips T02 3-build failed    - - 1m -
			docs/tips T02 3-build -         - - -  -`, "0 of 0, unknown"},
		"a second build": {`
			docs/tips T01 2-test  red_valid - - 1m -
			docs/tips T01 3-build failed    - - 1m -
			docs/tips T01 3-build accepted  - - 1m -`, "0 of 1, 0"},
		"a rejected Red before the only build": {`
			docs/tips T01 2-test  red_rejected - - 1m -
			docs/tips T01 2-test  red_valid    - - 1m -
			docs/tips T01 3-build accepted     - - 1m -`, "0 of 1, 0"},
		"the first attempt was cancelled": {`
			docs/tips T01 3-build cancelled - - 1m -
			docs/tips T01 3-build accepted  - - 1m -`, "0 of 1, 0"},
		"a task that was opened again later passed at first": {`
			docs/tips T01 3-build accepted - - 1m -
			docs/tips T01 3-build failed   - - 1m -
			docs/tips T01 3-build accepted - - 1m -`, "1 of 1, 1"},
		"a fix, a task without a Red and one of another feature": {`
			docs/tips  FIX-001 6-fix-execution accepted - - 1m -
			docs/tips  T01     2-test          accepted - - 1m -
			docs/tips  T01     3-build         accepted - - 1m -
			docs/other T01     3-build         timeout  - - 1m -
			docs/other T01     3-build         accepted - - 1m -
			docs/tips  -       4-review        accepted - - 1m -`, "2 of 3, " + fmt.Sprint(2.0/3)},
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			seed(t, db, test.rows)
			expect(t, "the first pass", firstPass(read(t, db, metrics.Filter{})), test.want)
		})
	}
}

// The loop accepts the session of a run that failed or was killed without a new one, for example after a person
// corrected it. Then it goes on with the next task, or it is done.
func TestATaskThatALaterRunAccepted(t *testing.T) {
	const failed = `
		docs/tips T01 2-test  red_valid - - 1m 5r
		docs/tips T01 3-build failed    - - 1m 5r
		`
	for name, test := range map[string]struct{ rows, want string }{
		"nothing came after it":         {failed, "0 of 0, unknown"},
		"the next task started":         {failed + "docs/tips T02 2-test - - - - -", "0 of 1, 0"},
		"the next task is finished too": {failed + "docs/tips T02 3-build accepted - - 1m -", "1 of 2, 0.5"},
		"the loop was done":             {failed + "run docs/tips DONE", "0 of 1, 0"},
		"the loop failed again":         {failed + "run docs/tips FAILED", "0 of 0, unknown"},
		"nobody saw its end":            {"docs/tips T01 3-build - - - - -\nrun docs/tips DONE", "0 of 1, 0"},
		"it failed twice": {failed + "docs/tips T01 3-build failed - - 1m -\nrun docs/tips DONE",
			"0 of 1, 0"},
		"another feature went on":                {failed + "docs/other T02 2-test - - - - -\nrun docs/other DONE", "0 of 0, unknown"},
		"another branch went on":                 {failed + "docs/tips@b T02 2-test - - - - -\nrun docs/tips@b DONE", "0 of 0, unknown"},
		"the branch went on in another worktree": {failed + "docs/tips@feature/x@b T02 2-test - - - - -", "0 of 1, 0"},
		"without a branch another worktree says nothing": {"docs/tips@@a T01 3-build failed - - 1m -\nrun docs/tips@@b DONE",
			"0 of 0, unknown"},
		"the loop was done before it, and a task came later": {"run docs/tips DONE" + failed, "0 of 0, unknown"},
		"it was opened again after the next task": {failed + `docs/tips T02 3-build accepted - - 1m -
			docs/tips T01 3-build failed - - 1m -`, "1 of 1, 1"},
		"its tests were written again": {failed + "docs/tips T01 2-test red_valid - - 1m -", "0 of 0, unknown"},
		"the other task was before it": {"docs/tips T02 2-test failed - - 1m -\n" + failed, "0 of 0, unknown"},
		"only its tests are known":     {"docs/tips T01 2-test failed - - 1m -\nrun docs/tips DONE", "0 of 0, unknown"},
		// It is an earlier one that Git showed later, and nobody knows how it ended.
		"an import after the next task": {failed + `docs/tips T02 3-build accepted - - 1m -
			import docs/tips T01 3-build - - - - -`, "1 of 2, 0.5"},
		"an import after nothing else":      {failed + "import docs/tips T01 3-build - - - - -", "0 of 0, unknown"},
		"an import before the next task":    {"import docs/tips T01 3-build - - - - -\ndocs/tips T02 2-test - - - - -", "0 of 0, unknown"},
		"the build of the same task failed": {failed + "docs/tips T01 3-build failed - - 1m -", "0 of 0, unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			seed(t, db, test.rows)
			expect(t, "the first pass", firstPass(read(t, db, metrics.Filter{})), test.want)
		})
	}
	t.Run("for a stage", func(t *testing.T) {
		db := open(t)
		for _, rows := range []string{`
			docs/tips T01 2-test  failed   - - 1m -
			docs/tips T01 3-build accepted - - 1m -`,
			"docs/tips T02 2-test failed - - 1m -"} {
			seed(t, db, rows)
			expect(t, "the first pass", firstPass(read(t, db, metrics.Filter{Stage: new("2-test")})), "0 of 1, 0")
		}
	})
	t.Run("an import says nothing about the loop", func(t *testing.T) {
		db := open(t)
		seed(t, db, failed)
		run := store.Run{Kind: store.Import, Feature: "docs/tips", Branch: "feature/x", Worktree: "/work/feature/x",
			StartSHA: "a1", StartedAt: begin, Outcome: new(store.RunDone)}
		check(t, db.AddRun(t.Context(), &run))
		addAttempt(t, db, run, strings.Fields("T02 2-test red_valid - - - -"))
		expect(t, "the first pass", firstPass(read(t, db, metrics.Filter{})), "0 of 0, unknown")
	})
}

// Git hides the sessions that failed, and what a session cost.
func TestTasksWithImportedSessions(t *testing.T) {
	const (
		whole = `
			docs/tips T01 2-test  red_valid - opus 1m 10r
			docs/tips T01 3-build accepted  - opus 1m 20r
			`
		imported = `
			import docs/tips T02 2-test  red_valid - - - -
			import docs/tips T02 3-build accepted  - - - -
			`
		partly = `
			import docs/tips T03 2-test  red_valid - -    -  -
			docs/tips        T03 3-build accepted  - opus 1m 6r
			`
	)
	for name, test := range map[string]struct {
		rows            string
		filter          metrics.Filter
		firstPass, cost string
	}{
		"only imported": {imported, metrics.Filter{},
			"0 of 0, unknown, 0 partly imported, 1 left out", "unknown for each of 0, 1 left out, 0 unknown"},
		"one beside a recorded one": {whole + imported, metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 1 left out", "30 for each of 1, 1 left out, 0 unknown"},
		"a recorded build after an imported Red": {partly, metrics.Filter{},
			"0 of 1, 0, 1 partly imported, 0 left out", "unknown for each of 0, 1 left out, 0 unknown"},
		"what is known of its costs still counts": {whole + partly, metrics.Filter{},
			"1 of 2, 0.5, 1 partly imported, 0 left out", "36 for each of 1, 1 left out, 0 unknown"},
		"a recorded failure that a later import finishes": {whole + `
			docs/tips        T04 3-build failed   - opus 1m 5r
			import docs/tips T04 3-build accepted - -    -  -`, metrics.Filter{},
			"1 of 2, 0.5, 1 partly imported, 0 left out", "35 for each of 1, 1 left out, 0 unknown"},
		"an earlier session that an import finds later": {whole + "import docs/tips T01 3-build - - - - -", metrics.Filter{},
			"0 of 1, 0, 1 partly imported, 0 left out", "unknown for each of 0, 1 left out, 0 unknown"},
		// Its costs belong to the total, as those of every task that is not finished, and nobody knows them.
		"one that nobody finished": {whole + "import docs/tips T05 2-test red_valid - - - -", metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 0 left out", "30 for each of 1, 0 left out, 1 unknown partial"},
		"one that nobody finished, with a recorded session": {whole + `
			import docs/tips T05 2-test  red_valid - -    -  -
			docs/tips        T05 3-build failed    - opus 1m 5r`, metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 0 left out", "35 for each of 1, 0 left out, 1 unknown partial"},
		"one that nobody finished beside one that is left out": {whole + imported + "import docs/tips T05 2-test red_valid - - - -", metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 1 left out", "30 for each of 1, 1 left out, 1 unknown partial"},
		"a filter that finishes it": {whole + "import docs/tips T05 2-test red_valid - - - -", metrics.Filter{Stage: new("2-test")},
			"1 of 1, 1, 0 partly imported, 1 left out", "10 for each of 1, 1 left out, 0 unknown"},
		"the same name in another feature": {whole + "import docs/other T01 3-build accepted - - - -", metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 1 left out", "30 for each of 1, 1 left out, 0 unknown"},
		"a recorded attempt without a cost": {whole + imported + "docs/tips T01 3-build failed - opus 1m -", metrics.Filter{},
			"1 of 1, 1, 0 partly imported, 1 left out", "30 for each of 1, 1 left out, 1 unknown partial"},
		// The filter leaves out the imported session, and what it hides is still not known.
		"a filter for the model": {whole + partly, metrics.Filter{Model: new("opus")},
			"1 of 2, 0.5, 1 partly imported, 0 left out", "36 for each of 1, 1 left out, 0 unknown"},
		"a filter for the build": {whole + partly, metrics.Filter{Stage: new("3-build")},
			"1 of 2, 0.5, 1 partly imported, 0 left out", "26 for each of 1, 1 left out, 0 unknown"},
		"a filter for the stage that was imported": {whole + partly, metrics.Filter{Stage: new("2-test")},
			"1 of 1, 1, 0 partly imported, 1 left out", "10 for each of 1, 1 left out, 0 unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			seed(t, db, test.rows)
			found := read(t, db, test.filter)
			first, cost := found.FirstPass, found.Cost
			expect(t, "the first pass", fmt.Sprintf("%s, %d partly imported, %d left out", firstPass(found), first.PartlyImported, first.Imported),
				test.firstPass)
			partial := ""
			if cost.PerTaskPartial {
				partial = " partial"
			}
			expect(t, "the cost for each task", fmt.Sprintf("%s for each of %d, %d left out, %d unknown%s", known(cost.PerTask), cost.Tasks,
				cost.Imported, cost.PerTaskUnknown, partial), test.cost)
		})
	}
}

// The total is about every attempt, so an imported one makes it partial.
func TestTheTotalCostCountsImportedAttempts(t *testing.T) {
	db := open(t)
	seed(t, db, `
		docs/tips        T01 3-build accepted - - 1m 10r
		import docs/tips T02 3-build accepted - - -  -`)
	expect(t, "the cost", cost(read(t, db, metrics.Filter{})),
		"10 = 10 of 1 reported + unknown of 0 estimated, 1 known, 1 unknown, 10 for each of 1 partial")
}

func TestDurations(t *testing.T) {
	for name, test := range map[string]struct {
		took []string
		want string
	}{
		"none":                       {nil, "median unknown, p95 unknown of 0, 0 unknown"},
		"a sample of one":            {[]string{"90s"}, "median 1m30s, p95 1m30s of 1, 0 unknown"},
		"two":                        {[]string{"4s", "1s"}, "median 2.5s, p95 4s of 2, 0 unknown"},
		"ties":                       {[]string{"2s", "9s", "2s", "2s", "9s"}, "median 2s, p95 9s of 5, 0 unknown"},
		"all the same":               {[]string{"3s", "3s", "3s", "3s"}, "median 3s, p95 3s of 4, 0 unknown"},
		"one without an end":         {[]string{"1s", "-", "3s"}, "median 2s, p95 3s of 2, 1 unknown"},
		"only without an end":        {[]string{"-"}, "median unknown, p95 unknown of 0, 1 unknown"},
		"no time at all":             {[]string{"0s"}, "median 0s, p95 0s of 1, 0 unknown"},
		"the clock was turned back":  {[]string{"-1h", "5s"}, "median 5s, p95 5s of 1, 1 unknown"},
		"one of twenty was too long": {append(strings.Fields(strings.Repeat("1s ", 19)), "1h"), "median 1s, p95 1s of 20, 0 unknown"},
		"two of twenty were":         {append(strings.Fields(strings.Repeat("1s ", 18)), "1h", "2h"), "median 1s, p95 1h0m0s of 20, 0 unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			for _, took := range test.took {
				// Also an attempt that failed took its time.
				seed(t, db, "docs/tips T01 3-build failed - - "+took+" -")
			}
			expect(t, "the durations", durations(read(t, db, metrics.Filter{})), test.want)
		})
	}
}

func TestCost(t *testing.T) {
	for name, test := range map[string]struct{ rows, want string }{
		"no attempt": {"", "unknown = unknown of 0 reported + unknown of 0 estimated, 0 known, 0 unknown, unknown for each of 0"},
		"no attempt has one": {`
			docs/tips T01 3-build accepted - - 1m -`,
			"unknown = unknown of 0 reported + unknown of 0 estimated, 0 known, 1 unknown, unknown for each of 1"},
		"a known zero": {`
			docs/tips T01 3-build accepted - - 1m 0r`,
			"0 = 0 of 1 reported + unknown of 0 estimated, 1 known, 0 unknown, 0 for each of 1"},
		"both sources, and what failed": {`
			docs/tips T01 2-test   red_valid    - - 1m 100r
			docs/tips T01 3-build  failed       - - 1m 30e
			docs/tips T01 3-build  accepted     - - 1m 7e
			docs/tips T02 2-test   red_rejected - - 1m 10r
			docs/tips T03 3-build  accepted     - - 1m 1r
			docs/tips -   4-review accepted     - - 1m 4r`,
			"152 = 115 of 4 reported + 37 of 2 estimated, 6 known, 0 unknown, 76 for each of 2"},
		"partly unknown": {`
			docs/tips T01 2-test  red_valid - - 1m 100e
			docs/tips T01 3-build accepted  - - 1m -`,
			"100 = unknown of 0 reported + 100 of 1 estimated, 1 known, 1 unknown, 100 for each of 1 partial"},
		"no task is finished": {`
			docs/tips T01 2-test red_valid - - 1m 100e`,
			"100 = unknown of 0 reported + 100 of 1 estimated, 1 known, 0 unknown, unknown for each of 0"},
		"rounded half up": {`
			docs/tips T01 3-build accepted - - 1m 1r
			docs/tips T02 3-build accepted - - 1m 2r`,
			"3 = 3 of 2 reported + unknown of 0 estimated, 2 known, 0 unknown, 2 for each of 2"},
		"rounded down": {`
			docs/tips T01 3-build accepted - - 1m 1r
			docs/tips T02 3-build accepted - - 1m 0r
			docs/tips T03 3-build accepted - - 1m 0r`,
			"1 = 1 of 3 reported + unknown of 0 estimated, 3 known, 0 unknown, 0 for each of 3"},
		"the largest": {`
			docs/tips T01 3-build accepted - - 1m 9223372036854775806r
			docs/tips T02 3-build accepted - - 1m 1e`,
			"9223372036854775807 = 9223372036854775806 of 1 reported + 1 of 1 estimated, 2 known, 0 unknown, 4611686018427387904 for each of 2"},
		"too large": {`
			docs/tips T01 3-build accepted - - 1m 9223372036854775807r
			docs/tips T02 3-build accepted - - 1m 1e
			docs/tips T03 3-build accepted - - 1m -`,
			"unknown = 9223372036854775807 of 1 reported + 1 of 1 estimated, 2 known, 1 unknown, unknown for each of 3"},
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			seed(t, db, test.rows)
			expect(t, "the cost", cost(read(t, db, metrics.Filter{})), test.want)
		})
	}
}

// As floating point numbers of dollars, these do not add up to the exact total.
func TestThousandsOfSmallCostsAreExact(t *testing.T) {
	db := open(t)
	run := addRun(t, db, "docs/tips", "")
	var reported, estimated, asDollars float64
	for i := range 5000 {
		nano := 100_000_001 + int64(i%7)
		source := store.Reported
		if i%2 == 1 {
			source = store.Estimated
		}
		if source == store.Reported {
			reported += float64(nano) // whole numbers of this size are exact
		} else {
			estimated += float64(nano)
		}
		asDollars += float64(nano) / 1e9
		check(t, db.AddAttempt(t.Context(), &store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "3-build", Number: i + 1,
			BeforeSHA: "a1", StartedAt: begin, Outcome: new(store.Accepted), CostNanoUSD: &nano, CostSource: &source}))
	}
	if asDollars == (reported+estimated)/1e9 {
		t.Error("the costs do not show the problem")
	}
	total := int64(reported + estimated)
	expect(t, "the cost", cost(read(t, db, metrics.Filter{})), fmt.Sprintf(
		"%d = %d of 2500 reported + %d of 2500 estimated, 5000 known, 0 unknown, %d for each of 1",
		total, int64(reported), int64(estimated), total))
}

func TestOutcomesAndRetries(t *testing.T) {
	db := open(t)
	seed(t, db, `
		docs/tips T01 2-test   red_rejected - - 1m -
		docs/tips T01 2-test   red_valid    - - 1m -
		docs/tips T01 3-build  timeout      - - 1m -
		docs/tips T01 3-build  cancelled    - - 1m -
		docs/tips T01 3-build  failed       - - -1s -
		docs/tips T01 3-build  -            - - -  -
		docs/tips T01 3-build  accepted     - - 1m -
		docs/tips -   4-review accepted     - - 1m -
		docs/tips -   4-review newer        - - 1m -`)
	found := read(t, db, metrics.Filter{})
	expect(t, "the outcomes", found.Outcomes, metrics.Outcomes{Accepted: 2, ExpectedRed: 1, RejectedRed: 1, Failed: 1,
		TimedOut: 1, Cancelled: 1, Unknown: 2})
	expect(t, "the retries", found.Retries, 5)
	var lines []string
	for _, one := range found.Attempts {
		lines = append(lines, fmt.Sprintf("%s %s %d worked %t retry %t took %s", one.Feature, one.Stage, one.Number, one.Worked,
			one.Retry, known(one.Duration)))
	}
	expect(t, "the attempts", lines, []string{
		"docs/tips 2-test 1 worked false retry false took 1m0s",
		"docs/tips 2-test 2 worked true retry true took 1m0s",
		"docs/tips 3-build 1 worked false retry false took 1m0s",
		"docs/tips 3-build 2 worked false retry true took 1m0s",
		"docs/tips 3-build 3 worked false retry true took unknown",
		"docs/tips 3-build 4 worked false retry true took unknown",
		"docs/tips 3-build 5 worked true retry true took 1m0s",
		"docs/tips 4-review 1 worked true retry false took 1m0s",
		"docs/tips 4-review 2 worked false retry false took 1m0s",
	})
}

func TestTheFilter(t *testing.T) {
	db := open(t)
	seed(t, db, `
		docs/tips  T01 2-test  red_valid    Low  opus   1m 1r
		docs/tips  T01 3-build failed       Low  opus   2m 2r
		docs/tips  T01 3-build accepted     Low  sonnet 3m 4r
		docs/tips  T02 2-test  red_rejected High sonnet 4m 8r
		docs/tips  T02 2-test  red_valid    High opus   5m 16r
		docs/tips  T02 3-build accepted     High sonnet 6m 32r
		docs/other T01 2-test  red_valid    -    -      7m 64r
		docs/other T01 3-build accepted     -    opus   8m 128r`)
	for name, test := range map[string]struct {
		filter    metrics.Filter
		attempts  int
		firstPass string
		perTask   string
		total     int64
	}{
		"all":                      {metrics.Filter{}, 8, "1 of 3, " + fmt.Sprint(1.0/3), "85", 255},
		"a feature":                {metrics.Filter{Feature: new("docs/tips")}, 6, "0 of 2, 0", "32", 63},
		"a risk":                   {metrics.Filter{Risk: new("High")}, 3, "0 of 1, 0", "56", 56},
		"an unknown risk":          {metrics.Filter{Risk: new("")}, 2, "1 of 1, 1", "192", 192},
		"the tests":                {metrics.Filter{Stage: new("2-test")}, 4, "2 of 3, " + fmt.Sprint(2.0/3), "30", 89},
		"the builds":               {metrics.Filter{Stage: new("3-build")}, 4, "2 of 3, " + fmt.Sprint(2.0/3), "55", 166},
		"a model that ends a task": {metrics.Filter{Model: new("sonnet")}, 3, "0 of 2, 0", "22", 44},
		// The task that another model had to finish does not count for this one, but what it cost does.
		"a model that failed":  {metrics.Filter{Model: new("opus")}, 4, "1 of 1, 1", "147", 147},
		"an unknown model":     {metrics.Filter{Model: new("")}, 1, "0 of 0, unknown", "unknown", 64},
		"all of them together": {metrics.Filter{Feature: new("docs/tips"), Risk: new("High"), Stage: new("2-test"), Model: new("opus")}, 1, "0 of 1, 0", "16", 16},
	} {
		t.Run(name, func(t *testing.T) {
			found := read(t, db, test.filter)
			expect(t, "the number of attempts", len(found.Attempts), test.attempts)
			expect(t, "the first pass", firstPass(found), test.firstPass)
			expect(t, "the cost for each task", known(found.Cost.PerTask), test.perTask)
			expect(t, "the total", known(found.Cost.Total), fmt.Sprint(test.total))
			expect(t, "the durations", found.Durations.Attempts, test.attempts)
			expect(t, "the choices", found.Choices, metrics.Choices{Features: []string{"docs/other", "docs/tips"},
				Risks: []string{"", "High", "Low"}, Stages: []string{"2-test", "3-build"}, Models: []string{"", "opus", "sonnet"}})
		})
	}
	t.Run("nothing passes", func(t *testing.T) {
		found := read(t, db, metrics.Filter{Feature: new("docs/gone")})
		found.Filter, found.Choices = metrics.Filter{}, metrics.Choices{}
		expect(t, "the metrics", *found, metrics.Metrics{})
	})
}

// R-007: one name for a model, whatever the arguments called it. What was asked for counts only if nobody said more.
func TestAModelHasTheNameThatTheToolReported(t *testing.T) {
	db := open(t)
	run := addRun(t, db, "docs/tips", "")
	for _, one := range []struct{ asked, reported string }{{"opus", "opus-5"}, {"-", "opus-5"}, {"opus", "-"}, {"-", "-"}, {"opus-5", "opus-5"}, {"fast", "opus-5"}} {
		check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "2-test", BeforeSHA: "a1", StartedAt: begin,
			Model: maybe(one.asked), ReportedModel: maybe(one.reported)}))
	}
	for model, want := range map[string][]int{"opus-5": {1, 2, 5, 6}, "opus": {3}, "": {4}} {
		found := read(t, db, metrics.Filter{Model: &model})
		expect(t, "the choices", found.Choices.Models, []string{"", "opus", "opus-5"})
		var numbers []int
		for _, one := range found.Attempts {
			numbers = append(numbers, one.Number)
			expect(t, "the model that the attempt used", known(one.UsedModel()), cmp.Or(model, "unknown"))
		}
		expect(t, "the attempts with the model "+model, numbers, want)
		out, err := found.Export(metrics.JSON, func(text string) string { return text })
		check(t, err)
		written := `"model": "` + model + `"`
		if model == "" {
			written = `"model": null`
		}
		expect(t, "how often the export has "+written, strings.Count(string(out), written), len(want)+1) // once as the filter
	}
}

func TestDecisionsAreApartFromInferredInterventions(t *testing.T) {
	db := open(t)
	seed(t, db, "docs/tips T01 3-build accepted Low opus 1m 1r")
	for _, one := range []store.Intervention{
		{Feature: "docs/tips", Kind: store.Restart, Source: store.Inferred, Ref: "1"},
		{Feature: "docs/tips", Kind: store.Decision, Source: store.Explicit, Ref: "2"},
		{Feature: "docs/tips", Kind: store.ManualCommit, Source: store.Inferred, Ref: "3"},
		{Feature: "docs/only", Kind: store.Decision, Source: store.Explicit, Ref: "4"},
	} {
		one.At, one.Evidence = begin, "what shows "+one.Ref
		check(t, db.AddIntervention(t.Context(), &one))
	}
	evidence := func(all []store.Intervention) (found string) {
		for _, one := range all {
			found += one.Evidence + ", "
		}
		return found
	}
	for name, test := range map[string]struct {
		filter              metrics.Filter
		decisions, inferred string
	}{
		"all":                  {metrics.Filter{}, "what shows 2, what shows 4, ", "what shows 1, what shows 3, "},
		"a feature":            {metrics.Filter{Feature: new("docs/tips")}, "what shows 2, ", "what shows 1, what shows 3, "},
		"only the feature has": {metrics.Filter{Feature: new("docs/only"), Risk: new("High"), Stage: new("2-test"), Model: new("x")}, "what shows 4, ", ""},
	} {
		t.Run(name, func(t *testing.T) {
			found := read(t, db, test.filter)
			expect(t, "the decisions", evidence(found.Decisions), test.decisions)
			expect(t, "the inferred ones", evidence(found.Inferred), test.inferred)
			expect(t, "the features to choose from", found.Choices.Features, []string{"docs/only", "docs/tips"})
		})
	}
}

func TestReadSaysWhyItCannot(t *testing.T) {
	db := open(t)
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if found, err := metrics.Read(ctx, db, metrics.Filter{}); err == nil || found != nil {
		t.Errorf("without time to read the answer is %v, %v", found, err)
	}
}
