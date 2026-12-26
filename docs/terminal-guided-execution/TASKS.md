# Tasks — terminal-guided-execution

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

## Implementation

- [ ] T01 — Print the text of a session from a script

  Requirements: AC-03
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `scripts/session-text.sh <feature-dir> <task or -> <stage>` prints what `session_text`
    gives the loop, for every stage, without starting anything.

  Verification:
  - A shell test that compares it with the text a stub adapter receives from `ralph.sh` for
    stages 2, 3 and 6, and checks the placeholders of the other stages are filled.

- [ ] T02 — Give the adapters model, effort, interactive and dry-run options

  Requirements: AC-04, AC-05, AC-09
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `PL_MODEL`, `PL_EFFORT`, `PL_INTERACTIVE`, `PL_DRY_RUN` as in the plan, for `claude.sh` and
    `codex.sh`. Without them, the command line is the same as today.
  - An option that the tool does not take exits 64 with `unsupported: <option>`.

  Verification:
  - `tests/adapters_test.sh` asserts the command line of every combination with stubs.
  - README's adapter table lists the new variables.

- [ ] T03 — Read RUN.md and the Route field of a task

  Requirements: AC-04
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `templates/RUN.md`, a parser in `spl`, and checks in `scripts/artifacts.sh`: unknown
    stages, unknown risks, a rule twice, a malformed `Route`.
  - `templates/TASKS.md` and the task example name the optional `Route` field.

  Verification:
  - Go tests for the parser and `tests/artifacts_test.sh` cases for each problem.

- [ ] T04 — Resolve and preview the route

  Requirements: AC-04, AC-05
  Depends on: T02, T03
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Task override, risk rule, stage rule, user default, in that order; a stage without a task
    takes the highest Risk of the open tasks.
  - `spl route preview` shows tool, model, effort, the rule, and the adapter's dry-run command,
    and fails on exit 64 before anything runs.

  Verification:
  - A table test with one case per level, one where two levels apply, and one unsupported
    effort.

- [ ] T05 — Route sessions through a local adapter

  Requirements: AC-04, AC-09
  Depends on: T04
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `adapters/route.sh` reads `PL_TASK` and `PL_STAGE`, gets the route from `spl`, records it
    for the attempt and runs the tool's adapter. `spl loop` uses it by default.

  Verification:
  - An integration test on the Go fixture where `RUN.md` sends `2-test` to one fake tool and
    `3-build` to another: the attempts record both.

- [ ] T06 — Build a simulated agent that plays every stage

  Requirements: AC-03
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl/cmd/spl-fake-agent` is an adapter that plays stages 0 and 1 (from a script of answers
    when `PL_INTERACTIVE` is set), 2, 3, 4, 5, 6, 7 and 8, by applying prepared files from
    `spl/internal/testagent/testdata/<fixture>/`.
  - It lives outside `Test paths`, so stage 3 can build it. `tests/fixtures/agent.sh` stays as
    it is.

  Verification:
  - Go tests that run each stage once per fixture in a throwaway repository.

- [ ] T07 — Run one stage outside the loop

  Requirements: AC-03, AC-06
  Depends on: T01, T05, T06
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Stages 4, 5, 7, 8, 9 and project-discovery run in a fresh routed session with the text of
    T01. Stage 4 runs in direct-write mode.
  - After the session it checks what the stage may leave: 4 only `REVIEW.md`, 5 only
    `TASKS.md`, 7 only `VERIFICATION.md`, 8 only `LEARNINGS.md`, none of them a commit; 9 a
    commit. Anything else fails the attempt and names the files.

  Verification:
  - Tests with the fake agent for each stage, and with a fake that commits in stage 4.

- [ ] T08 — Keep Requirements and Plan in one interactive session

  Requirements: AC-03
  Depends on: T07
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - The TUI suspends and starts the adapter with `PL_INTERACTIVE=1` and the text of stage 0
    followed by stage 1, with the instruction to start stage 1 only after the person approves.
  - It is done when `PLAN.md` and `TASKS.md` exist and `PLAN.md` is PROPOSED; else the next
    action stays on Requirements.

  Verification:
  - A test with the scripted fake agent, and one where it ends without writing the plan.

- [ ] T09 — Write a decision safely

  Requirements: AC-07
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Plan and PROJECT status, finding Decision, learning Status, as in the plan: blob hash check,
    atomic rename, `artifacts.sh`, restore on failure, commit of that file alone.
  - Refused with `PL_TASK` or `PL_STAGE` set, without a terminal, or with other files staged.

  Verification:
  - Tests for a concurrent edit, an artifacts failure, a refusal in each case, and a commit that
    contains only the file.

- [ ] T10 — Approve fix tasks by committing them

  Requirements: AC-07
  Depends on: T09
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - After stage 5 the TUI shows the new FIX tasks of `TASKS.md` as a diff, and one key commits
    them, with the same checks as T09.

  Verification:
  - A test with stage 5 played by the fake agent.

- [ ] T11 — Onboard a project and create a feature

  Requirements: AC-01, AC-02
  Depends on: T07, T09
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl init` runs project-discovery and opens the approval screen of `PROJECT.md`, which shows
    `Check`, `Test report`, `Allowed commands`, `Test paths` and `Gate paths` first.
  - `spl feature new <slug>` as in AC-02.

  Verification:
  - Tests on a copy of a fixture without `PROJECT.md`, and on a protected branch.

- [ ] T15 — Let the loop write its events to a file

  Requirements: AC-09, AC-10
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - With `PL_EVENTS_FILE` set, `ralph.sh` writes the events of the plan as JSON, with quotes,
    backslashes and control characters escaped. No session, check or test sees the variable.
  - Without it, the output and the exit codes stay the same.
  - `spl loop` uses the events, and reads the output only if there are none that it can read. Every text
    of an event goes through the redaction of phase 1 before it is stored.

  Verification:
  - Shell tests of the events of a run that ends DONE, LIMIT, FAILED, CANCELLED and USAGE, of a
    rejected Red, and of a session that looks for the variable.
  - Go tests with the real `ralph.sh`: a session that prints lines like those of the loop and like the
    events, a made-up secret in a reason, a killed loop, a cut line and an unknown event. No run that
    did not end with DONE is stored as DONE.
  - Tests with a loop that writes no events and with one of another version: the same rows as in
    phase 1, each of them once.
  - README's section on the loop names the variable.

- [ ] T12 — Stream logs, cancel and explain recovery

  Requirements: AC-06
  Depends on: T07
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A log pane follows the session. Escape asks once, then sends TERM to `ralph.sh` or the
    adapter and records CANCELLED.
  - Every FAILED reason of the loop that README and the guide list has a recovery text, for
    example a rejected Red: revert the commits of the task.

  Verification:
  - A test that cancels the fake agent mid-session and finds no process left and the lock free.
  - A test that every reason in the loop's tests has a recovery text.

- [ ] T13 — Continue to the next action

  Requirements: AC-03, AC-04, AC-06
  Depends on: T05, T08, T10, T12
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl continue` and the Continue key take the next action of phase 1, preview the route, ask
    once, and run it: the interactive session, `ralph.sh <feature> 1`, a single stage, or the
    decision screen.

  Verification:
  - An end-to-end test per fixture that presses Continue and decides until DONE.

- [ ] T14 — Decide findings next to their diff

  Requirements: AC-07, AC-08
  Depends on: T09
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - The findings panel of phase 1 gets keys for APPROVED, REJECTED and DEFERRED, written with
    T09, while the diff stays open.

  Verification:
  - teatest of a decision taken from the diff screen, and the commit it makes.
