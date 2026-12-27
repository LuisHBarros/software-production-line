# Tasks — terminal-guided-execution

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     The order of the tasks is the one in which they are done, not the one of their IDs.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

## Implementation

- [x] T01 — Print the text of a session from a script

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

- [x] T02 — Give the adapters model, effort, capabilities, conversations and a dry run

  Requirements: AC-04, AC-05, AC-09, AC-11
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `PL_MODEL`, `PL_EFFORT`, `PL_CAPABILITIES`, `PL_DRY_RUN`, `PL_INTERACTIVE` and `PL_RESUME` as in the
    plan, for `claude.sh` and `codex.sh`. Without them, the command line is the same as today.
  - The capabilities say if the program of the tool is installed, without running it.
  - An option that the tool does not take exits 64 with `unsupported: <option>`, also an argument after
    `--` that sets the model or effort a second time.
  - Both adapters have the line `# production-line-adapter: 2`.

  Verification:
  - `tests/adapters_test.sh` asserts the command line of every combination with stubs, and that no stub is
    started for the capabilities or a dry run.
  - README's adapter table lists the new variables.

- [ ] T16 — Read what a session does as the same events for every tool

  Requirements: AC-09, AC-12
  Depends on: T02
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl usage <tool>` writes the events of the plan to `PL_SESSION_FILE`, for both tools. The agent, its
    commands and the checks do not see the variable.
  - `cause` comes from the fields of the tool, or from one table of known texts with their source. Everything
    else is `unknown`.
  - Without the variable, output, usage line and exit code are the same as before. So they are with an adapter
    that writes no events: then `spl` knows only the start, the output and the exit code.

  Verification:
  - Golden tests with the recorded output of each tool in `spl/internal/agents/testdata/`, one for each event
    and cause that the tool documents, and one with an unknown text.
  - A test with a cut line, one with an agent that prints lines like the events, and one that looks for the
    variable.

- [x] T03 — Read RUN.md, the Route field of a task and the user default

  Requirements: AC-04
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `templates/RUN.md`, a parser in `spl`, and checks in `scripts/artifacts.sh`: unknown
    stages, unknown risks, a rule twice, a malformed `Route`, and different routes for stages 0 and 1.
  - A route can have fallback candidates, and `-` for the model or effort.
  - `~/.config/spl/config.toml` has the user default. An unknown key is a warning, a malformed file an error.
  - The template names no tool, because the framework may not.
  - `templates/TASKS.md` and the task example name the optional `Route` field.

  Verification:
  - Go tests for the parser and `tests/artifacts_test.sh` cases for each problem.

- [x] T04 — Resolve and preview the route

  Requirements: AC-04, AC-05, AC-11
  Depends on: T02, T03
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Task override, risk rule, stage rule, user default, in that order; a stage without a task
    takes the highest Risk of the open tasks. `-` and the command line as in the plan.
  - `spl route preview` shows tool, model, effort, the rule of each, the fallback candidates, and the
    adapter's dry-run command, and fails on exit 64 before anything runs.
  - The README has the order of the rules with `--agent` and `$PRODUCTION_LINE_AGENT` in it, and a `RUN.md` that
    works.
  - An adapter without the line for contract 2 is never started for a preview. A route that sets its model or
    effort is refused with its name.

  Verification:
  - A table test with one case per level, one where two levels apply, `-` with the same and with another
    tool below, each case of the command line, and one unsupported effort.
  - A test with an old adapter that fails if it is started.

- [ ] T05 — Route sessions through a local adapter

  Requirements: AC-04, AC-09, AC-15
  Depends on: T04
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `adapters/route.sh` reads `PL_TASK` and `PL_STAGE`, gets the route from `spl`, records it
    for the attempt and runs the tool's adapter. `spl loop` uses it by default if there is a route.
  - Each attempt has what was asked for and what the tool reported, in columns of their own. The filter by model
    takes the reported name, and the one that was asked for if there is none. That also settles R-007.

  Verification:
  - An integration test on the Go fixture where `RUN.md` sends `2-test` to one fake tool and
    `3-build` to another: the attempts record both. The same after the loop was stopped between the two stages.
  - A migration test with a database of phase 1, and the two loops of R-007 with one model in the filter.
  - Without a route, `spl loop` starts the same adapter with the same arguments as in phase 1.

- [ ] T06 — Build a simulated agent that plays every stage

  Requirements: AC-03, AC-12
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl/cmd/spl-fake-agent` is an adapter that plays stages 0 and 1 (from a script of answers
    when `PL_INTERACTIVE` is set), 2, 3, 4, 5, 6, 7 and 8, by applying prepared files from
    `spl/internal/testagent/testdata/<fixture>/`.
  - A script can also make it ask a question, change its answer after feedback, stop in the middle of an
    edit, and fail with each cause of the plan, in a given order over several sessions and under several
    tool names.
  - It lives outside `Test paths`, so stage 3 can build it. `tests/fixtures/agent.sh` stays as
    it is.

  Verification:
  - Go tests that run each stage once per fixture in a throwaway repository, and each of these behaviors
    once.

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

- [ ] T17 — Start, answer and stop sessions through one service

  Requirements: AC-06, AC-13
  Depends on: T05, T06, T15, T16
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl/internal/session` starts a stage, a turn of a conversation or `ralph.sh`, with the route of T04, and
    gives every listener the same events. A listener that goes away or is slow stops nothing.
  - Stopping it ends all processes of the session, and returns only when they are gone.
  - A second start in the same worktree is refused, also while `ralph.sh` runs outside `spl`. A session outside
    the loop holds the lock of `ralph.sh`.
  - `spl loop` runs through it, with the same output, exit codes and rows as before.

  Verification:
  - Tests with the fake agent: two listeners of which one goes away, an answer to a question, a session that
    leaves a child behind, two starts at once, and `ralph.sh` that finds the lock held.
  - The tests of `spl loop` from phase 1 pass without a change.

- [ ] T07 — Run one stage outside the loop

  Requirements: AC-03, AC-06
  Depends on: T01, T05, T06, T17
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Stages 4, 5, 7, 8, 9 and project-discovery run in a fresh routed session of T17 with the text of
    T01. Stage 4 runs in direct-write mode.
  - After the session it checks what the stage may leave: 4 only `REVIEW.md`, 5 only
    `TASKS.md`, 7 only `VERIFICATION.md`, 8 only `LEARNINGS.md`, none of them a commit; 9 a
    commit. Anything else fails the attempt and names the files.

  Verification:
  - Tests with the fake agent for each stage, and with a fake that commits in stage 4.

- [ ] T18 — Keep the requirements in a file, and know a rejected plan

  Requirements: AC-09, AC-14
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `templates/REQUIREMENTS.md` and an example, with the status, the request and the results of stage 0. Stage 0
    writes it only in direct-write mode. Stage 1 takes the requirements from it if it is there, and stops if
    it is not APPROVED.
  - `REJECTED` is a status of `REQUIREMENTS.md` and `PLAN.md` that only a person writes. `production-line.md`,
    `scripts/artifacts.sh` and the README say so.
  - No session of the loop may change `REQUIREMENTS.md`. The loop refuses a rejected plan.
  - `spl status` names the next action for requirements that are missing, proposed or rejected, and for a
    rejected plan. A feature that has a plan and no `REQUIREMENTS.md` works as before.

  Verification:
  - Cases in `tests/artifacts_test.sh`, `tests/text_test.sh` and the loop's tests for each of these.
  - `spl/internal/artifacts/framework_test.go` knows the new words, and a table test has one case for each next
    action.

- [ ] T09 — Write a decision safely

  Requirements: AC-07, AC-14
  Depends on: T18
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - Status of the requirements, the plan and PROJECT, finding Decision, learning Status, as in the plan: blob
    hash check, atomic rename, `artifacts.sh`, restore on failure, commit of that file alone. A decision on a
    plan commits `PLAN.md` and `TASKS.md`, and both hashes are checked.
  - A request for changes and a rejection need a text, which is in the message of the commit. Neither of them
    approves anything.
  - Refused with `PL_TASK` or `PL_STAGE` set, without a terminal, or with other files staged.

  Verification:
  - Tests for a concurrent edit, an artifacts failure, a refusal in each case, and a commit that
    contains only the files that were shown.
  - A plan that is sent back twice and then approved: three commits with the versions, and the loop starts only
    after the last one.
  - The metrics record a rejection and a request for changes as decisions of a person.

- [ ] T08 — Keep Requirements and Plan in one conversation

  Requirements: AC-03, AC-14
  Depends on: T07, T09, T18
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - A person types the request. `spl` writes it into `REQUIREMENTS.md` and starts stage 0 in direct-write
    mode, one turn at a time. Each answer of the agent is on the screen, and the person writes the next one.
  - The key that approves the requirements is a decision of T09. Only then does the same conversation get the
    text of stage 1. No text of the agent and no word in the conversation counts as an approval.
  - It is done when `PLAN.md` and `TASKS.md` exist and `PLAN.md` is PROPOSED; else the next action stays where
    it is and says what is missing. A request for changes to the plan is the next turn.
  - An adapter without `turn` gets the terminal with `PL_INTERACTIVE=screen`, and `spl` says so before. With
    neither of them, Continue stops and names the adapter.

  Verification:
  - Tests with the scripted fake agent: two questions, an approval and a plan; an agent that writes
    "approved" itself; one that ends without a plan; one that changes the request; a request for changes.
  - A test of each fallback with an adapter that supports only that.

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
  Depends on: T07, T08, T09
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl init` runs project-discovery and opens the approval screen of `PROJECT.md`, which shows
    `Check`, `Test report`, `Allowed commands`, `Test paths` and `Gate paths` first.
  - `spl feature new <slug>` as in AC-02. The app also asks for the request, and T08 starts with it.

  Verification:
  - Tests on a copy of a fixture without `PROJECT.md`, and on a protected branch.

- [ ] T12 — Stream logs, cancel and explain recovery

  Requirements: AC-06
  Depends on: T07, T15, T17
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A log pane follows the session, with the events of T15 and T16. `x` asks once, then sends TERM to
    `ralph.sh` or the adapter and records CANCELLED. Escape goes back, and the session goes on.
  - If a session runs, `q` asks if it should be cancelled, and otherwise stays.
  - Every FAILED reason of the loop that README and the guide list has a recovery text, for
    example a rejected Red: revert the commits of the task.
  - If a stage 2 ended early after it committed a test, the text says that the next run goes on with stage 3,
    and what to do if tests are missing.

  Verification:
  - A test that cancels the fake agent mid-session and finds no process left and the lock free.
  - A test that leaves the pane with Escape and comes back to the same session, which was started once.
  - A test that every reason in the loop's tests has a recovery text.

- [ ] T13 — Continue to the next action

  Requirements: AC-03, AC-04, AC-06
  Depends on: T05, T08, T10, T12, T15
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl continue` and the Continue key take the next action of phase 1, preview the route, ask
    once, and run it: the interactive session, `ralph.sh <feature> 1`, a single stage, or the
    decision screen. The outcome comes from the events of T15.
  - Continue shows the route and never asks for a tool or model.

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
