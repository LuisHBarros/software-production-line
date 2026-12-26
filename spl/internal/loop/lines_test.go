package loop_test

import (
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

func TestReadTellsTheLinesOfTheLoopApart(t *testing.T) {
	for text, want := range map[string]loop.Line{
		"== T01 2-test": {Kind: loop.Session, Task: "T01", Stage: "2-test"},
		// A session, a check or a test report may not end its last line.
		"All done.== FIX-001 6-fix-execution": {Kind: loop.Session, Text: "== FIX-001 6-fix-execution",
			Task: "FIX-001", Stage: "6-fix-execution"},
		"ralph: T01: red is valid: .git/production-line-red/tips-T01": {Kind: loop.Red, Task: "T01", Valid: true,
			Evidence: ".git/production-line-red/tips-T01"},
		"ok  \tbill\t0.1sralph: FIX-001: red is not valid: /a: b/red/tips-FIX-001": {Kind: loop.Red,
			Text: "ralph: FIX-001: red is not valid: /a: b/red/tips-FIX-001", Task: "FIX-001", Evidence: "/a: b/red/tips-FIX-001"},
		"ralph: warning: 1a2b3c deletes tests: a_test.go": {Kind: loop.Warning},
		"ralph: finished T01: 1a2b3c 4d5e6f":              {Kind: loop.Finished, Task: "T01"},
		"ralph: DONE: no open tasks":                      {Kind: loop.Result, Outcome: store.RunDone},
		"ralph: LIMIT: 1 tasks finished, next is FIX-001": {Kind: loop.Result, Outcome: store.RunLimit},
		"ralph: FAILED T01 2-test: red is not valid: a: b; c": {Kind: loop.Result, Outcome: store.RunFailed,
			Task: "T01", Stage: "2-test", Reason: "red is not valid: a: b; c"},
		"ralph: FAILED before the first session: the checks fail": {Kind: loop.Result, Outcome: store.RunFailed,
			Reason: "the checks fail"},
		"ralph: FAILED before T02: tests fail before the change: a: b": {Kind: loop.Result, Outcome: store.RunFailed,
			Reason: "tests fail before the change: a: b"},
		"ralph: FAILED T01 3-build: interrupted": {Kind: loop.Result, Outcome: store.RunCancelled,
			Task: "T01", Stage: "3-build", Reason: "interrupted"},
		"ralph: FAILED T01 3-build: the session failed (exit 3): interrupted": {Kind: loop.Result, Outcome: store.RunFailed,
			Task: "T01", Stage: "3-build", Reason: "the session failed (exit 3): interrupted"},
		"I read ralph: DONE: no open tasks.ralph: FAILED T01 3-build: the checks fail": {Kind: loop.Result,
			Text: "ralph: FAILED T01 3-build: the checks fail", Outcome: store.RunFailed, Task: "T01", Stage: "3-build",
			Reason: "the checks fail"},
		// A line that a later loop could have. It is kept, but nothing is read from it.
		"ralph: T01: red is unclear": {Kind: loop.Log},
		"ralph: DONEISH":             {Kind: loop.Log},
		"ralph: ":                    {Kind: loop.Log},
		// What a session or a check prints.
		"":          {},
		"some text": {},
		"the next stage is == T01 3-build, I think": {},
		"==== test session starts ====":             {},
		"== T01":                                    {},
		"I read ralph: hello":                       {},
	} {
		if want.Text == "" && want.Kind != loop.Other {
			want.Text = text
		}
		if got := loop.Read(text); got != want {
			t.Errorf("%q is read as\n%+v, want\n%+v", text, got, want)
		}
	}
}
