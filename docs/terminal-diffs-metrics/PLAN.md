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
- AC-07: The metrics view filters by feature, risk, stage and model. It shows the sample size,
  first-pass rate, median and p95 duration and cost per accepted task, and opens the evidence of
  any attempt. An expected Red is counted apart from a failed run. Metrics export to JSON and CSV.
- AC-08: `.production-line/check.sh` passes, and `ralph.sh` works on the fixtures without `spl`.

## Business Invariants

- `spl` never writes an artifact in this phase, never commits, never pushes.
- Git and the Markdown files win over the database. The database only adds history.
- A missing value is never 0.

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
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL,         -- loop | stage | eval | replay
  feature TEXT NOT NULL, branch TEXT NOT NULL, worktree TEXT NOT NULL,
  start_sha TEXT NOT NULL, end_sha TEXT, framework_sha TEXT,
  adapter TEXT NOT NULL, args TEXT,                    -- redacted
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,                                        -- DONE LIMIT FAILED USAGE CANCELLED UNKNOWN
  result_line TEXT, exit_code INTEGER, parent_run_id INTEGER REFERENCES runs(id));
CREATE TABLE attempts (
  id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES runs(id),
  task TEXT, stage TEXT NOT NULL, attempt INTEGER NOT NULL, risk TEXT,
  before_sha TEXT NOT NULL, after_sha TEXT,
  tool TEXT, model TEXT, effort TEXT, route_rule TEXT,
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT,              -- accepted red_valid red_rejected failed cancelled timeout
  reason TEXT, tokens_in INTEGER, tokens_out INTEGER, cost_usd REAL, log_path TEXT);
CREATE TABLE events (id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL, attempt_id INTEGER,
  at TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL);
CREATE TABLE red_verdicts (attempt_id INTEGER PRIMARY KEY, valid INTEGER NOT NULL,
  reasons TEXT, evidence TEXT NOT NULL);
CREATE TABLE interventions (id INTEGER PRIMARY KEY, feature TEXT NOT NULL, at TEXT NOT NULL,
  kind TEXT NOT NULL, sha TEXT, note TEXT); -- manual_commit restart decision cancel
CREATE VIRTUAL TABLE search USING fts5(feature, kind, ref, body);
```

## Alternatives Considered

- go-git instead of the git CLI: rejected, the scripts use the CLI and must agree with spl.
- A cgo SQLite driver: rejected, it makes install harder for no gain at this size.
- Parsing the agent output in `ralph.sh`: rejected, the loop stays agent-agnostic.
- Waiting for phase 2 to record runs: rejected, metrics need history from the first build, so
  this phase ships a thin `spl loop` wrapper.

## Affected Components

`spl/` (new), `adapters/claude.sh`, `adapters/codex.sh` and `tests/adapters_test.sh` (usage
file only), `README.md`.

## API and Data Contracts

- `spl status [--json] [feature-dir]`, `spl diff <from> <to>`, `spl loop <feature-dir> [max]
  [-- args]`, `spl metrics [--feature --risk --stage --model] [--export json|csv]`,
  `spl import <feature-dir>`.
- Adapter: if `PL_USAGE_FILE` is set, the adapter appends one line of JSON per session:
  `{"task","stage","tool","model","tokens_in","tokens_out","cost_usd"}`, with null for unknown.
  Without it, nothing changes.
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
