# Terminal: diffs and metrics

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

A developer runs the production line from Bash and Markdown. To know what to do next they read
`TASKS.md`, `REVIEW.md` and `git log` by hand, compare SHAs by hand, and nothing records how
runs went. This phase ships the first usable `spl` build: where the feature stands, diffs between
the points that matter, and a record of every run with metrics on top of it.

Starts after the prerequisites in `docs/terminal-roadmap.md` are done.

## Requirements

- Read state only from Git and the Markdown artifacts that `PROJECT.md` locates.
- Run `scripts/ralph.sh` unchanged and record what it does.
- Keep every decision in Go services under `spl/internal/`, which the CLI and the TUI call.

## Acceptance Criteria

- AC-01: `spl status` and the TUI home show the project, branch, feature, next action and
  blockers, for features under `.production-line/features` and under `docs/`.
- AC-02: Every screen works at 60 columns and 20 rows, and every action has a key.
- AC-03: The diff compares any two of: merge base, reviewed commit, each fix commit, HEAD and the
  worktree. It has unified and side-by-side views, syntax highlighting, file and hunk navigation,
  search and a whitespace toggle.
- AC-04: From a finding, one key opens the diff at its line. A finding is stale when its file
  changed after the reviewed commit, and the view says so.
- AC-05: A loop started with `spl loop` records the run, and for each session the task, stage,
  attempt, revisions before and after, adapter, model, effort, start, end and outcome. The
  outcome is read from the last line of `ralph.sh`, not from its exit code: `DONE`, `LIMIT`,
  `FAILED`, `USAGE`, `CANCELLED` or `UNKNOWN`.
- AC-06: Retries, human interventions, tokens and cost are recorded when they are known. Unknown
  is stored as NULL and shown as unknown, never as 0. Secrets are redacted from stored logs.
  A cost says if it was reported or estimated. An intervention says if it was an explicit decision
  or is inferred, and what shows it.
- AC-07: The metrics view filters by feature, risk, stage and model. It shows the sample size,
  first-pass rate, median and p95 duration and cost per accepted task, and opens the evidence of
  any attempt. An expected Red is counted apart from a failed run. A total with unknown costs is
  marked as partial, and explicit decisions are counted apart from inferred interventions. Metrics
  export to JSON and CSV, with the same figures as on the screen.
- AC-08: `.production-line/check.sh` passes, and `ralph.sh` works on the fixtures without `spl`.

## Business Invariants

- `spl` never writes an artifact in this phase, never commits, never pushes.
- Git and the Markdown files win over the database. The database only adds history.
- A missing value is never 0.
- Costs are added as whole numbers, so a total never depends on rounding.

## Existing Architecture

- `scripts/lib.sh` finds `PROJECT.md` in `$PRODUCTION_LINE_DIR`, `.production-line/`, `docs/`.
- `ralph.sh` prints `== <task> <stage>` before a session, `ralph: <task>: red is valid|red is not
  valid: <evidence>` after a verdict, `ralph: warning: …`, `ralph: finished <task>: <shas>`, and
  the result last. DONE and LIMIT exit 0, FAILED exits 1. A usage error exits 1 with
  `ralph: <problem>` and no FAILED. A killed loop prints nothing.
- The Red evidence is `production-line-red/<feature>-<task>` in the Git directory, replaced by the
  next verdict. The loop state is `production-line.<hash>` and the lock `production-line.lock`.
- Commits of a session carry `Production-Line: <feature>/<task> <test|build|fix>`.
- `REVIEW.md` has `Merge base` and `Reviewed commit`, and each finding `File: path:line` at the
  reviewed commit.

## Proposed Design

```text
spl/
  cmd/spl/            CLI and TUI entry
  internal/project/   PROJECT.md: location and settings, same rules as lib.sh
  internal/artifacts/ PLAN, TASKS, REVIEW, VERIFICATION, LEARNINGS (read only here)
  internal/gitx/      git CLI wrapper: no go-git, so behavior matches the scripts
  internal/workflow/  next action and blockers
  internal/diffs/     revision points, hunks, line mapping, stale findings
  internal/loop/      runs ralph.sh, parses its lines into events
  internal/store/     SQLite: runs, attempts, events, red verdicts, interventions
  internal/metrics/   aggregates and export
  internal/redact/    secret redaction
  internal/agents/    per-tool usage parsers
  internal/app/       the facade that CLI, TUI and the future web UI call
  internal/tui/       Bubble Tea models, Lip Gloss styles: no workflow logic
```

```go
type NextAction struct {
    Stage    string    // "2-test", "4-review", "decide", ""
    Task     string    // "T03", "FIX-001", ""
    Reason   string    // why this is next, with the file and line it came from
    Blockers []Blocker // what stops it: unapproved plan, dirty tree, lock held, failed session
}

func (s *Service) Next(ctx context.Context, feature string) (NextAction, error)
```

The database is `<git common dir>/spl/spl.db` (modernc.org/sqlite, no cgo, WAL), shared by
worktrees and never committed. Logs are files beside it with mode 0600, redacted before writing.

```sql
CREATE TABLE runs (
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL,         -- loop | stage | eval | replay | import
  feature TEXT NOT NULL, branch TEXT NOT NULL, worktree TEXT NOT NULL,
  start_sha TEXT NOT NULL, end_sha TEXT, framework_sha TEXT,
  adapter TEXT,                                        -- NULL only for an import
  args TEXT,                                           -- redacted
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,                                        -- DONE LIMIT FAILED USAGE CANCELLED UNKNOWN
  result_line TEXT, exit_code INTEGER, parent_run_id INTEGER REFERENCES runs(id));
CREATE TABLE attempts (
  id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES runs(id),
  feature TEXT NOT NULL DEFAULT '',                    -- the one of the run
  task TEXT, stage TEXT NOT NULL, attempt INTEGER NOT NULL, risk TEXT,
  before_sha TEXT NOT NULL, after_sha TEXT,
  tool TEXT, model TEXT, effort TEXT, route_rule TEXT,
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,              -- accepted red_valid red_rejected failed cancelled timeout
  reason TEXT, tokens_in INTEGER, tokens_out INTEGER, log_path TEXT,
  cost_nanousd INTEGER CHECK (cost_nanousd >= 0),      -- billionths of a US dollar
  cost_source TEXT                                     -- reported | estimated
    CHECK ((cost_source IS NULL) = (cost_nanousd IS NULL)));
CREATE UNIQUE INDEX one_number ON attempts (feature, coalesce(task, ''), stage, attempt);
CREATE TABLE events (id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL, attempt_id INTEGER,
  at TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL);
CREATE TABLE red_verdicts (attempt_id INTEGER PRIMARY KEY, valid INTEGER NOT NULL,
  reasons TEXT, evidence TEXT NOT NULL);
CREATE TABLE interventions (id INTEGER PRIMARY KEY, feature TEXT NOT NULL, at TEXT NOT NULL,
  kind TEXT NOT NULL,        -- manual_commit restart decision cancel
  source TEXT NOT NULL,      -- explicit | inferred
  evidence TEXT NOT NULL,    -- what shows it, redacted
  ref TEXT NOT NULL,         -- the commit, run or decision that it is about
  sha TEXT, UNIQUE (feature, kind, ref));
CREATE VIRTUAL TABLE search USING fts5(feature, kind, ref, body);
```

Migration 1 made the first version of this schema (T11). Migration 2 brings it to the one above, and
only T20 writes it. It changes columns in place, so the runs and attempts of a database that is in use
stay. No spl has stored a cost or an intervention yet.

A cost is a whole number of billionths of a US dollar. The decimal that a tool prints is read as text
and rounded once, half up. `reported` is what the provider says that it charged. `estimated` is worked
out from tokens and prices, also if the tool does that itself. A cost that nobody gives is NULL, and a
known zero is 0.

An intervention is `explicit` only if a commit without a trailer of a session sets a value that only
a person may set: `APPROVED`, `REJECTED` or `DEFERRED`, or if it approves new fix tasks in `spl`, which
its trailer `Fixes-Approved` says. A commit without a trailer, a restart and a cancel can also come from
a program, so they are `inferred`. The same event is stored once, also if spl reads it again.

An import records the decisions too, because no later run finds them once the branch is merged. It leaves
a manual commit to the next run.

A task counts in the first-pass rate only if spl recorded one of its sessions, and in the cost per task
only if an import has none of them. A task that is partly imported counts in the rate, but never as
passed, because a session that failed can be missing. What spl recorded of its costs stays in the total.
An imported session of a task that is not finished makes the cost per task partial. The screen and the
exports say how many tasks are left out. One limit stays: a session without spl that committed nothing
leaves no trace in Git, so a task that spl then does can count as passed although it failed before.

## Alternatives Considered

- go-git instead of the git CLI: rejected, the scripts use the CLI and must agree with spl.
- A cgo SQLite driver: rejected, it makes install harder for no gain at this size.
- Parsing the agent output in `ralph.sh`: rejected, the loop stays agent-agnostic.
- Waiting for phase 2 to record runs: rejected, metrics need history from the first build, so
  this phase ships a thin `spl loop` wrapper.
- Costs as floating point numbers: rejected, ten times 0.1 is not 1, and the screen and an export could
  differ.
- Counting every commit without a trailer as a person's: rejected, a program makes such commits too.

## Affected Components

`spl/` (new), `adapters/claude.sh`, `adapters/codex.sh` and `tests/adapters_test.sh` (usage
file only), `README.md`.

## API and Data Contracts

- `spl status [--json] [feature-dir]`, `spl diff <from> <to>`, `spl loop <feature-dir> [max]
  [-- args]`, `spl metrics [--feature --risk --stage --model] [--export json|csv]`,
  `spl import <feature-dir>`.
- Adapter: if `PL_USAGE_FILE` is set, the adapter appends one line of JSON per session:
  `{"task","stage","tool","model","tokens_in","tokens_out","cost_usd","cost_source"}`, with null for
  unknown. `cost_source` is `reported` or `estimated`, and null if `cost_usd` is. Without the
  variable, nothing changes.
- Stage 2 may add empty functions and types in any package listed under Proposed Design, for every
  task of this phase.
- `spl` uses the framework in `SPL_FRAMEWORK_DIR` if it is set, else the clone that it was built
  from. A directory without `scripts/ralph.sh` is an error.

## Failure Scenarios

- `ralph.sh` is killed: no last line, outcome `UNKNOWN`, the open attempt ends `failed` with
  reason `no result line`.
- The database is locked or corrupt: `spl status` and diffs still work, metrics say why not.
- A finding has no `File` line or a path that no longer exists: shown, not jumpable, marked stale.
- Two `spl loop` in one worktree: the second one gets the loop's own lock error, recorded as
  FAILED.

## Test Strategy

- Go unit tests for every parser, table-driven, with the three fixtures as golden inputs.
- Integration tests build a throwaway repository from the fixtures and run `ralph.sh` with
  `tests/fixtures/agent.sh`: never a real agent.
- TUI tests with teatest golden files at 60x20 and 120x40.
- A test compares `spl`'s reading of each fixture with `scripts/artifacts.sh` and `lib.sh`.

## Risks

- The loop's messages change: the parser keeps a table of the known lines and records anything
  else as `log`, and a test runs the real `ralph.sh`, so a change breaks the build, not the data.
- Usage formats of agent CLIs change between versions: tokens and cost go NULL, nothing else
  breaks.

## Migration and Rollback

Nothing migrates. Remove `spl/` and the usage lines of the adapters to roll back.

## Out of Scope

Writing artifacts or decisions, routing, running stages other than through `ralph.sh`, the web UI.

## Definition of Done

All tasks ticked, `.production-line/check.sh` passes, and the stale-review demo of the release
check works on the Go fixture.
