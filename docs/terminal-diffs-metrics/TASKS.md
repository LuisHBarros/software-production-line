# Tasks — terminal-diffs-metrics

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

## Implementation

- [x] T01 — Start the spl module with a version command and a test repository helper

  Requirements: AC-08
  Depends on: none
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl version` prints the version and the framework directory that it will use.
  - `testrepo.New(t, "go")` copies a fixture into a temporary Git repository, as
    `tests/helpers.sh` does, and puts a failing stub of every agent first on `PATH`.

  Verification:
  - Go tests for both, with Go only.

- [x] T02 — Find PROJECT.md and read its settings as lib.sh does

  Requirements: AC-01
  Depends on: T01
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - The same search order: `$PRODUCTION_LINE_DIR`, `.production-line/`, `docs/`, and the same
    errors when none has it.
  - `Setting(key)` returns the first `- key: value`, with backticks removed as lib.sh does, and
    lists split on commas.

  Verification:
  - Table tests on the three fixtures, and one that runs `lib.sh setting` for every key and
    compares.

- [x] T03 — Read the artifacts of a feature

  Requirements: AC-01, AC-04
  Depends on: T02
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - PLAN status and criteria, task lines with their box and fields, REVIEW header SHAs and
    findings with Decision, File and Leads to, VERIFICATION statuses, LEARNINGS statuses.
  - Each value keeps the file and line it came from.

  Verification:
  - Golden tests on the features of the three fixtures and on `docs/split-ralph`.
  - The task fields match `task_fields` of lib.sh on the same file.

- [x] T04 — Read the Git state that the workflow needs

  Requirements: AC-01, AC-03
  Depends on: T01
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - Branch, HEAD, dirty files, merge base with `Base branch`, commits with their
    `Production-Line` trailer, and whether the loop lock is held or a loop state file exists.

  Verification:
  - Tests on a throwaway repository with commits made by the test.

- [x] T05 — Work out the next action and its blockers

  Requirements: AC-01
  Depends on: T03, T04
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - One rule for each row of the stage table in README.md: no PROJECT.md, PROJECT not approved,
    no plan, plan not approved, open T task, review missing, PENDING findings, approved findings
    without fix tasks, uncommitted fix tasks, open FIX task, verification missing or
    REQUEST_CHANGES, learnings PROPOSED, nothing left.
  - Blockers: dirty tree, protected branch, lock held, a loop state that waits for a person,
    changed Sources.
  - Each answer names the file and line that decided it.

  Verification:
  - A table test with one case for each rule, built from fixture files and commits.

- [x] T06 — Print the status from the command line

  Requirements: AC-01
  Depends on: T05
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl status [feature-dir]` prints project, branch, feature, next action and blockers in
    80 columns; `--json` prints the same as one object.
  - Without a feature it picks the one whose directory matches the branch name, else lists them.

  Verification:
  - Golden tests of both outputs on the Go and Python fixtures.

- [x] T07 — Open the TUI on the home screen

  Requirements: AC-01, AC-02
  Depends on: T06
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl` opens a Bubble Tea app with the status of T06, a key map in the footer, `?` for help
    and `q` to quit. Below 80 columns the panels stack.
  - The TUI calls only `internal/app`.

  Verification:
  - teatest golden files at 60x20 and 120x40.
  - A test that fails if `internal/tui` imports anything under `internal/` but `app`.

- [x] T08 — Build the revision points and the diff between two of them

  Requirements: AC-03
  Depends on: T03, T04
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Points: merge base, reviewed commit, verified commit, each fix commit by trailer, HEAD and
    the worktree, each with its label.
  - The diff of two points is read from `git diff` into files, hunks and lines, with renames,
    binary files and an option to ignore whitespace.

  Verification:
  - Tests on a repository with a rename, a binary file and a whitespace-only change.

- [x] T09 — Show diffs in the TUI

  Requirements: AC-02, AC-03
  Depends on: T07, T08
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Unified and side-by-side, switched with one key. Side-by-side falls back to unified below
    100 columns and says so.
  - Syntax highlighting by file type, next and previous file and hunk, `/` to search with `n`
    and `N`, `w` to toggle whitespace, a picker for the two points.
  - `spl diff <from> <to>` prints the same files, hunks and lines as text. A point is `merge-base`,
    `reviewed`, `verified`, a fix such as `FIX-001`, `head`, `worktree`, or a commit that Git knows.

  Verification:
  - teatest golden files for both views and for a search.
  - A golden test of `spl diff`, and tests of its points and its errors.

- [x] T10 — Jump from a finding to its line and flag stale findings

  Requirements: AC-04
  Depends on: T09
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A findings panel lists the findings of `REVIEW.md` with severity and decision.
  - Enter opens the diff from the reviewed commit to the chosen point at the finding's line,
    moved through the hunks in between.
  - Stale when the file changed after the reviewed commit, or when the line cannot be mapped.

  Verification:
  - A test with a fix commit above the finding's line: the jump lands on the moved line, and the
    finding is stale. One without changes to the file: not stale.

- [x] T11 — Store runs, attempts and events in SQLite

  Requirements: AC-05, AC-06
  Depends on: T01
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - The schema of the plan, created by numbered migrations, in `<git common dir>/spl/spl.db`,
    WAL mode, shared by worktrees.
  - Unknown values are NULL in and out; the Go types use pointers or sql.Null types for them.

  Verification:
  - Tests that a NULL cost reads back as unknown, that two connections from two worktrees write
    without losing rows, and that migrations run twice without change.

- [ ] T12 — Run ralph.sh and record what it does

  Requirements: AC-05, AC-08
  Depends on: T04, T11
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl loop <feature-dir> [max] [-- args]` runs `scripts/ralph.sh` with the same arguments
    and prints its output as it comes.
  - Each known line becomes an event: `== <task> <stage>` opens an attempt, the Red verdict
    closes stage 2 as red_valid or red_rejected and saves a copy of the evidence file, `finished`
    accepts, the last line sets the outcome.
  - The outcome comes from the last line. No last line is UNKNOWN; a usage error is USAGE.
  - The attempt number counts earlier attempts of the same task and stage in the database.

  Verification:
  - Integration tests with `tests/fixtures/agent.sh` on the Go fixture for DONE, LIMIT, FAILED
    after a missing build, a rejected Red, a usage error and a killed loop.

- [ ] T13 — Redact secrets in stored logs and arguments

  Requirements: AC-06
  Depends on: T12
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Before anything is written: values of environment variables whose names contain TOKEN,
    SECRET, KEY or PASSWORD, bearer tokens, private key blocks and common API key prefixes
    become `[redacted]`.
  - Log files are mode 0600 and never inside the worktree.

  Verification:
  - A test whose stub adapter prints each kind, and that finds none in the database or the log.

- [ ] T14 — Let adapters report tokens and cost

  Requirements: AC-06
  Depends on: T12
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - With `PL_USAGE_FILE` set, each adapter appends one line of JSON per session, null for what
    the tool does not say. Without it, the adapters run exactly as before.
  - `internal/agents/<tool>` turns the tool's own output into that line; `spl loop` sets the
    variable and joins the lines to the attempts by task and stage.

  Verification:
  - `tests/adapters_test.sh` with stubs that print recorded outputs of each tool, and one without
    usage, which must store NULL and not 0.

- [ ] T15 — Record retries and human interventions

  Requirements: AC-06
  Depends on: T12
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A retry is an attempt of a task and stage after an earlier one that did not end accepted.
  - An intervention is a commit on the feature branch without a trailer between two runs, a
    restart after FAILED, or a cancel.

  Verification:
  - Tests that make a failure, a manual commit and a restart, then count one retry and two
    interventions.

- [ ] T16 — Compute the metrics

  Requirements: AC-07
  Depends on: T15
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Filters by feature, risk, stage and model; every figure comes with its sample size.
  - First-pass rate: tasks accepted at attempt 1 over tasks finished. Median and p95 duration of
    attempts. Cost per accepted task: all attempt costs over accepted tasks, and how many
    attempts had no cost.
  - An expected Red, a stage 2 attempt with red_valid, counts as a success, not as a failed run.

  Verification:
  - Table tests on a seeded database, with ties, a sample of one, and costs partly unknown.

- [ ] T17 — Show the metrics in the TUI with drill-down

  Requirements: AC-02, AC-07
  Depends on: T09, T16
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A metrics screen with the filters, the figures and the list of attempts behind them.
  - Enter on an attempt shows its events, its Red evidence, its log and the diff of its commits.

  Verification:
  - teatest golden files for the screen and one drill-down.

- [ ] T18 — Export metrics to JSON and CSV

  Requirements: AC-07
  Depends on: T16
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl metrics --export json|csv` with the same filters writes the attempts and the figures.
    Unknown is null in JSON and an empty field in CSV.

  Verification:
  - Golden tests of both formats on the seeded database.

- [ ] T19 — Import the history of a feature from Git

  Requirements: AC-05
  Depends on: T15
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl import <feature-dir>` adds attempts for the trailers on the branch that the database
    does not have, with times from the commits and NULL where Git says nothing. A second import
    adds nothing.

  Verification:
  - A test on a fixture run by the fake agent without `spl`, imported twice.
