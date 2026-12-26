package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// evidence is a project with one attempt, which a test changes before it reads its evidence.
type evidence struct {
	repo
	db      *store.Store
	attempt app.Attempt
}

func newEvidence(t *testing.T) *evidence {
	t.Helper()
	project := newRepo(t)
	recorded(t, project, tips)
	db, err := store.Open(t.Context(), project.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	found, err := app.ReadMetrics(t.Context(), project.root, app.MetricsFilter{})
	if err != nil || len(found.Attempts) != 1 {
		t.Fatalf("the metrics are %v, %v", found, err)
	}
	return &evidence{project, db, found.Attempts[0]}
}

func (e *evidence) read(t *testing.T) *app.Record {
	t.Helper()
	record, err := app.ReadAttempt(t.Context(), filepath.Join(e.root, tips), e.attempt)
	if err != nil || record == nil {
		t.Fatalf("the evidence is %v, %v", record, err)
	}
	return record
}

func equal(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %#v, want %#v", name, got, want)
	}
}

func TestReadAttemptHasItsEventsAndItsVerdict(t *testing.T) {
	e := newEvidence(t)
	nothing := e.read(t)
	equal(t, "the events", len(nothing.Events), 0)
	equal(t, "the verdict", nothing.Verdict, (*app.Verdict)(nil))
	equal(t, "the log", nothing.Log, app.Log{})

	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	for _, event := range []store.Event{
		{AttemptID: &e.attempt.ID, Text: "first"}, {Text: "of the run"}, {AttemptID: new(int64(99)), Text: "of another"},
		{AttemptID: &e.attempt.ID, Text: "last"},
	} {
		event.RunID, event.At, event.Kind = e.attempt.RunID, at, "log"
		if err := e.db.AddEvent(t.Context(), &event); err != nil {
			t.Fatal(err)
		}
	}
	verdict := store.RedVerdict{AttemptID: e.attempt.ID, Reasons: new("one\ntwo"), Evidence: "\x1b[1;31mred\x1b[0m\r\n\n\ttab\x07\n"}
	if err := e.db.SetRedVerdict(t.Context(), verdict); err != nil {
		t.Fatal(err)
	}
	found := e.read(t)
	var texts []string
	for _, event := range found.Events {
		texts = append(texts, event.Text)
	}
	equal(t, "the events", texts, []string{"first", "last"})
	equal(t, "the verdict", found.Verdict, &app.Verdict{Reasons: []string{"one", "two"}, Evidence: []string{"red", "", "    tab^G"}})
}

func TestReadAttemptHasItsCommits(t *testing.T) {
	e := newEvidence(t)
	head := e.output("rev-parse", "HEAD")
	e.attempt.BeforeSHA, e.attempt.AfterSHA = head, &head
	equal(t, "both", e.read(t).After, app.Point{Name: head, Label: "After", SHA: head})
	equal(t, "both", e.read(t).Before, app.Point{Name: head, Label: "Before", SHA: head})

	const gone = "0123456789012345678901234567890123456789"
	e.attempt.BeforeSHA, e.attempt.AfterSHA = "", new(gone)
	record := e.read(t)
	equal(t, "without a commit", record.Before.Problem, "nobody knows the commit")
	equal(t, "a commit that is gone", record.After.Problem, "Git no longer has the commit 0123456789")
	e.attempt.AfterSHA = nil
	equal(t, "without an end", e.read(t).After.Problem, "nobody knows the commit")
}

func TestReadAttemptHasItsLog(t *testing.T) {
	e := newEvidence(t)
	directory := filepath.Dir(e.db.Path())
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.attempt.LogPath = new("a.log")
	equal(t, "a log that is gone", e.read(t).Log, app.Log{Path: ".git/spl/a.log", Problem: "the file is gone"})
	write("a.log", "")
	equal(t, "an empty log", e.read(t).Log, app.Log{Path: ".git/spl/a.log"})
	write("a.log", "one\n\ntwo")
	equal(t, "a log", e.read(t).Log, app.Log{Path: ".git/spl/a.log", Lines: []string{"one", "", "two"}})

	// Of a long one only the end is read, from the start of a line.
	var long strings.Builder
	for i := range 200_000 {
		fmt.Fprintf(&long, "line %06d\n", i)
	}
	write("a.log", long.String())
	log := e.read(t).Log
	first, number := log.Lines[0], len(log.Lines)
	equal(t, "the number of lines", number, (1<<20)/12)
	equal(t, "the first line", first, fmt.Sprintf("line %06d", 200_000-number))
	equal(t, "the last line", log.Lines[number-1], "line 199999")
	equal(t, "what is left out", log.LeftOut, int64(12*(200_000-number)))
	write("a.log", strings.Repeat("x", 3<<20))
	log = e.read(t).Log
	equal(t, "a long line", []int64{int64(len(log.Lines)), int64(len(log.Lines[0])), log.LeftOut}, []int64{1, 1 << 20, 2 << 20})

	// The name comes from the database, and cannot be of any other file.
	e.write("secret.txt", "secret\n")
	if err := os.Symlink(filepath.Join(e.root, "secret.txt"), filepath.Join(directory, "link.log")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../../secret.txt", filepath.Join(e.root, "secret.txt"), "link.log", ""} {
		e.attempt.LogPath = &name
		if log := e.read(t).Log; log.Problem == "" || log.Lines != nil {
			t.Errorf("the log %q is read: %+v", name, log)
		}
	}
}

func TestReadAttemptSaysWhyItCannot(t *testing.T) {
	e := newEvidence(t)
	if record, err := app.ReadAttempt(t.Context(), t.TempDir(), e.attempt); record != nil || err == nil {
		t.Errorf("outside a repository the evidence is %v, %v", record, err)
	}
	if err := e.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.db.Path(), []byte(strings.Repeat("no database", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	record, err := app.ReadAttempt(t.Context(), e.root, e.attempt)
	if record != nil || err == nil || !strings.Contains(err.Error(), e.db.Path()) {
		t.Errorf("without a database the evidence is %v, %v", record, err)
	}
}

func TestOutcomeForAPerson(t *testing.T) {
	for outcome, want := range map[store.AttemptOutcome]string{
		store.Accepted: "accepted", store.RedValid: "expected Red", store.RedRejected: "rejected Red", store.Failed: "failed",
		store.TimedOut: "timed out", store.Cancelled: "cancelled",
	} {
		equal(t, want, app.Outcome(app.Attempt{Attempt: store.Attempt{Outcome: &outcome}}), want)
	}
	equal(t, "no end", app.Outcome(app.Attempt{}), "unknown")
}
