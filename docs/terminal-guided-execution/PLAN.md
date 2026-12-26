# Terminal: guided execution and decisions

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

With phase 1 a developer sees where a feature stands but still copies prompts into an agent,
picks the tool and model by hand, and edits `Status` and `Decision` fields in Markdown. This
phase lets them press Continue: `spl` runs the next stage with the routed tool, shows it live,
explains how to recover, and writes the person's decisions safely.

Starts after `docs/terminal-diffs-metrics` is merged.

## Requirements

- Every stage runs through an adapter; stages 2, 3 and 6 only through `ralph.sh`.
- The session text comes from the framework's own `session_text`, never from a copy in Go.
- Routing is decided in Go and used by a local adapter that reads `PL_STAGE` and `PL_TASK`.
- A decision is written only on a key pressed by a person in an interactive terminal.

## Acceptance Criteria

- AC-01: In a repository without `PROJECT.md`, `spl init` runs project-discovery, then shows the
  new file and its commands for approval.
- AC-02: `spl feature new <slug>` makes the branch and the feature directory under `Features`,
  and refuses on a protected branch or with uncommitted changes.
- AC-03: Continue runs Requirements and Plan in one interactive session, which ends when stage 1
  has written `PLAN.md` and `TASKS.md`. Every later stage starts a fresh session.
- AC-04: The route of a session is resolved by task override, then risk rule, then stage rule,
  then user default. The preview names the tool, model, effort and the rule that chose them.
- AC-05: An option that the chosen adapter does not support stops before any session starts.
- AC-06: Logs stream while a session runs, Escape cancels it, and every outcome shows what to do
  next.
- AC-07: Approving a plan or `PROJECT.md`, deciding a finding or a learning, and approving fix
  tasks are one key each. The write is atomic, refused if the file changed since it was shown,
  validated with `scripts/artifacts.sh` and committed alone.
- AC-08: A finding can be decided while its diff is on the screen.
- AC-09: `ralph.sh` still runs without `spl`, and the adapters still run without the new
  variables.
- AC-10: `spl loop` learns what the loop does from its events, and not from a text that a session can
  print too. Without `PL_EVENTS_FILE`, `ralph.sh` prints the same and ends with the same exit codes
  as before.

## Business Invariants

- Only a person decides. `spl` refuses to write a decision when `PL_TASK` or `PL_STAGE` is set,
  or stdin is not a terminal.
- `spl` never pushes, merges or rewrites history. Decision commits are local.
- No session runs with a route that the preview did not show.

## Existing Architecture

- `ralph.sh` runs stages 2, 3 and 6. Nothing runs 0, 1, 4, 5, 7, 8 or 9 today.
- `scripts/loop/prompt.sh` builds the text of a session from `production-line.md`, the prompt
  and its skills. Stage 4 writes `REVIEW.md` only "in direct-write mode".
- `spl loop` reads the lines that `ralph.sh` prints for a person. A session can print the same lines,
  and DONE and LIMIT both exit 0.
- The adapters run headless: `claude -p` and `codex exec`. They get `PL_TASK`, `PL_STAGE` and
  `PL_ALLOWED_COMMANDS`, and the arguments after `--`.
- Risk exists only on tasks.

## Proposed Design

- `scripts/session-text.sh <feature-dir> <task or -> <stage>` prints `session_text`, so Go never
  rebuilds prompts.
- Adapter contract v2, all optional: `PL_MODEL`, `PL_EFFORT`, `PL_INTERACTIVE=1` (a session the
  person talks to), `PL_DRY_RUN=1` (print the command and exit 0, or exit 64 with
  `unsupported: <option>`). The preview is the adapter's own dry run, so what the preview shows
  is what runs.
- `.production-line/RUN.md`, committed, read only by `spl`:

  ```markdown
  ## Routing

  - Risk High: claude, <model>, high
  - Stage 4-review: codex, <model>, high
  - Stage 2-test: codex, <model>, medium

  ## Resources

  - postgres: 1
  ```

  A task may add `Route: <tool>, <model>, <effort>` in `TASKS.md`. The user default is in
  `~/.config/spl/config.toml`. A stage without a task takes the highest `Risk` of the feature's
  open tasks.

```go
type Route struct {
    Tool, Model, Effort string
    Rule string // "task T03", "risk High", "stage 4-review", "user default"
}

func Resolve(task *artifacts.Task, stage string, run RunFile, user UserConfig) (Route, error)
```

- `adapters/route.sh` calls `spl route resolve --format env`, then runs `adapters/<tool>.sh`
  with `PL_MODEL` and `PL_EFFORT`. `ralph.sh --agent route` needs no change.
- Events of the loop: if `PL_EVENTS_FILE` is set, `ralph.sh` appends one line of JSON to that file for
  each event, and still prints what it prints today. It takes the variable out of its environment
  first, so that no session, check or test gets it.

  ```json
  {"v":1,"event":"start","feature":"docs/tips","sha":"…"}
  {"v":1,"event":"session","task":"T01","stage":"2-test","sha":"…"}
  {"v":1,"event":"red","task":"T01","valid":false,"reason":"…","evidence":"<path>"}
  {"v":1,"event":"accepted","task":"T01","stage":"3-build","sha":"…"}
  {"v":1,"event":"warning","text":"…"}
  {"v":1,"event":"end","outcome":"FAILED","task":"T01","stage":"3-build","reason":"…","sha":"…"}
  ```

  `outcome` is DONE, LIMIT, FAILED, CANCELLED or USAGE. A usage error has only its `end`.
- `spl loop` makes the file beside its logs, with mode 0600, and removes it after the run. If its first
  whole line is version 1, only the file counts, and the output is shown and logged but not read.
  If there is no such line, for example with an older framework or another version, `spl` reads the
  output as in phase 1. It never uses both, so nothing is stored twice.
- Decisions: read the file and its blob hash, change one field, write to a temporary file in
  the same directory, compare the hash again, rename, run `scripts/artifacts.sh <feature-dir>`,
  restore on failure, else `git commit` that file alone with `docs: approve <what> of <feature>`.

## Alternatives Considered

- Routing rules in `PROJECT.md`: rejected, every routing change would reset its approval, which
  approves commands, not cost.
- Building prompts in Go: rejected, two copies drift.
- Events on stdout or on an inherited file descriptor: rejected, a session could write there too.
- An interactive mode outside the adapters: rejected, what depends on one agent stays in
  `adapters/`.

## Affected Components

`spl/`, `scripts/session-text.sh` (new), `scripts/ralph.sh`,
`scripts/loop/`, `adapters/`, `templates/TASKS.md`, `templates/RUN.md`
(new), `scripts/artifacts.sh`, `README.md`.

## API and Data Contracts

- `spl init`, `spl feature new <slug>`, `spl continue [feature-dir]`, `spl route preview
  --stage <stage> [--task <id>]`, `spl route resolve --format env`, `spl decide <file> <id>
  <status>` (interactive terminal only).
- Adapter variables above; exit 64 means unsupported option.
- `PL_EVENTS_FILE` and the events above. A new field keeps the version. Another meaning of a field, or
  an event that goes away, gets a new one.

## Failure Scenarios

- The person edits `REVIEW.md` while the decision screen is open: the write is refused and the
  screen reloads.
- `artifacts.sh` fails after the write: the file is restored and the problems are shown.
- The interactive session ends without `PLAN.md`: Continue stays on Requirements and says so.
- A route names a tool without an adapter: the preview stops with the name.
- The events end without an `end`, or in the middle of a line: the outcome is UNKNOWN, never DONE. An
  event that `spl` does not know is stored as `log`.
- The loop cannot write its events: it goes on without them and prints a warning.

## Test Strategy

- `spl/cmd/spl-fake-agent` plays every stage with prepared files, and the interactive session
  from a script, so Continue runs end to end on the three fixtures in CI. It is not under
  `Test paths`, so stage 3 can build it.
- Shell tests for `session-text.sh` and the adapter contract, in `tests/`.
- Go tests for routing precedence with one case per rule and per tie.

## Risks

- The interactive flags of each agent CLI change: the dry run tests each adapter's command line.
- A decision commit could include staged files of the person: `spl` commits with an explicit
  pathspec and refuses if other files are staged.

## Migration and Rollback

Projects without `RUN.md` use the user default. Removing `spl` leaves valid artifacts.

## Out of Scope

Evals, replay, parallel runs, the web UI.

## Definition of Done

All tasks ticked, the cross-tool demo works, and Continue ends DONE on the three fixtures with the
simulated agent.
