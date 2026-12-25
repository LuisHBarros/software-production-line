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

- [x] T07 — Explain the contract to sessions and people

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

## Review fixes

R-001 and R-006 have no task here. R-001 needs a change of rule 2 of the verdict in `PLAN.md` first.
R-006 needs `tests/helpers.sh` under `Gate paths` in `PROJECT.md`, which only a person approves.

- [x] FIX-001 — Judge the same commits of stage 2 in every run after a kill

  Finding: R-002
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  After a kill, `red_reasons` in `scripts/ralph.sh` skips the check of the trailers because of
  `unsure`, but all commits up to `HEAD` are judged. After an accepted red the state is gone, and
  `find_attempt` finds only the commits with a trailer. So the two runs judge different commits.

  Expected behavior:
  Every run judges the same commits. If a commit without the trailer of stage 2 can have an effect on
  the verdict, the loop stops, names it and starts no build.

  Proposed correction:
  Check the trailers also after a kill. Before that, only after a kill, leave out the commits on top
  that have no trailer and change nothing under `Test paths`, if a commit with the trailer is below
  them. They count as commits of a person. With `Test paths: none` leave out none. `README.md` says
  that after a kill a commit on top that changes a test makes red not valid.

  Acceptance criteria:
  - Both runs after the kill have the same last line.
  - A note of a person on top of a killed stage 2 is still accepted: `test_after_a_commit_of_a_person`
    in `tests/loop_resume_test.sh` passes without changes.
  - A commit of a person on top of an accepted red is still accepted.

  Regression test:
  In `tests/loop_red_test.sh`: stage 2 commits `useless_test` with the trailer, then `write_test`
  without one, and the loop is killed. The build would exit with 3. Run the loop twice. Both runs
  name the second commit, and there is no build session.

- [x] FIX-002 — Judge a rejected fix by the task and the test paths that it started with

  Finding: R-003
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `judge_red_below` calls `check_fix`, where `needs_red` reads `Regression test` from the `TASKS.md`
  of today and `Test paths` from the `PROJECT.md` of today. If one of them now exempts the task,
  `check_fix` returns early, and `accept_session` deletes the only record of the rejection.

  Expected behavior:
  A rejected red stays until the commits of the task are reverted or removed, whatever a later commit
  changes in `TASKS.md` or `PROJECT.md`.

  Proposed correction:
  In `judge_red_below`, read `Regression test` and `Test paths` as they were in the parent of the
  first commit of the task, as `Red exceptions` is read today. Use these test paths for the whole
  verdict, also for `require_a_test`, and only there. If they cannot be read, the red stays rejected.

  Acceptance criteria:
  - After a revert of the commits of the task, the settings of today count and the task starts again.
  - A fix that was exempt when it started is not judged because of a later edit.

  Regression test:
  In `tests/loop_red_test.sh`: `fix_project FIX-001 T02` with `extra_fix` is rejected. Then commit only
  `Test paths: none`, and in a second project only `Regression test: none — covered elsewhere`. In
  both, the last line is the same as before and T02 has no session. After a revert of the commits of
  the fix, the task starts again.

- [x] FIX-003 — Remember the end of a session before the loop leaves the branch

  Finding: R-004
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  `keep_failure` takes `HEAD` as the last commit of the session. If `back_to_branch` failed before,
  because the report changed a file that differs on the branch, `HEAD` is still the test commit. The
  box is open there, so `judge_red_below` does not judge the fix.

  Expected behavior:
  The state has the last commit of the session and its branch, also if the loop cannot go back. If the
  report or the check changed tracked files, the loop keeps these changes, goes back to the branch and
  says where they are.

  Proposed correction:
  Write down the commit and the branch before `go_to` leaves the branch, and use them in
  `keep_failure`. If tracked files have changes when the loop goes back, put only these in a Git stash
  and name it in a warning. They come from the command, because the loop leaves the branch only
  without changes. Never remove a file that Git does not track: if one blocks the way back, the
  warning of today stays. `README.md` names the stash.

  Acceptance criteria:
  - The stash has the exact change, and no file that Git does not track.
  - If a new file blocks the way back, the state still has the commit of the fix.
  - The report of the session has the exact text of the new warning for `How to use it/README.md`,
    which it does not change.

  Regression test:
  In `tests/loop_red_test.sh`: `fix_project FIX-001 T02` with `extra_fix`, and a report that adds a line
  to `TASKS.md` on the test commit. The loop is back on its branch without changes, the state has the
  commit of the fix, and the stash has the line. After a note on top and with a working report, the fix
  is rejected because of `tests/extra`, and T02 has no session. The same with a report that creates
  `src/FIX-001`, after the person removed that file and went back to the branch.

- [x] FIX-009 — Make no stash that removes a file that Git does not track

  Finding: R-004
  Severity: P1
  Risk: High
  Complexity: Low
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  `stash_changes` in `scripts/ralph.sh`, added by FIX-003, stashes every change to a tracked file. If
  a directory now stands where the file was, or a file where its directory was, `git stash push`
  removes what stands there. An untracked or ignored file there is then in no stash and nowhere else.

  Expected behavior:
  The loop never removes a file that Git does not track. In these cases it makes no stash, stays on
  the older commit, keeps the files as they are and says so. The state still has the last commit of
  the session.

  Proposed correction:
  Before the stash, check every tracked path. If it is now a directory, or a directory on its way is
  now a file or a symbolic link, make no stash and do not go back to the branch. Use the two warnings
  that exist: `cannot stash the changes to tracked files` and `HEAD is still on an older commit`.
  `README.md` names this case.

  Acceptance criteria:
  - A directory in place of a tracked file keeps its untracked file, also if that file is ignored.
  - A file in place of a tracked directory stays.
  - In these cases the loop prints both warnings, makes no stash and stays on the older commit.
  - The tests of FIX-003 pass without changes.

  Regression test:
  In `tests/loop_red_test.sh`, with `fix_project`: the check or the report does each of these on the
  test commit: replace `gates.conf` with a directory that has a new file, the same with an ignored
  file, and replace a tracked directory with a file. Afterwards the new file has its content, there is
  no stash, and the state has the commit of the fix.

- [x] FIX-004 — Protect the file behind a link in Check and Test report

  Finding: R-005
  Severity: P1
  Risk: Medium
  Complexity: Low
  Affected files: scripts/ralph.sh, tests/loop_protected_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `read_settings` makes only the path in the command a gate. If it is a symbolic link, Git sees a
  change of its target as a change of another file. `Check` has the same defect.

  Expected behavior:
  No session can change the link or a file of the project that it leads to, unless `May change` names
  that file.

  Proposed correction:
  Follow the link in `read_settings`, also over several links. Every path on the way that is in the
  project must be committed and becomes a gate. A target outside the project stays as it is today.

  Acceptance criteria:
  - A target in the project that is not committed stops the loop before the first session.
  - `May change` still allows a change of the target.

  Regression test:
  In `tests/loop_protected_test.sh`: `Test report: ./report-link`, a committed link to a committed
  script. Stage 2 changes only the script and a test. The loop fails with `changed protected files`
  and the path of the script, before a verdict. The same for `Check`, with a change in the build, and
  for a link to a link.

- [x] FIX-005 — Report a Bash test without its command as an error

  Finding: R-007
  Severity: P1
  Risk: Medium
  Complexity: Low
  Affected files: tests/helpers.sh, tests/test_report_test.sh
  May change: tests/helpers.sh
  Red exceptions: none

  Root cause:
  `run_tests` in `tests/helpers.sh` writes `failed` for every exit code except 0. The shell uses 127 for
  a command that it does not find, and 126 for one that it cannot execute.

  Expected behavior:
  A test that ends with 126 or 127 is `error` in the report. It still counts as failed in the output and
  in the exit code of `run_tests`.

  Proposed correction:
  Write `error` for these two codes. A test that calls a script or function that does not exist yet is
  then an error too: its session has to add a declaration first, or catch the exit code with `run`.
  `May change` names the file in case it is a gate by then because of R-006.

  Acceptance criteria:
  - A new test in `tests/test_report_test.sh` runs copies of the scripts, as
    `test_reports_the_tests_of_this_repository` does. A missing command and a file that is not
    executable are `error`, and a false assertion is `failed`.
  - `scripts/red.sh` rejects that report and names both errors.
  - The report of the session shows that the new test fails with the old `tests/helpers.sh`, and passes
    with the new one.

  Regression test:
  none — the correction is under `Test paths` too, so the loop cannot tell the test commit from the fix.
  The acceptance criteria name the test and how to see it fail.

- [x] FIX-006 — Keep the spaces of an ID in Red exceptions

  Finding: R-010
  Severity: P2
  Risk: Low
  Complexity: Low
  Affected files: scripts/lib.sh, tests/loop_red_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `red_exceptions` in `scripts/lib.sh` removes all spaces after the list marker and at the end of the
  line. In a report they are a part of the ID.

  Expected behavior:
  An exception allows only the test with exactly the same ID.

  Proposed correction:
  Remove only the indentation, the list marker and one space after it. For an ID on the line of the
  field, remove only one space after the colon. `none` counts also with spaces around it.

  Acceptance criteria:
  - `none`, an empty field and the exceptions in the existing tests work as before.

  Regression test:
  In `tests/loop_red_test.sh`: with an exception for `tests/extra` and two spaces after it, the loop
  rejects `tests/extra` and accepts the ID with the two spaces. The same with two more spaces before
  the ID.

- [x] FIX-007 — Report a failed setup of a Python test as an error

  Finding: R-008
  Severity: P2
  Risk: Low
  Complexity: Low
  Affected files: tests/fixtures/python/project/scripts/report_tests.py, tests/stacks_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  The runner calls `startTest` before `setUp`. So an ID in `results` does not prove that the test itself
  started, but `addError` in `report_tests.py` takes it for that. `addFailure` does not ask at all.

  Expected behavior:
  A test whose `setUp` raises anything, also an `AssertionError`, is `error`. An exception in the test
  itself or in `tearDown` stays `failed`.

  Proposed correction:
  In `addError` and `addFailure`, write `error` if the traceback goes through the `setUp` of the test.

  Acceptance criteria:
  - A new test in `tests/stacks_test.sh` adds a case whose `setUp` raises `FileNotFoundError`. The loop
    rejects red, names the case as an error and starts no build.
  - The report of the session shows that the new test fails with the old `report_tests.py`, and passes
    with the new one.
  - The Python project still completes.

  Regression test:
  none — the correction is under `Test paths` too, so the loop cannot tell the test commit from the fix.
  The acceptance criteria name the test and how to see it fail.

- [x] FIX-008 — Report every TypeScript test inside a suite

  Finding: R-009
  Severity: P2
  Risk: Medium
  Complexity: Medium
  Affected files: tests/fixtures/typescript/project/.production-line/test-report.mjs,
  tests/stacks_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `test-report.mjs` ignores every result with `nesting` above 0, and gives the suite the result of all
  its tests. One failure hides the tests that passed or were skipped.

  Expected behavior:
  Each test has its own line, and its ID has the names of the suites around it. The IDs of tests outside
  a suite do not change.

  Proposed correction:
  Keep the names of the open suites and tests by `nesting`, from `test:start`, and report every result
  except those of suites. A test that was cancelled because of its suite did not run, so it is `error`.
  A suite that failed without a failed test in it is `error` too.

  Acceptance criteria:
  - A new test in `tests/stacks_test.sh` adds a suite with one test that passes, one that is skipped and
    one that fails. The loop rejects red and names the first two.
  - Two suites that have a test with the same name give two IDs and a valid report.
  - A suite whose `before` fails gives an `error`.
  - The report of the session shows that the new tests fail with the old `test-report.mjs`, and pass
    with the new one.
  - The TypeScript project still completes.

  Regression test:
  none — the correction is under `Test paths` too, so the loop cannot tell the test commit from the fix.
  The acceptance criteria name the test and how to see it fail.

## Verification fixes

For the findings that `VERIFICATION.md` of 27f86e0 did not find resolved. FIX-017 follows the change of
rule 2 in `PLAN.md`. R-011 to R-015 must be `APPROVED` before their tasks run.

- [x] FIX-010 — Judge with the test paths from before the task

  Finding: R-002, R-011
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  Only `check_rejected_fix` reads `Test paths` as they were before the task. `judge_red`,
  `leave_out_commits_on_top` and `check_red_of_fix` use those of today, so an edit changes which
  commits are judged, or lets a task through that changed no test.

  Expected behavior:
  The verdict of a task uses the test paths of the parent of its first commit, in every run. If they
  cannot be read, the red is not valid.

  Proposed correction:
  One function reads them from that commit. `judge_red`, `judge_red_below` and `check_fix` use it for
  the whole verdict. The other checks of a commit keep those of today. `README.md` says it.

  Acceptance criteria:
  - A killed and an ordinary rejected T task stay rejected after an edit of `Test paths`.
  - A commit of a person on top of an accepted red is still accepted.
  - After a revert of the commits of the task, the test paths of today count.

  Regression test:
  In `tests/loop_red_test.sh`: the scenario of R-011, with `Test paths: tests/T01` afterwards. And
  stage 2 changes only `src/old one` and is rejected with `no commit changes a test`, then
  `Test paths: none` is committed. Both keep their rejection and have no build session.

- [x] FIX-011 — Never replace an ignored file when the loop switches commits

  Finding: R-004, R-012
  Severity: P1
  Risk: High
  Complexity: Low
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  `go_to` and `back_to_branch` call `git switch`, which overwrites and removes ignored files unless
  it is told not to.

  Expected behavior:
  If a switch would replace an ignored file, in either direction, it does not happen and the loop
  says where it stays. The state keeps the last commit of the session.

  Proposed correction:
  `git switch --no-overwrite-ignore` in both functions.

  Acceptance criteria:
  - A file, a directory in place of a file and a file in place of a directory keep their content.
  - After the person moves the file and goes back, the next run judges the fix.

  Regression test:
  In `tests/loop_red_test.sh`: the scenario of R-012, the same without the change of `TASKS.md`, and
  a fix that removes a tracked file and leaves an ignored one at its path, which the switch to the
  test commit must not replace. In all three the file keeps its content and the loop fails.

- [x] FIX-012 — Protect everything that a linked or found command runs

  Finding: R-005
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_protected_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  `read_settings` follows a word only if it is a file that does not start with `/` or `../`, so a
  path can leave the project and come back. `$(readlink …)` in `list_way` drops the line breaks at
  the end of a target. A command that `PATH` finds in the project is not followed at all.

  Expected behavior:
  Every file and link of the project on the way to what `Check` and `Test report` run is a gate. A
  path of the project that is not committed stops the loop before the first session.

  Proposed correction:
  Give every word that is a file to `list_way`, which already keeps only paths in the project. Keep
  the exact target of a link. Resolve the first word of each command as `project_command` does.

  Acceptance criteria:
  - `May change` still allows the change.
  - A command of the system and a target outside the project work as before.

  Regression test:
  In `tests/loop_protected_test.sh`, each for `Test report` and for `Check`: `../project/report-link`,
  an absolute path, a link to a name that ends in a line break, and a link that only `PATH` finds. A
  session that changes the target is stopped with `changed protected files`.

- [x] FIX-013 — Keep the writer of the test results under the gates

  Finding: R-006
  Severity: P1
  Risk: Low
  Complexity: Low
  Affected files: tests/loop_protected_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `run_tests` in `tests/helpers.sh` writes the rows that `tests/report.sh` trusts, and `Gate paths`
  does not have that file.

  Expected behavior:
  A session that changes `tests/helpers.sh` without `May change` is stopped before the report runs.

  Proposed correction:
  A person first approves the change of `PROJECT.md` in `AMENDMENTS.md`. No session makes it. This
  task then adds the test that holds it.

  Acceptance criteria:
  - The test copies `tests/helpers.sh`, `tests/run.sh`, `tests/report.sh` and the `Gate paths` of this
    repository into the stub project. A session that adds a row in the helper is stopped with
    `changed protected files: tests/helpers.sh`.
  - The report of the session shows that the test fails with the gate list of before.

  Regression test:
  none — the correction is the change of `PROJECT.md` by a person, and the test is under
  `Test paths`. The acceptance criteria say how to see it fail.

- [x] FIX-014 — Give every TypeScript test one ID and the right result

  Finding: R-009, R-014, R-015
  Severity: P1
  Risk: Medium
  Complexity: Medium
  Affected files: tests/fixtures/typescript/project/.production-line/test-report.mjs,
  tests/stacks_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  The script reads all test files in one run and keeps ancestry by the declaring file. It joins names
  with spaces, and takes `hookFailed` of a `beforeEach` for a failure of the test.

  Expected behavior:
  A test below a suite has an ID that no other test can have, also from a helper file. The IDs of
  tests outside suites do not change. A failed `beforeEach` is `error`, a failed `afterEach` stays
  `failed`. A skipped suite without child events keeps one `skipped` line.

  Proposed correction:
  One `run` for each test file, and ancestry by nesting within it. Below a suite the ID is the file,
  `::` and the names as a JSON list. `error` for `hookFailed` with the message of `beforeEach`. The
  head of the script and `README.md` say how a skipped suite appears. A top-level test that a helper
  file registers then has the test file in its ID, not the helper.

  Acceptance criteria:
  - New tests in `tests/stacks_test.sh`: the scenarios of R-014 and R-015, a `beforeEach` and an
    `afterEach` that throw, and a skipped suite.
  - The report of the session shows that they fail with the old script, and pass with the new one.
  - The tests of FIX-008 pass. Where they expect an ID in the old form, only that text changes.
  - The TypeScript project still completes.

  Regression test:
  none — the correction is under `Test paths`. The acceptance criteria name the tests and how to see
  them fail.

- [x] FIX-015 — Make no stash that takes a file that Git does not track

  Finding: R-004, R-013
  Severity: P2
  Risk: Medium
  Complexity: Low
  Affected files: scripts/ralph.sh, tests/loop_red_test.sh, README.md
  May change: none
  Red exceptions: none

  Root cause:
  `stash_removes_files` looks only for a directory or a link in the place of a tracked path. A file
  that is in `HEAD` and no longer in the index is untracked, and a stash takes its content.

  Expected behavior:
  No stash, the files stay, both warnings appear and the state keeps the last commit of the session.

  Proposed correction:
  `stash_changes` also gives up if a path that the index removed is still there.

  Acceptance criteria:
  - The tests of FIX-003 and FIX-009 pass without changes.

  Regression test:
  In `tests/loop_red_test.sh`: the report of the test commit runs `git rm -q gates.conf` and writes
  the file again, and the same with `git rm --cached`. The file keeps its content and there is no
  stash.

- [x] FIX-016 — Report a failed subTest in a Python setUp as an error

  Finding: R-008
  Severity: P2
  Risk: Low
  Complexity: Low
  Affected files: tests/fixtures/python/project/scripts/report_tests.py, tests/stacks_test.sh
  May change: none
  Red exceptions: none

  Root cause:
  `addSubTest` writes `failed` without asking where the failure happened. The traceback of a subTest
  does not have the frame of `setUp`, only the stack at that moment does.

  Expected behavior:
  A subTest that fails in `setUp`, by an assertion or an exception, is `error`, also if a cleanup
  fails too. In the test, in `tearDown` and in a cleanup after a good `setUp` it stays `failed`.

  Proposed correction:
  `addSubTest` writes `error` if the stack goes through `_callSetUp`, or if the test is `error`
  already, else `failed`.

  Acceptance criteria:
  - A new test in `tests/stacks_test.sh` has each case above. The loop rejects red and names the
    errors.
  - The report of the session shows that it fails with the old `report_tests.py`, and passes with the
    new one.
  - The Python project still completes.

  Regression test:
  none — the correction is under `Test paths`. The acceptance criteria name the test and how to see
  it fail.

- [x] FIX-017 — Count an earlier test only if the changes of the tests make it fail

  Finding: R-001
  Depends on: FIX-010, FIX-011
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/red.sh, scripts/ralph.sh, tests/red_test.sh, tests/loop_red_test.sh,
  README.md
  May change: none
  Red exceptions: none

  Root cause:
  `scripts/red.sh` takes any earlier test that fails now. `require_a_test` only asks that some path
  under `Test paths` changed. Nothing connects the two.

  Expected behavior:
  Rule 2 of the verdict in `PLAN.md`.

  Proposed correction:
  `red.sh` takes the report with only the tests as a fourth file. If no new test failed, the loop
  builds that commit with a temporary index, reports it once and passes the report on. The evidence
  has it. It is under the same limits for time and tracked files as the other reports.

  Acceptance criteria:
  - A changed earlier test that fails is still accepted, for T and FIX tasks.
  - The user's branch, index and ignored files stay as they were, also after a failure or Ctrl-C.
  - Cases of `tests/red_test.sh` that accept an earlier test without the fourth file now give it.
    No other expectation of them changes.

  Regression test:
  In `tests/loop_red_test.sh`: stage 2 changes only `tests/.keep` and breaks `src/old one`. The loop
  starts no build. The same with a new test path that is deleted or renamed. A changed
  `tests/old one` that fails is accepted.

