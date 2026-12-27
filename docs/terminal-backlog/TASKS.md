# Tasks — terminal-backlog

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

## Implementation

- [ ] T01 — Record what a replay needs at the start of every attempt

  Requirements: AC-04
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - Starting SHA, the task's text in `TASKS.md`, blob hashes of `PLAN.md`, `PROJECT.md` and
    `RUN.md`, framework SHA and dirty flag, hashes of `production-line.md`, the prompt, each skill
    and the whole session text, the route, tool versions and the system.

  Verification:
  - A test that runs one attempt and finds every field, and one with a dirty framework.

- [ ] T02 — Run a versioned eval in a disposable worktree

  Requirements: AC-01
  Depends on: T01
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl eval run <id>` reads `spl/evals/<id>/v<n>/eval.md`, makes a worktree, applies the
    patches, runs the stages, stores the trial as an eval run and removes the worktree.

  Verification:
  - A test with a trivial eval on each fixture; the project branch is unchanged after it.

- [ ] T03 — Grade an eval with its own checks

  Requirements: AC-02
  Depends on: T02
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `grade.sh` runs in the worktree after the stages and prints `pass` or `fail: <reason>`; the
    verdict and the loop's outcome are stored apart.

  Verification:
  - A test where the loop says DONE and the grader fails, and both are shown.

- [ ] T04 — Ship the false Red, rejected finding and repeated Learn evals

  Requirements: AC-01, AC-03
  Depends on: T03
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - The three evals of the plan, each for the three fixtures, with graders that pass with the
    simulated agent.
  - The false Red shows in metrics as a rejected Red, not as an expected one.

  Verification:
  - The nine trials run in CI with the simulated agent.

- [ ] T05 — Guard paid and remote runs

  Requirements: AC-06
  Depends on: T02
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - With a route to a real tool, or a remote executor, the run needs `--paid`, then a typed
    confirmation naming the number of sessions and the cost cap; it stops when the recorded cost
    passes the cap. With `CI` set it refuses.
  - The use is counted by the limits of `docs/terminal-workspace`, with a limit for tokens where a tool reports
    no cost.

  Verification:
  - Tests for each refusal, and one that stops at the cap with fake costs.

- [ ] T06 — Replay an attempt

  Requirements: AC-05
  Depends on: T01, T05
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl replay <attempt> --trials N` adds a worktree of the project at the starting SHA and one
    of the framework at its SHA, runs the stage with the recorded or a given route, and stores
    each trial as a child run.

  Verification:
  - A test that replays an attempt three times and compares every original row before and
    after: unchanged.

- [ ] T07 — Compare the trials of a replay

  Requirements: AC-05
  Depends on: T06
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A TUI screen and `--json` with outcome, grader or loop verdict, files changed and diff size
    against the original, duration and cost per trial, with the sample size.

  Verification:
  - teatest of the screen and a golden test of the JSON.

- [ ] T08 — Manage one worktree per feature

  Requirements: AC-07
  Depends on: none
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl` adds, lists and removes worktrees for feature branches next to the checkout, and
    never removes one whose lock is held or that has changes. `spl gc` removes those of ended
    runs. It uses the code that makes the separate checkout for a recovery in `docs/terminal-workspace`.

  Verification:
  - Tests with a held lock and with uncommitted changes.

- [ ] T09 — Schedule several features

  Requirements: AC-07
  Depends on: T08
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `spl run <feature-dir>… --max-parallel N` runs each feature in its worktree, at most N at a
    time, and queues a task whose `May change` or `Affected files` overlap a running one, or that
    needs a `RUN.md` resource beyond its count.

  Verification:
  - Tests with the simulated agent: two independent features run together, a conflicting one
    waits, and the queue says why.

- [ ] T10 — Show and cancel parallel runs

  Requirements: AC-07, AC-08
  Depends on: T09
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - A runs screen with each run's feature, task, stage and log; cancelling one stops only its
    processes.

  Verification:
  - A test with two runs: one is cancelled, the other ends DONE, and its lock was held the whole
    time.
