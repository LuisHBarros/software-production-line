# Terminal: evals, replay and parallel runs

- Status: PROPOSED

<!-- Only a person changes the status to APPROVED. -->

## Problem

After phases 2 and 2.5 a developer can finish a feature from the terminal, but cannot tell whether a new
prompt, skill, model or route makes the agent better or worse, cannot rerun a past attempt to
compare, and can run only one feature at a time. This phase closes v1.

Starts after `docs/terminal-workspace` is merged. That phase already counts what a task used and stops at a
limit (its T17), and makes a separate checkout for one recovery (its T14). T05 and T08 here build on them.

## Requirements

- Evals and replays run in disposable worktrees and never touch the original run or branch.
- A run that costs money or sends repository data to a remote executor needs an explicit
  authorization each time. CI runs the simulated agent only.
- Parallel runs use one worktree per feature, so the loop's own lock keeps working.

## Acceptance Criteria

- AC-01: An eval is a versioned directory: fixture, starting patches, task, stages, grader. The
  runner runs it on the Go, Python and TypeScript fixtures and records every trial as a run.
- AC-02: Graders check behavior on their own, with the fixture's tests and file checks, not with
  the loop's verdict.
- AC-03: Three evals ship: a false Red, a rejected finding and a repeated Learn run.
- AC-04: Every attempt records its starting SHA, task inputs, framework SHA and whether it was
  dirty, the hashes of `production-line.md`, the prompt and the skills it used, the route, and the
  tool and system versions.
- AC-05: `spl replay <attempt> --trials N` runs the same stage from the same inputs in a
  disposable worktree, and compares correctness, diff, duration and cost across trials. The
  original rows and branch never change.
- AC-06: A paid eval or replay, or one with a remote executor, asks for a typed confirmation with
  the number of sessions and a cost cap, and is refused when `CI` is set.
- AC-07: `spl run` schedules several features, each on its branch in its own worktree, with a
  concurrency cap, the resources of `RUN.md`, and a queue for tasks that conflict.
- AC-08: Cancelling one run leaves the others running and their locks held.

## Business Invariants

- A replay is a new run with a parent, never an update.
- No eval, replay or scheduled run pushes, merges or decides.

## Existing Architecture

- The fixtures have patches for `T01` and `FIX-001` and a fake agent; the simulated agent of
  phase 2 plays every stage.
- `ralph.sh` locks per worktree and judges a Red by switching to older commits in that worktree.
- The Red evidence and loop state live in the worktree's own Git directory.

## Proposed Design

- `spl/evals/<id>/v<n>/eval.md` holds the metadata as `- key: value` lines, as the artifacts do,
  with `patches/` and `grade.sh`. The runner adds a worktree at the fixture commit, applies the
  patches, runs the stages with the route given, then runs the grader and stores its verdict.
- The three evals:
  - false Red: stage 2 writes a test that already passes; the loop must end FAILED with
    "red is not valid" or "the checks pass without the implementation", and metrics must count
    it as a rejected Red.
  - rejected finding: R-002 is REJECTED; stage 5 must plan no FIX task for it.
  - repeated Learn: stage 8 runs twice on the same review; no L-ID repeats and occurrences add
    up once per feature.
- Replay metadata is captured by `spl loop` and the stage runner at the start of each attempt,
  in a `replay_inputs` table keyed by attempt.
- Replay adds a worktree of the project at the start SHA and one of the framework at its SHA,
  runs the stage with the recorded route, and stores the trials as children of a replay run.
- The scheduler keeps a queue in SQLite. Two tasks conflict when their `May change` or
  `Affected files` overlap, or both need a resource beyond its count in `RUN.md`.

## Alternatives Considered

- Containers per run: deferred; worktrees match what the loop already supports.
- Grading with an LLM judge: rejected for v1, graders must be deterministic.

## Affected Components

`spl/`, `spl/evals/`, `templates/RUN.md` (Resources), `README.md`.

## API and Data Contracts

- `spl eval run <id> [--fixture go|python|typescript] [--trials N] [--paid]`
- `spl replay <attempt> [--trials N] [--route <tool,model,effort>] [--paid]`
- `spl run <feature-dir>… [--max-parallel N]`, `spl cancel <run>`

## Failure Scenarios

- A trial leaves a worktree behind after a crash: `spl gc` lists and removes worktrees whose run
  has ended.
- The framework SHA of an attempt is gone: the replay stops and says so.
- A queued task waits forever on a resource: the queue shows what it waits on.

## Test Strategy

- Everything runs with the simulated agent in CI, including the three evals, whose expected
  verdicts are known.
- A cancellation test with two runs, checked through process lists and lock files.

## Risks

- Disk use of worktrees: one per trial, removed at the end unless `--keep`.
- Real agents are not deterministic: replays compare distributions, so they show sample sizes.

## Migration and Rollback

New tables only. Removing `spl/evals/` removes the evals.

## Out of Scope

Semantic retrieval and Neo4j, the web UI, remote executors beyond the guard.

## Definition of Done

All tasks ticked and every demo of the release check in `docs/terminal-roadmap.md` shown.
