# Tasks — red-verification-contract

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is. -->

Do not run the loop from this checkout: these tasks change the scripts that it calls. Use the
framework from a worktree of `f6a13a6`. That old loop accepts every failing check as red, so read
the test commits yourself.

## Implementation

- [x] T01 — Run the tests of the project and validate their report

  Requirements: AC-01, AC-02
  Depends on: none
  Risk: Medium
  May change: none

  Expected behavior:
  - `scripts/test-report.sh` runs the command in `Test report`, and prints the report if it is
    valid, also with failed tests.
  - It fails with the reason for each kind of invalid report in `PLAN.md`, and if the command is
    missing, not found or not executable.
  - `check.sh` and `test-report.sh` share the rules for commands in `lib.sh`. The messages of
    `check.sh` do not change.
  - `templates/test-report.sh` fails until a project fills it in.
  - `tests/report.sh` reports the tests of this repository. It belongs to the test commit, because
    it is under `Test paths`.

  Verification:
  - `tests/test_report_test.sh`: a valid report, one with failures, and each invalid one.
  - `tests/check_test.sh` passes without changes.
  - The variable `PL_TEST_REPORT` of an outer run does not reach the tests inside it.

- [x] T02 — Decide if red is valid from two reports

  Requirements: AC-01, AC-02, AC-03, AC-04
  Depends on: T01
  Risk: High
  May change: none

  Expected behavior:
  - `scripts/red.sh` applies rules 1 to 5 of the verdict in `PLAN.md`.
  - It names every reason, with the ID of the test.

  Verification:
  - `tests/red_test.sh`: one valid and one invalid case for each rule, with and without
    exceptions.
  - IDs with spaces, commas and characters of regular expressions.

- [x] T03 — Let a task name the exceptions from red

  Requirements: AC-04
  Depends on: none
  Risk: Low
  May change: none

  Expected behavior:
  - Both kinds of task in `templates/TASKS.md`, and both task examples, have `Red exceptions`.
  - `artifacts.sh` rejects a placeholder in the field, and accepts a task without the field.
  - Prompts 1 and 5 say when to fill it in, and that the person approves it with the task.

  Verification:
  - `tests/artifacts_test.sh`: `none`, a list, no field, and a placeholder.
  - `tests/text_test.sh`: the template, the examples and the prompts.

- [x] T04 — Refuse to start without a valid test report

  Requirements: AC-10
  Depends on: T01
  Risk: Medium
  May change: none

  Expected behavior:
  - `Test report` is a required setting in `artifacts.sh`, the project template, the skill
    project-discovery and the table in `README.md`.
  - The loop starts no session if the setting is missing, the first report is not valid, or a test
    fails in it. It says which.
  - The files that the command names are gate paths.
  - `Check timeout` also limits the report.

  Verification:
  - `tests/loop_start_test.sh`: each reason to refuse, without any session.
  - `tests/loop_protected_test.sh`: a session that changes the report script is stopped.
  - The stub and the three test projects get a report. Their tests pass.

- [x] T05 — Judge the red of T tasks

  Requirements: AC-01, AC-02, AC-03, AC-04, AC-06, AC-07, AC-08, AC-09
  Depends on: T02, T03, T04
  Risk: High
  May change: none

  Expected behavior:
  - Stage 3 starts only after a valid red with two equal runs, and a failing `Check`.
  - After an interruption, the verdict comes from the commits and is the same.
  - `Red exceptions` is read as it was before the commits of the session.
  - IDs in `Red exceptions` are compared exactly as written, with backticks and repeated spaces.
  - The evidence is in the Git directory, for accepted and rejected reds, without the output of
    the tests. The working tree stays clean.
  - Sessions may run `scripts/test-report.sh`.

  Verification:
  - `tests/loop_red_test.sh`: each reason to reject, a flaky test, a timeout, and an interruption
    before and after the verdict.
  - `tests/stacks_test.sh`: in Go, Python and TypeScript, a test that does not load, one that is
    skipped and one that already passes are rejected. A valid red is accepted.

- [x] T06 — Judge the red of FIX tasks

  Requirements: AC-05, AC-06, AC-07, AC-08, AC-09
  Depends on: T05
  Risk: High
  May change: none

  Expected behavior:
  - The last commit with a regression test meets the same contract as stage 2.
  - A task with `Regression test: none — <reason>` is not judged.
  - With `Test paths: none` the warning of today stays.
  - After the verdict the loop is back on its branch, also after an error or Ctrl-C.

  Verification:
  - `tests/loop_red_test.sh`: a valid and a rejected regression test, no regression test, no test
    paths, and an interruption during the verdict.
  - `tests/stacks_test.sh`: the fix in all three projects is accepted.

- [x] T08 — Keep a rejected red rejected

  Requirements: AC-05, AC-06, AC-07
  Depends on: T05, T06
  Risk: Medium
  May change: none

  Expected behavior:
  - Red is not valid if a commit of a stage 2 session does not have the trailer of that stage. The
    reason names the commit. Today the loop only warns, and a later run does not judge that commit.
  - A commit of a person on top does not make this red valid. It stays rejected until the commit
    without the trailer is reverted or removed.
  - The same holds for a fix whose red was rejected for any reason. Today a commit on top accepts it,
    because its box is ticked. It stays rejected until the commits of the task are reverted or
    removed. Then the task starts again.
  - For other failures the rule stays: a commit on top means that the person has seen it.
  - A commit of a person on top of an accepted red is still allowed, without a trailer too.
  - Without its state file the loop cannot tell the commits of a session from those of a person. That
    limit stays.

  Verification:
  - `tests/loop_red_test.sh`: a session with a valid test commit and then one without a trailer that
    adds a passing test. It is rejected in the first run, in the next one and after a commit on top.
    After a revert of both commits the task starts again.
  - The same file: a fix with a rejected red, then an unrelated commit on top. The next run rejects it
    again and does not start the next task. After a revert of the fix the task starts again.

- [ ] T07 — Explain the contract to sessions and people

  Requirements: AC-02, AC-04, AC-08, AC-10
  Depends on: T06, T08
  Risk: Low
  May change: none

  Expected behavior:
  - Prompts 2 and 6 and the skill test-driven-development tell a session to run the report before
    it commits, and to stop if a new test passes and the task does not name it.
  - The skill project-discovery says how to write and try a report script from
    `templates/test-report.sh`, and what would stop the loop.
  - `README.md` explains the verdict, the format of the report, the evidence and the migration.
  - The report of the session has the exact text for `How to use it/README.md`, which it does not
    change. It includes the message `the test report changes tracked files: <files>`, which is not in
    `PLAN.md`.
  - `tests/fixtures/architecture` has a `Test report` that works, and passes the artifact check. It
    belongs to the test commit, because it is under `Test paths`.
  - `README.md` also says: after a correction of the report script, a task with a rejected red starts
    again. An ID in `Red exceptions` has no backticks around it, because they count as a part of it.
    Without its state file the loop does not judge commits of a session that have no trailer.
  - Where `README.md` says that a commit on top accepts a failure, it names the exception: a rejected
    red stays, for `T` and `FIX` tasks.

  Verification:
  - `tests/text_test.sh`: the links and the names of the setting, the script and the field.
  - `tests/text_test.sh`: the artifact check and the report of `tests/fixtures/architecture`.
