# Tasks — project-agnostic

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

Each phase leaves the line usable and can be merged alone. From phase 2 on, a project needs a
`PROJECT.md`; until T18 adds discovery, fill in the template by hand. Stop after each phase
and read the commits.

T01 creates the gates, so run its stages 2 and 3 yourself. The loop can do the rest, but
never from this checkout: it would edit the script that is running. Use a worktree of
`fd9fb9f`, adapted as "Another project" in its `README.md` says: `.production-line/check.sh`
as the check, `bash` and `shellcheck` as the allowed commands. The number of tasks in a phase
is its `max-tasks`. That old loop has the gaps listed in `PLAN.md`, so read what it commits.

## Implementation

### Phase 1 — Safety net

- [x] T01 — Test the loop as it is today

  Requirements: AC-16
  Depends on: none
  Risk: Low

  Expected behavior:
  - `tests/run.sh` runs every `tests/*_test.sh` at the same time, each in its own temporary
    repository, and fails if one fails or if there are none.
  - `.production-line/check.sh` runs `bash -n`, shellcheck and `tests/run.sh`. It fails if
    shellcheck is not installed.
  - The tests cover a completed run, no commit, a box left open and a failing check.

  Verification:
  - These tests describe what exists, so they pass at once. Break the loop in each of the
    three ways and see the matching test fail.

### Phase 2 — The project owns its configuration

- [x] T02 — Read the settings from PROJECT.md

  Requirements: AC-04, AC-19
  Depends on: T01
  Risk: Medium

  Expected behavior:
  - `templates/PROJECT.md` has the settings and the sections for the facts.
  - `scripts/lib.sh` finds the project directory and reads one setting.
  - A missing setting, or one that is still a `<placeholder>`, is an error that names it.

  Verification:
  - Projects in `.production-line/`, in `docs/`, in `$PRODUCTION_LINE_DIR` and with none.
  - Values with spaces, lists, and a missing key.

- [x] T03 — Let check.sh run the project's own check

  Requirements: AC-05
  Depends on: T02
  Risk: High

  Expected behavior:
  - It runs `Check` from the root of the project and returns its exit code.
  - `templates/check.sh` fails until somebody writes the checks in it, and has a function
    that fails if a tool is missing.
  - This repository has its own `.production-line/PROJECT.md`, as `PROPOSED`.

  Verification:
  - Exit codes 0, 1 and 7. A command with arguments. No command, one that does not exist, and
    a file that is not executable.

- [x] T04 — Check the artifacts

  Requirements: AC-13, AC-16, AC-17, AC-18
  Depends on: T02
  Risk: Medium

  Expected behavior:
  - `scripts/artifacts.sh <feature-dir>` rejects duplicate IDs, unknown statuses, an open box
    that is not in the task format, a dependency or finding that does not exist, a finding
    cited twice in `LEARNINGS.md`, a wrong `Occurrences`, and `ENFORCED` without a mechanism,
    commit or verification.
  - Every message has the file and the line.

  Verification:
  - One complete set that passes, and one broken file for each rule.

### Phase 3 — The loop

- [x] T05 — Start sessions through an adapter

  Requirements: AC-07
  Depends on: T03
  Risk: Medium

  Expected behavior:
  - `ralph.sh` starts `adapters/<name>.sh`, or the path given with `--agent`. The default is
    `claude`, and today's call still works.
  - `adapters/claude.sh` allows the `Allowed commands`, `check.sh` and the Git commands of
    today, and passes on what follows `--`.
  - If a session returns an error, the loop says so.

  Verification:
  - A stub of `claude` that records its arguments and stdin.
  - A new adapter in a temporary folder works without changes to the loop.

- [x] T06 — Add the Codex adapter

  Requirements: AC-07
  Depends on: T05
  Risk: Medium

  Expected behavior:
  - It uses `codex exec` with the `workspace-write` sandbox and makes the Git directory
    writable, in a worktree both directories.

  Verification:
  - A stub of `codex` that records its arguments, in a repository and in a worktree.
  - Once, by hand: `codex sandbox` with the same settings commits in both. This starts no
    session.

- [x] T07 — Refuse to start without approval or on the wrong branch

  Requirements: AC-04, AC-08, AC-13, AC-14
  Depends on: T04, T05
  Risk: High

  Expected behavior:
  - No session starts if `PROJECT.md` or `PLAN.md` is not approved or not committed, a source
    changed, `artifacts.sh` fails, the branch is not allowed or HEAD is detached.
  - A fix needs an `APPROVED` finding, and a task needs its dependencies done.
  - The template of `PLAN.md`, stage 1 and the example get the status, as `PROPOSED`.

  Verification:
  - One test for each reason. Each checks the message and that the agent was never called.

- [x] T08 — Check the Git state after each session

  Requirements: AC-08
  Depends on: T07
  Risk: High

  Expected behavior:
  - The loop stops at another branch, rewritten history, a merge, changed Git configuration or
    hooks, uncommitted changes and new untracked files. Untracked files from before are fine.
  - `git push` fails inside a session.

  Verification:
  - A stub that does each of these things, and one that pushes to a local bare repository.

- [x] T09 — Require passing checks, then failing, then passing

  Requirements: AC-09, AC-10
  Depends on: T08
  Risk: High

  Expected behavior:
  - No session starts if the checks fail, or if they change tracked files.
  - The loop stops if the checks pass after stage 2 or fail after stage 3.

  Verification:
  - Failing checks at the start, tests that never fail, and a build that does not fix them.

- [x] T10 — Protect gates, tests and artifacts

  Requirements: AC-06, AC-10
  Depends on: T09
  Risk: High

  Expected behavior:
  - No session can change `Gate paths`, `PROJECT.md`, `PLAN.md`, `REVIEW.md` or
    `LEARNINGS.md`, unless the path is under `May change` in its task.
  - Stage 3 cannot change `Test paths`. With `none`, the report says that this was not checked.
  - In `TASKS.md` only the box of the task can change.
  - The template of `TASKS.md` and stages 1 and 5 get `May change`.

  Verification:
  - A stub that weakens a test, edits a gate, ticks another task and rewrites a requirement.
  - An allowed change to a gate path passes.

- [x] T11 — Prove the regression test of a fix

  Requirements: AC-10
  Depends on: T10
  Risk: High

  Expected behavior:
  - Commits up to the last one with tests change only tests, and at least one follows.
  - The checks fail on that test commit and pass on the last one. The loop always returns to
    the branch.
  - `Regression test: none — <reason>` needs only the fix commit. The template and stage 5
    say so.

  Verification:
  - One commit for both, test after the fix, a test that never fails, and `none` with and
    without a reason.

- [x] T12 — Limit the time and report the result

  Requirements: AC-11, AC-13
  Depends on: T09
  Risk: Medium

  Expected behavior:
  - Sessions and checks end after their time limit, with all their processes. If `timeout` is
    missing, the loop does not start.
  - Ctrl-C ends the loop and the session within 5 seconds. A plain `timeout` in a script does
    not do that.
  - The last lines list the finished tasks with their commits, the result and the reason.

  Verification:
  - A stub that hangs with a child process, with a limit of 1 second.
  - Ctrl-C in a pseudo-terminal. No process may be left.

- [x] T13 — Continue after an interruption

  Requirements: AC-12
  Depends on: T11, T12
  Risk: High

  Expected behavior:
  - Stages 2, 3 and 6 end their commits with the trailer. The loop warns if it is missing.
  - After the test commit of a task, the next run starts with stage 3, or with the fix.
  - Uncommitted work and a detached HEAD stop the loop, which names them and changes nothing.

  Verification:
  - Kill the loop after each step of a `T` and a `FIX` task, run it again, and compare the
    sessions that ran.
  - Files that were not committed have the same content afterwards.

### Phase 4 — Skills and stages

- [x] T14 — Send the rules and skills with the prompt

  Requirements: AC-15
  Depends on: T05
  Risk: Medium

  Expected behavior:
  - `production-line.md` has the rules that stages 2, 3, 6 and 9 repeat today, the trailer,
    and who sets each status. The diagram moves to `README.md`.
  - The loop sends the rules, the prompt and the skills that it names as one text.
  - A test checks links, placeholders, skill headers and the contract of each prompt.

  Verification:
  - The text that the stub receives has no `../` and no placeholder left.

- [x] T15 — Write the skills test-driven-development and systematic-debugging

  Requirements: AC-15, AC-16
  Depends on: T14
  Risk: High

  Expected behavior:
  - Stages 2, 3, 5 and 6 keep their contract and use the skills.
  - Stage 2 may add an empty declaration if the test cannot compile without it.
  - Stage 6 continues with the fix if its test is already committed.

  Verification:
  - The tests of T14. Compare the old prompts with the new files, rule by rule.

- [x] T16 — Write the skills code-review and fix-verification

  Requirements: AC-15, AC-16
  Depends on: T14
  Risk: Medium

  Expected behavior:
  - Stages 4 and 7 keep their contract and use the skills. The base comes from `PROJECT.md`.
  - The review lists every changed gate path, and tests that were removed or weakened.
  - `.claude-plugin/plugin.json` makes the skills available as `production-line:<name>`, so
    `code-review` does not replace the one of Claude Code.

  Verification:
  - The tests of T14 and `claude plugin validate`. Compare rule by rule.

- [x] T17 — Write the skill engineering-learn

  Requirements: AC-15, AC-17, AC-18
  Depends on: T04, T14
  Risk: Medium

  Expected behavior:
  - Stage 8 uses the skill, and stage 9 its `references/apply.md`.
  - Earlier reviews are found under `Features`, prevention mechanisms in `PROJECT.md`.
  - A finding that is already cited is skipped. `Occurrences` is the number of citations.

  Verification:
  - The tests of T04 and T14. Compare rule by rule.

- [x] T23 — Let a finding lead to a learning

  Requirements: AC-22
  Depends on: T16, T17
  Risk: Medium

  Expected behavior:
  - A finding can have `Leads to: learning`. Without the field it leads to a fix, as today.
  - Stage 5 plans no task for such a finding, stage 7 does not verify it, and stage 8 takes it
    once it is `APPROVED`.
  - Stage 8 accepts a directory that has only a `REVIEW.md`.
  - The template and the example have the field.

  Verification:
  - `artifacts.sh` rejects a fix task for such a finding, and an unknown value. It accepts a
    finding without the field, and a directory with only a `REVIEW.md`.

- [x] T24 — Write the skill architecture-review

  Requirements: AC-15, AC-21
  Depends on: T23
  Risk: Medium

  Expected behavior:
  - Stage 4 uses it together with `code-review` and leaves one report. "Complexity" moves here.
  - It asks for changes only if the branch breaks a rule in `PROJECT.md` or `PLAN.md`.
  - Alone, it reviews a component and leaves a `REVIEW.md`, or a plan and answers in the chat.
  - `tests/fixtures/architecture/` is a small Go project with one planted problem of each kind.
    The list of them is outside that folder, where the reviewer does not see it.

  Verification:
  - The tests of T14, and one that finds the eight kinds in the skill, each with its evidence.
  - The fixture builds and its own tests pass: these are design problems, not defects.

- [x] T18 — Write the skill project-discovery

  Requirements: AC-03, AC-04, AC-15
  Depends on: T14
  Risk: High

  Expected behavior:
  - It fills in the template from what it reads and runs, with a source for every fact. The
    rest goes under Assumptions.
  - It reports what would stop the loop, such as a hook that runs the tests on every commit.
  - A refresh changes only what differs and sets the status back to `PROPOSED`.

  Verification:
  - The tests of T14. The result itself is checked by hand, below.

- [x] T19 — Remove the last project-specific words

  Requirements: AC-01, AC-16
  Depends on: T15, T18, T24
  Risk: Low

  Expected behavior:
  - Prompts 0 and 1 and the templates take what depends on the project from `PROJECT.md`.
  - The examples have every field of their templates and pass `artifacts.sh`.

  Verification:
  - A test with the list of forbidden words. It fails on `fd9fb9f`.

### Phase 5 — Three stacks

- [x] T20 — Run the loop on a Go project

  Requirements: AC-02
  Depends on: T13, T19
  Risk: Medium

  Expected behavior:
  - `tests/fixtures/go/` has a small project, its `PROJECT.md` and check, an approved plan, a
    `T` task and a `FIX` task. The fake agent applies prepared patches.
  - The run ends with `ralph: DONE`, and `go test` really fails and passes in between.

  Verification:
  - The test fails if a patch is left out, and if the Go tools are missing.

- [x] T21 — Run the same loop on Python and TypeScript

  Requirements: AC-02, AC-19
  Depends on: T20
  Risk: Low

  Expected behavior:
  - The same as T20 with `python3 -m unittest` and `node --test`, and no packages to install.
  - One of the two projects keeps its features in `docs/`.

  Verification:
  - The files of the core have the same checksum before and after all three runs.

### Phase 6 — Documentation

- [x] T22 — Rewrite the documentation

  Requirements: AC-20
  Depends on: T06, T21
  Risk: Low

  Expected behavior:
  - `README.md` has every topic of AC-20. "Another project" becomes onboarding and migration.
  - `production-line.md` and `CLAUDE.md` describe the new structure and the tests.

  Verification:
  - The link test. Every command in `README.md` was run on a fixture.

## By hand

These need a person or real sessions, which count towards your limits.

- Before T01: install shellcheck and create the branch `feature/project-agnostic`.
- After T03: read and approve `.production-line/PROJECT.md` of this repository.
- After T17: run stage 8 twice on one feature. The second run must change nothing (AC-17).
- After T24: run `architecture-review` on a copy of `tests/fixtures/architecture/`. It must find
  the eight planted problems, each with its evidence (AC-21).
- After T21: run discovery with Claude Code and with Codex on the three fixtures and on
  go-museion. Check that every fact has a source and that nothing is invented (AC-03).
- After T21: do one real task with each agent, on a fixture.
- At the end: stage 4 in a new session, on the whole branch.

## Review fixes

- [x] FIX-001 — Keep a failure when the loop starts again

  Finding: R-001
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_resume_test.sh
  May change: none

  Root cause:
  The loop knows what a session was allowed to do only while it runs. The next run sees commits
  and trailers, which the session wrote itself.

  Expected behavior:
  The next run ends with the same failure, until a person commits on top or cleans up.

  Proposed correction:
  A state file in the Git directory: the task, the stage, HEAD, a hash of the Git settings and
  the untracked files before the session. It is deleted when the loop accepts the session.

  Acceptance criteria:
  - AC-06, AC-08 and AC-10 also hold when the loop is started again.
  - A run after a commit on top, or after the problem was removed, goes on as before.
  - Another feature or branch is not affected.

  Regression test:
  The four cases of R-001 and the kill, each with a second run, in `tests/loop_resume_test.sh`.

- [x] FIX-002 — Close the other ways to lose a failure

  Finding: R-001
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: scripts/ralph.sh, tests/loop_resume_test.sh
  May change: none

  Root cause:
  An independent verification of FIX-001 found that the next run does not repeat the checks after
  stage 2, looks for the state only by the name of the branch, and takes a rebase, a new message or
  the commits of another feature for a decision of a person. After a session that failed, it also
  takes later changes of a person for the work of the session.

  Expected behavior:
  In all these cases the next run ends with the same failure. After a session that failed or took
  too long and left nothing behind, a person can change files and the Git configuration.

  Proposed correction:
  Compare commits by their changes, not only by their IDs. Keep the feature and the branch in the
  state. Look at what a session left as soon as it ends, also if it failed.

  Acceptance criteria:
  - The verification finds no `DONE` after a `FAILED` that nobody decided on or repaired, except
    for the limits that `VERIFICATION.md` names.

  Regression test:
  A second run for each of these cases, in `tests/loop_resume_test.sh`.
