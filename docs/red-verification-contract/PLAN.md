# Red verification contract

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

The loop takes any failure of the whole check as a valid red. A missing tool, a compilation
error, lint or a flaky test counts as evidence that the new test works. The worst case is a test
that proves nothing: the false failure goes away by itself or with the build, stage 3 turns green,
and nobody notices. The skill test-driven-development names the invalid failures, but only the
session applies that rule.

## Requirements

1. Define what a valid red is, and reject every other failure.
2. Apply it to `T` and `FIX` tasks, also when a run goes on after an interruption.
3. Each project declares how to tell "the tests ran and failed" from "the tests could not run".
4. The core names no language or tool, and never relies only on what a session says.
5. The contract proves how a test failed. If the assertion is the right one stays a question for
   the review.

## Acceptance Criteria

- AC-01: Red is accepted only if the new or changed tests of the task ran and failed.
- AC-02: Red is rejected if the tests did not run: a missing tool, a compilation or import error,
  a broken environment, a timeout, or tests that were skipped or not found.
- AC-03: Red is rejected if only something else failed, such as lint or an unrelated test.
- AC-04: Red is rejected if a new test already passes. The only exception is a test that the
  approved task names, for example one that guards behavior that exists.
- AC-05: The regression test of a `FIX` task meets the same contract on its test commit.
- AC-06: A rejected red stops the loop before stage 3, or before a fix is accepted. The message
  names the task, the stage and the reason.
- AC-07: A new run comes to the same verdict on the same commits.
- AC-08: A person can inspect the evidence for an accepted red after the session.
- AC-09: Valid reds are still accepted in the Go, Python and TypeScript test projects.
- AC-10: If the project has not declared how to report its tests, the loop starts no session and
  says what is missing.

## Business Invariants

- If the reason for a failure cannot be determined, the red is not valid.
- No session can change how its own red is judged.
- Green still needs every gate to pass.
- `Regression test: none — <reason>` stays the only exemption from red, and only for `FIX` tasks.
- Only a person approves an exception.

## Existing Architecture

- `run_task` in `scripts/ralph.sh` accepts stage 2 if a commit changes a test and `checks_pass`
  is false. `main` and `check_last_session` do the same after an interruption.
- `check_fix` switches to the last test commit, where the checks must fail, and back. This way of
  looking at an older commit is reused.
- `scripts/check.sh` runs the command in `Check` without a shell. `read_settings` makes the files
  that it names gate paths.
- `May change` is read from `TASKS.md` as it was before the commit, so that a session cannot give
  itself the permission. `Red exceptions` works the same way.
- `find_session` reads every file `production-line.*` in the Git directory. The evidence needs a
  name that does not match.

## Proposed Design

**The report.** A new required setting, `Test report`, has one command with the same rules as
`Check`. It runs all tests of the project and writes one result for each to a file.

**The verdict.** The loop compares two commits: the parent of the first commit of the task, and
the test commit, which is the last one of stage 2 or the one with the regression test. Red is
valid only if all of this is true:

1. Both reports are valid, and the first one has no `failed` and no `error`.
2. At least one test is `failed` that is new, or that passed before and also fails on the commit
   before the task with only the task's changes under `Test paths` applied. With `Test paths: none`
   only a new test counts.
3. Every new test is `failed`, unless `Red exceptions` names it.
4. No test is `error`.
5. Every earlier test is still there, and none became `skipped`, unless `Red exceptions` names it.
6. Two runs on the test commit give the same results, in any order.

`Check` must still fail on the test commit. That catches a `Check` that does not run the tests.

**Only the tests.** If no new test failed, the loop makes a commit without a branch: the commit
before the task, with the changes of the task under `Test paths`. One report of it shows which
earlier tests fail because of these changes. The evidence has this report too.

**Reuse.** Within one run of the loop, the report of a commit without failures is kept, so the
report at the start also serves the first task.

**The start.** Before the first session the loop makes a report of `HEAD`. It refuses to start if
the report is not valid or a test fails. If the loop goes on after a test commit, it judges that
red instead.

**Evidence.** The loop writes the verdict to `production-line-red/` in the Git directory of the
worktree and prints the path. The file has the two commits, both reports and the reasons, but not
the output of the tests, which may contain secrets. It is not committed. The verdict never reads
it: it always comes from the commits.

**Protection.** The files that `Test report` names become gate paths, like those of `Check`.

## Alternatives Considered

- **Read the output of the check for an expected text.** Nothing new for a project, but a session
  would write the text that judges it, and lint output could match.
- **Exit codes of the test command.** Simpler, but many runners use one code for a failed test and
  for a compilation error, and a code cannot say which test failed.
- **One run on the test commit.** Faster, but a flaky test counts as red. You decided on two runs.
- **Commit the evidence.** It would reach every clone, but needs one more commit for each task. You
  decided on local evidence.

## Affected Components

- New: `scripts/test-report.sh`, `scripts/red.sh`, `templates/test-report.sh`, `tests/report.sh`.
- Scripts: `ralph.sh`, `lib.sh`, `check.sh`, `artifacts.sh`.
- Templates: `PROJECT.md`, `TASKS.md`. Examples: `task.md`, `fix-task.md`.
- Prompts 1, 2, 5 and 6. Skills test-driven-development and project-discovery. `README.md`.
- Tests: `helpers.sh`, the test projects, and the test files of each part above.
- `How to use it/README.md` has the table of loop messages. Only a person changes it. T07 reports
  the exact text.
- The adapters do not change: `PL_ALLOWED_COMMANDS` only gets one more line.

## API and Data Contracts

- **Setting:** `- Test report: <command>`, required, without shell operators or quotes.
- **`$PL_TEST_REPORT`:** the path of the file that the command writes. Its exit code does not
  matter, because failing tests are normal here.
- **Format of the report:** one line for each test, `<result>`, a tab and `<test ID>`. The last
  line is `complete`.
  - `passed`
  - `failed`: the test started and did not pass, also if a declaration without behavior failed
    when it was called.
  - `error`: a test, or a file or package with tests, could not load or start.
  - `skipped`
- **Not valid:** no `complete` at the end, no test, an unknown result, an ID twice, or an ID that
  is empty or has control characters.
- **`scripts/test-report.sh`:** runs the command, and prints the valid report on stdout and the
  output of the tests on stderr. The exit code is 0 if the report is valid, also with failed
  tests, and 1 with a reason if not. Sessions may run it.
- **`scripts/red.sh <before> <after> [<exceptions> [<tests only>]]`:** compares report files and
  changes nothing. Without the report with only the tests, only a new test counts for rule 2.
  The exit code is 0 for a valid red. Otherwise it is 1, with one reason on each line. The file
  with exceptions has one ID on each line.
- **`project_command <setting>` in `scripts/lib.sh`:** prints the words of the command, one on
  each line, or fails with a message. `check.sh` and `test-report.sh` use it.
- **Task field `Red exceptions`:** `none`, or a list with one ID on each line, because an ID can
  have commas. A task without the field has no exceptions.
- **Evidence:** `<Git directory>/production-line-red/<feature>-<task>`. A new verdict replaces the
  old one.
- **New messages of the loop,** after `ralph: FAILED <task> <stage>: `
  - `the test report is not valid: <reason>`
  - `the test report took longer than <limit>`
  - `tests fail before the change: <IDs>`
  - `red is not valid: <reasons>`

## Failure Scenarios

- A tool is missing or the tests do not compile: there is no complete report, or an `error`.
- The process ends in the middle, for example in a panic: `complete` or earlier tests are missing.
- Lint fails and all tests pass: no test is `failed`, so red is not valid.
- One new test fails and another cannot load: the `error` rejects it.
- A flaky test fails once: the two runs differ.
- A test is renamed: its old ID is gone. The task has to name it under `Red exceptions`.
- The loop is interrupted while it looks at an older commit: it goes back to the branch, as in
  `check_fix` today.
- The command changes tracked files or never ends: the loop stops, as it does for `Check`.
- A person adds other tests between the commits of a task: red is rejected, and a person has to
  start the task again.

## Test Strategy

- `tests/test_report_test.sh`: the command, the format and each kind of invalid report.
- `tests/red_test.sh`: every rule of the verdict, with report files only.
- `tests/artifacts_test.sh`, `tests/settings_test.sh`, `tests/text_test.sh`: the setting, the field
  and the texts.
- `tests/loop_red_test.sh`: the loop with the stub, for `T` and `FIX` tasks, and after an
  interruption at each point.
- `tests/stacks_test.sh`: valid and false reds with the real runners of Go, Python and TypeScript.

## Risks

- **Time:** up to three more runs of the tests for each task, and one at the start.
- **Dynamic languages:** a wrong name inside a test can count as `failed`. The review has to find
  it.
- **Changed tests:** one that still passes is not noticed, because its ID is not new.
- **A changed test that needs a new declaration** is an `error` with only the tests, so it does not
  count. Such a task needs a new test too.
- **A wrong report script** gives a wrong verdict. It is a gate path, and a person approves it.
- **`Test paths: none`:** the red of `T` tasks is judged. For `FIX` tasks the warning of today
  stays, because nothing tells the test from the fix.

## Migration and Rollback

- Every project adds a report script and the setting, and a person approves `PROJECT.md` again.
  Until then the loop refuses to start.
- Existing `TASKS.md` files stay valid.
- To go back, revert the commits. The setting and the evidence do no harm to the old loop.

## Out of Scope

- Judging if an assertion is the right one.
- Ready-made reports for each test runner. The template has only the format.
- The order in which `Check` runs its gates.

## Definition of Done

- Every acceptance criterion has a test that was seen failing and then passing.
- `.production-line/check.sh` passes.
- The three test projects complete, and each one rejects a false red with its real runner.
- The text for `How to use it/README.md` was given to the person.
