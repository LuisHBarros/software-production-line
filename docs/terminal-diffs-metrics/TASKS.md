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

- [x] T12 — Run ralph.sh and record what it does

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

- [x] T13 — Redact secrets in stored logs and arguments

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

- [x] T20 — Bring the database to the schema of the plan

  Requirements: AC-05, AC-06
  Depends on: T12
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Migration 2 brings a database of migration 1 to the schema of the plan and keeps its runs,
    attempts, events and verdicts. It is the only new migration of T14 to T20.
  - The Go types follow: a cost in billionths of a dollar with its source, the run kind `import`, an
    adapter that only an import may leave out, and interventions, which are added once for each
    feature, kind and ref.
  - The database refuses a second attempt with the same feature, task, stage and number.
    `StartAttempt` still gives the next free number.

  Verification:
  - A test that migrates a database with rows of each table and compares them, and one where two
    programs migrate at the same time.
  - Tests that a repeated number, a cost without a source and a loop without an adapter are errors,
    that a cost of 0 and an unknown cost read back as they were written, and that an intervention
    added twice is there once.

- [x] T14 — Let adapters report tokens and cost

  Requirements: AC-06
  Depends on: T20
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - With `PL_USAGE_FILE` set, each adapter appends one line of JSON per session, null for what
    the tool does not say. Without it, the adapters run exactly as before.
  - `internal/agents/<tool>` turns the tool's own output into that line; `spl loop` sets the
    variable and joins the lines to the attempts by task and stage.
  - Each cost has the source that the plan defines. A price that the tool works out itself is
    `estimated`. No price table is added in this phase.
  - A cost of 0 from a session that crashed is unknown.

  Verification:
  - `tests/adapters_test.sh` with stubs that print recorded outputs of each tool, and one without
    usage, which must store NULL and not 0.
  - Tests of the decimals that a tool can print, with an exponent, with more than nine places and
    with a known zero.

- [x] T15 — Record retries and human interventions

  Requirements: AC-06
  Depends on: T20
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A retry is an attempt of a task and stage after an earlier one that did not end accepted.
  - An inferred intervention is a commit on the feature branch without a trailer between two runs, a
    restart after FAILED, or a cancel. For a restart and a cancel the evidence also says if spl ran in
    a terminal.
  - An explicit one is a decision: a commit without a trailer that sets a status or a finding to
    APPROVED, REJECTED or DEFERRED. The evidence names the file, the line and the value. That commit is
    not also a manual commit.
  - Reading the same runs and commits again adds nothing.

  Verification:
  - Tests that make a failure, a manual commit and a restart, then count one retry and two inferred
    interventions.
  - Tests of a restart without a terminal, of an explicit approval, of a session that sets such a
    value, which is no decision, and of reading everything twice.

- [x] T16 — Compute the metrics

  Requirements: AC-07
  Depends on: T15
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Filters by feature, risk, stage and model; every figure comes with its sample size.
  - First-pass rate: tasks accepted at attempt 1 over tasks finished. Median and p95 duration of
    attempts. Cost per accepted task: all attempt costs over accepted tasks, and how many
    attempts had no cost. With one or more of those, the figure is marked as partial.
  - A task that only an import shows is left out of the first-pass rate, and one that an import shows
    in part counts there as not passed. The cost per task leaves both out, and is partial if an import
    shows a task that is not finished. Each figure has its own sample size and says how many tasks are
    left out.
  - Costs are added in billionths of a dollar. The figures say how much was reported and how much
    estimated. If no attempt has a cost, the figure is unknown and not 0.
  - Explicit decisions and inferred interventions are two figures, never one sum.
  - An expected Red, a stage 2 attempt with red_valid, counts as a success, not as a failed run.

  Verification:
  - Table tests on a seeded database, with ties, a sample of one, costs partly unknown, and
    thousands of small costs whose total has to be exact.

- [x] T17 — Show the metrics in the TUI with drill-down

  Requirements: AC-02, AC-07
  Depends on: T09, T16
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A metrics screen with the filters, the figures and the list of attempts behind them. It marks
    partial and estimated costs, and shows explicit decisions apart from inferred interventions, with
    their evidence.
  - Enter on an attempt shows its events, its Red evidence, its log and the diff of its commits.

  Verification:
  - teatest golden files for the screen and one drill-down.

- [x] T18 — Export metrics to JSON and CSV

  Requirements: AC-07
  Depends on: T16
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl metrics --export json|csv` with the same filters writes the attempts and the figures.
    Unknown is null in JSON and an empty field in CSV.
  - Costs are exact dollars, with up to nine decimals, and have their source. The interventions have
    their source and evidence. A partial total says so.

  Verification:
  - Golden tests of both formats on the seeded database.
  - A test that the figures of the exports, rounded as on the screen, are those of the screen.
  - A test that a run whose adapter prints a made-up secret and fails leaves nothing of it in either
    format.

- [x] T19 — Import the history of a feature from Git

  Requirements: AC-05
  Depends on: T15
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl import <feature-dir>` adds attempts for the trailers on the branch that the database
    does not have, with times from the commits and NULL where Git says nothing. A second import
    adds nothing.
  - The run has the kind `import` and no adapter, because Git does not know it. An imported attempt
    gets the next free number of its feature, task and stage.
  - It also adds the decisions of T15 that the database does not have, also if there is no session to
    add. Each is there once, whether an import or a run finds it first.

  Verification:
  - A test on a fixture run by the fake agent without `spl`, imported twice.
  - Tests of a decision after the last run, before and after another run, and after a rebase.

## Review fixes

<!-- FIX-001, FIX-002 and FIX-003 do not depend on each other. FIX-004 needs FIX-002 and FIX-003. FIX-005
     comes after FIX-002, because both change metricsview.go. FIX-006 is the last one, because it
     describes what the others change. -->

- [x] FIX-001 — Read the status again on the home screen

  Finding: R-001
  Severity: P2
  Risk: Medium
  Complexity: Medium
  Affected files: `spl/internal/tui/tui.go`, `spl/internal/tui/keys.go`, `spl/internal/tui/tui_test.go`, `spl/internal/tui/testdata/`
  May change: none
  Red exceptions: none

  Root cause:
  Only `Init` and the choice of a feature call `model.read` (`spl/internal/tui/tui.go`). `pressCover` sets
  `comparing`, `reviewing` or `measuring` back to false when a person leaves a screen, and never asks for
  the status. No key does either, so after an error only a new start of spl helps.

  Expected behavior:
  The home screen reads the status again when a person comes back to it from the findings, the metrics or
  a diff, and when a person presses `r` there. That works after an error too.

  Proposed correction:
  Call `read` in both places, with what the last call asked for: the empty name still follows the branch,
  and a chosen feature stays chosen. The way back to the list of features reads that again too. Give each
  request a number, as the findings and the metrics do, and ignore the answer to an earlier one. Keep the
  old status on the screen until the new one is there. The help names `r`. The footer names it only from
  the width where the home screen has room, because at 60 columns it is full.
  New dependencies: none.

  Acceptance criteria:
  - A decision that changed while the findings were open shows after Esc, and one that changed on the home
    screen shows after `r`.
  - After an error, `r` shows the status once the cause is gone.
  - An answer that comes while another screen is over the home screen neither closes nor changes that one,
    also if it is an error. An answer to an earlier request changes nothing.
  - The place in the list of features and the scrolled lines stay if they still exist.
  - At 60x20 and 120x40 the footer fits.

  Regression test:
  In `spl/internal/tui/tui_test.go`, set a decision in `REVIEW.md` to `PENDING` while the findings are
  open. After Esc the home screen says `decide`, and not the old next action. A second test does the same on
  the home screen with `r`, and a third one with an error that is corrected in between. Before the fix all
  three still show what was read first.

- [x] FIX-002 — Print the figures with spl metrics

  Finding: R-002
  Severity: P2
  Risk: Low
  Complexity: Medium
  Affected files: `spl/cmd/spl/metrics.go`, `spl/cmd/spl/main.go`, `spl/internal/app/`, `spl/internal/tui/metricsview.go`, `spl/cmd/spl/metrics_test.go`, `spl/cmd/spl/testdata/`
  May change: none
  Red exceptions: none

  Root cause:
  `metrics` in `spl/cmd/spl/metrics.go` treats a missing `--export` as a usage error. The text of the
  figures is only in `spl/internal/tui/metricsview.go`, which the command line does not use.

  Expected behavior:
  `spl metrics`, with or without filters, prints the figures of the metrics screen as text in 80 columns
  and ends with 0. `--export` works as before.

  Proposed correction:
  Move the names and texts of the figures, without colors, from `figures` in `metricsview.go` to
  `internal/app`, and use them in the screen and in the command. So the two cannot differ. Print only the
  figures, not the lists of attempts and decisions, which the app and the exports have. The usage text shows
  `--export` as optional.
  New dependencies: none.

  Acceptance criteria:
  - The text has every figure of the screen, with its sample size, its marks such as partial, and the
    tasks that are left out.
  - The golden files of the metrics screen do not change.
  - A wrong option, an option that is there twice and another format are still usage errors with exit
    code 2.
  - A database that cannot be read is still an error with exit code 1.

  Regression test:
  A golden test of `spl metrics` in `spl/cmd/spl/metrics_test.go`, without a filter and with one, on a
  project with imported, partial and estimated figures. It also compares each figure with the one of
  `app.ReadMetrics`. Before the fix the command prints the usage text and ends with 2.

- [x] FIX-003 — Print no control character from a file on the command line

  Finding: R-006
  Severity: P3
  Risk: Low
  Complexity: Low
  Affected files: `spl/cmd/spl/main.go`, `spl/cmd/spl/loop.go`, `spl/cmd/spl/status.go`, `spl/internal/app/text.go`, `spl/cmd/spl/main_test.go`
  May change: none
  Red exceptions: none

  Root cause:
  Four places in `spl/cmd/spl` print a text from outside without `app.Visible`: `failed`, the warning of
  `loop`, the directory in `version`, and `spl status --json`. The encoder of the last one escapes ESC, but
  not the control characters from U+007F to U+009F or those that turn the order of a text. The review names
  the first two. The other two have the same cause.

  Expected behavior:
  No output of `spl` itself has a character that a terminal obeys, but the line breaks between its lines.

  Proposed correction:
  Print errors and warnings through one function, which sends each line through `app.Visible`. The directory
  goes through it too. Escape what is left in the JSON of the status as the export of the metrics does, so
  that a program still reads the same text. What the loop, an agent or an adapter prints passes through as
  it is.
  New dependencies: none.

  Acceptance criteria:
  - An error with several lines keeps them.
  - A program that reads the JSON of the status gets the same texts as before.
  - `spl loop` still prints exactly what `ralph.sh` prints.

  Regression test:
  One test with these cases: ESC in the reviewed commit of `REVIEW.md` with `spl diff reviewed head`, ESC in
  `Base branch` with `spl status`, and a branch name with U+009B and U+202E with `spl status --json`. No
  output has such a character, and the JSON still gives the name of the branch. Before the fix each case has
  one.

- [x] FIX-004 — Warn about a filter value that nothing has

  Finding: R-005
  Severity: P3
  Risk: Low
  Complexity: Low
  Affected files: `spl/cmd/spl/metrics.go`, `spl/internal/app/metrics.go`, `spl/cmd/spl/metrics_test.go`
  May change: none
  Red exceptions: none

  Root cause:
  `metrics.Read` applies a filter without a look at `Choices`, which has the values that there are.
  `spl metrics` does not compare them either, so a wrong value and a feature without history look the same.

  Expected behavior:
  A value of `--feature`, `--risk`, `--stage` or `--model` that no attempt or intervention has gets a
  warning on stderr, with the values that there are. stdout and the exit code stay as they are, because a
  feature can be new.

  Proposed correction:
  Compare each filter with `Choices` after reading, in `internal/app`, and print one line for each wrong
  value with the function of FIX-003. Hide secrets in it as in the exports, because old rows can have some.
  This also needs FIX-002, whose text gets the same warning.
  New dependencies: none.

  Acceptance criteria:
  - The warning comes with the text, JSON and CSV, and stdout has only those.
  - Without any attempt it says so instead of an empty list.
  - Values that exist but never together give no warning.
  - An empty value, which stands for unknown, is shown as such in the list.

  Regression test:
  One test in `spl/cmd/spl/metrics_test.go` that gives each of the four filters a wrong value, such as
  `--feature tips`, `--stage test` and `--risk low`, and expects the warning with the right values. In the
  same test a right value of each gives none. Before the fix stderr is empty every time.

- [x] FIX-005 — Mark the attempts of an import

  Finding: R-004
  Severity: P3
  Risk: Low
  Complexity: Medium
  Affected files: `spl/internal/tui/metricsview.go`, `spl/internal/tui/metrics.go`, `spl/internal/tui/attempt.go`, `spl/internal/metrics/export.go`, `spl/internal/metrics/testdata/`, `spl/internal/tui/testdata/`, and their tests
  May change: none
  Red exceptions: none

  Root cause:
  `metrics.Attempt` has `Imported` since pull request 42, but `attemptRow`, `addAbout` and
  `exportedAttempt` do not use it. The list turns the order of the database around, and an import adds
  older sessions after newer ones.

  Expected behavior:
  An imported attempt says so in the list, on its own screen and in both exports. The list has the attempt
  that started last at the top.

  Proposed correction:
  Show the word `imported` where it is not cut off at 60 columns. Add the field `imported`, true or false, to
  each attempt after `retry` in both exports, so the CSV stays one table. Sort the list of the screen by the
  start, and attempts with the same start by their ID. The exports keep the order of the database, and no
  other field changes.
  New dependencies: none.

  Acceptance criteria:
  - From the field alone, a person can tell which finished tasks the figures leave out.
  - Enter still opens the chosen attempt after the list is sorted.
  - An attempt that spl recorded looks as before.

  Regression test:
  A test of the metrics screen, with a golden file at 60x20 and 120x40, that has an imported attempt which
  is older than a recorded one but was added later. It stands below, and both its line and its screen say
  that it is imported. The golden files of the exports have the field. Before the fix the imported attempt
  is at the top, and nothing marks it.

- [x] FIX-006 — Describe spl in the README and in its help

  Finding: R-003
  Severity: P2
  Risk: Low
  Complexity: Low
  Affected files: `README.md`, `spl/cmd/spl/main.go`, `spl/cmd/spl/main_test.go`
  May change: none
  Red exceptions: none

  Root cause:
  No task of the plan had a text about `spl` for a person, and pull request 42 changed what `spl import` does
  without its line in `usage`.

  Expected behavior:
  Who reads `README.md` can build `spl`, knows what each command and screen does, and does not lose the
  history of a branch.

  Proposed correction:
  Add a section on `spl` to `README.md`, and `spl/` to the tree under Architecture. It says that spl is
  optional and that only it needs Go, how to build it, what each command does, what `SPL_FRAMEWORK_DIR` is
  for, where the database and the logs are, that only `spl loop` records what a session took and cost, and
  that `spl import` has to come before the merge. Installation names the section, so that "There is nothing
  to build" stays true for the framework. The usage text says that `spl import` adds decisions too. This is
  the last fix, because it describes the others.
  New dependencies: none.

  Acceptance criteria:
  - Each command in the README was run as it stands there, from a new clone.
  - The README names the limits that a person can run into: Linux only, as far as it was tried, and what an
    import cannot know.
  - `tests/text_test.sh` passes.

  Regression test:
  A test in `spl/cmd/spl/main_test.go` that takes each command from the usage text and looks for it in the
  section of `README.md`, and that expects the word decisions in the line of `spl import`. Before the fix the
  section is missing.

- [ ] FIX-007 — Print no control character in the last messages of spl

  Finding: R-006
  Severity: P3
  Risk: Low
  Complexity: Low
  Affected files: `spl/internal/agents/session.go`, `spl/cmd/spl/diff.go`, `spl/internal/app/text.go`, `spl/internal/app/diff.go`, `spl/internal/visible/`, `spl/internal/agents/session_test.go`, `spl/cmd/spl/main_test.go`
  May change: none
  Red exceptions: none

  Root cause:
  `Run` and `run` in `spl/internal/agents/session.go` print two messages of `spl` themselves: that the tokens
  and the cost of a session are unknown, and that the agent cannot start. Both quote an error with a path as it
  is. `internal/agents` cannot use `app.Visible`, because `internal/app` imports it. FIX-003 looked for such
  places only in `spl/cmd/spl`, and missed one there: `diff` prints the label of a point raw when nothing
  differs, and for a commit that a person names, the label is that name. Git allows U+009B and U+202E in the
  name of a branch.

  Expected behavior:
  No output of `spl` itself has a character that a terminal obeys, but the line breaks between its lines. This
  is what FIX-003 expects too.

  Proposed correction:
  Move what is behind `app.Visible` and `app.VisibleLines` to a small package of its own,
  `spl/internal/visible`, which imports nothing of `spl`. `internal/app` keeps both names and calls it, so
  their callers do not change. `internal/agents` prints its two messages through one function that uses it as
  `say` in `spl/cmd/spl/main.go` does. `diff` sends the two labels through `app.Visible`. What the loop, an
  agent or an adapter prints passes through as it is.
  New dependencies: none.

  Acceptance criteria:
  - The two messages of a session have the same words as before.
  - `spl loop` still prints exactly what `ralph.sh` prints, and `spl usage` what the agent prints.
  - In a clone with a submodule whose name in `.gitmodules` has ESC, the warning has none.
  - No other place in `spl/` prints a text from outside raw. All of them were read for this task.

  Regression test:
  In `spl/internal/agents/session_test.go`, a session in a directory with ESC and U+202E in its name, once with
  a directory in place of the usage file and once with an agent that is not there. In
  `spl/cmd/spl/main_test.go`, `spl loop` with the real adapter in a project with ESC in its path, whose agent
  puts a directory in place of the usage file, and `spl diff` with a branch that has U+009B and U+202E in its
  name and does not differ from HEAD. No message of `spl` has such a character. Before the fix each one has.
