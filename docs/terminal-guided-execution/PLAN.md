# Terminal: guided execution and decisions

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

With phase 1 a developer sees where a feature stands but still copies prompts into an agent,
picks the tool and model by hand, and edits `Status` and `Decision` fields in Markdown. This
phase lets them press Continue: `spl` runs the next stage with the routed tool, shows it live,
explains how to recover, and writes the person's decisions safely.

`docs/terminal-diffs-metrics` is merged. Before the first task, a person does the steps under
[Before phase 2](../terminal-roadmap.md#before-phase-2-prerequisites-a-person-does).

This plan was approved on 2026-12-25 and amended on 2026-12-27, for the workspace and the recovery of
[phase 2.5](../terminal-workspace/PLAN.md). [Amendments](#amendments) lists what changed.

## Requirements

- Every stage runs through an adapter; stages 2, 3 and 6 only through `ralph.sh`.
- The session text comes from the framework's own `session_text`, never from a copy in Go.
- Routing is decided in Go and used by a local adapter that reads `PL_STAGE` and `PL_TASK`.
- A decision is written only on a key pressed by a person in an interactive terminal.
- The CLI and the TUI use the same resolver for the route and the same service for sessions.
- A person answers the questions of an agent inside `spl`, if the adapter supports it.

## Acceptance Criteria

- AC-01: In a repository without `PROJECT.md`, `spl init` runs project-discovery, then shows the
  new file and its commands for approval.
- AC-02: `spl feature new <slug>` makes the branch and the feature directory under `Features`,
  and refuses on a protected branch or with uncommitted changes.
- AC-03: Continue runs Requirements and Plan in one conversation inside `spl`, turn by turn, which ends
  when stage 1 has written `PLAN.md` and `TASKS.md`. Stage 1 starts only after a person approved the
  requirements with a key. Every later stage starts a fresh session.
- AC-04: The route of a session is resolved by task override, then risk rule, then stage rule,
  then user default. The preview names the tool, model, effort and the rule that chose each of them,
  and the fallback candidates in their order. `--agent` on the command line comes before all rules.
- AC-05: An option that the chosen adapter does not support stops before any session starts. `spl` never
  takes another tool or model instead.
- AC-06: Logs stream while a session runs, and every outcome shows what to do next. A key of its own
  cancels the session, after one question. Escape only goes back, and leaving a screen never stops a
  session.
- AC-07: Approving the requirements, a plan or `PROJECT.md`, deciding a finding or a learning, and
  approving fix tasks are one key each. The write is atomic, refused if the file changed since it was
  shown, validated with `scripts/artifacts.sh`, and its commit has only the files that were shown for the
  decision.
- AC-08: A finding can be decided while its diff is on the screen.
- AC-09: `ralph.sh` still runs without `spl`, and the adapters still run without the new
  variables.
- AC-10: `spl loop` learns what the loop does from its events, and not from a text that a session can
  print too. Without `PL_EVENTS_FILE`, `ralph.sh` prints the same and ends with the same exit codes
  as before.
- AC-11: An adapter says which models, efforts and kinds of sessions it supports, without starting a
  session. An older adapter of a project works as before, and `spl` never tries out what it can do.
- AC-12: What a session does arrives as the same events for every tool: start, output, tool activity,
  waiting for an answer, usage, interruption and end, with the cause of a failure if the tool gives it.
- AC-13: One service starts, shows, answers and stops the sessions of `spl`, for the CLI and the TUI. Only
  one of them writes in a worktree at a time.
- AC-14: The feature request, the requirements, and every version of a plan that a person approved, sent
  back or rejected are in Git. Only an approved plan runs.
- AC-15: Each attempt has the tool, model and effort that were asked for and those that the tool
  reported, apart from each other. What nobody reported is unknown.

## Business Invariants

- Only a person decides. `spl` refuses to write a decision when `PL_TASK` or `PL_STAGE` is set,
  or stdin is not a terminal.
- `spl` never pushes, merges or rewrites history. Decision commits are local.
- No session runs with a route that the preview did not show. The preview shows all candidates.
- What an agent says is information. Only the checks of the framework and valid artifacts show that
  something succeeded, and only a key of a person approves.
- `spl` commits only files that a person has just confirmed on the screen.

## Existing Architecture

- `ralph.sh` runs stages 2, 3 and 6. Nothing runs 0, 1, 4, 5, 7, 8 or 9 today.
- `scripts/loop/prompt.sh` builds the text of a session from `production-line.md`, the prompt
  and its skills. Stage 4 writes `REVIEW.md` only "in direct-write mode".
- `spl loop` reads the lines that `ralph.sh` prints for a person. A session can print the same lines,
  and DONE and LIMIT both exit 0.
- The adapters run headless: `claude -p` and `codex exec`. They get `PL_TASK`, `PL_STAGE` and
  `PL_ALLOWED_COMMANDS`, and the arguments after `--`.
- Risk exists only on tasks.
- Stage 0 answers in the chat, and stage 1 commits nothing. So the approved requirements and a plan that
  was sent back are in no file and in no commit.
- `spl usage <tool>` already starts the agent for an adapter and reads what it prints for programs.

## Proposed Design

- `scripts/session-text.sh <feature-dir> <task or -> <stage>` prints `session_text`, so Go never
  rebuilds prompts.
- Adapter contract v2. An adapter that has it says so in a comment line of its own,
  `# production-line-adapter: 2`. Only then does `spl` set the variables below: an older adapter would
  ignore `PL_DRY_RUN` and start a real session.

  | Variable | Meaning |
  | --- | --- |
  | `PL_MODEL`, `PL_EFFORT` | What the route asks for |
  | `PL_CAPABILITIES=1` | Print what the tool supports as `key: value` lines, and start nothing |
  | `PL_DRY_RUN=1` | Print the command and exit 0, or exit 64 with `unsupported: <option>` |
  | `PL_INTERACTIVE=turn` | One turn of a conversation: the message is on stdin, and the turn ends with the agent |
  | `PL_INTERACTIVE=screen` | The agent uses the terminal itself |
  | `PL_RESUME=<id>` | Go on with this session of the tool |
  | `PL_SESSION_FILE` | Append the events of the session there |

  The preview is the adapter's own dry run, so what the preview shows is what runs. The capabilities are
  `installed`, `models`, `efforts`, `interactive` (`turn`, `screen` or `none`), `resume`, `tokens` and `cost`.
  `installed` only looks for the program and does not run it. `models: any` means that the tool has no list,
  and then only the tool itself can refuse a name.
- Events of a session: `spl usage <tool>` also translates what the tool prints into lines of JSON, and the
  adapter passes the file on as it does with `PL_USAGE_FILE`. The agent does not get the variable.

  ```json
  {"v":1,"event":"started","session":"<id of the tool>","model":"…"}
  {"v":1,"event":"output","text":"…"}
  {"v":1,"event":"tool","name":"…","state":"started"}
  {"v":1,"event":"waiting","text":"…"}
  {"v":1,"event":"usage","tokens_in":1,"tokens_out":1}
  {"v":1,"event":"ended","cause":"quota","text":"…"}
  ```

  `cause` is `none`, `quota`, `rate_limit`, `outage`, `context`, `auth`, `cancelled` or `unknown`. It is
  `unknown` unless the tool says it in a field or in a text that `spl/internal/agents` knows. A failed test
  is no cause of a session.
- One session service, `spl/internal/session`: it starts a stage or a turn with its route, passes on its
  events, takes the answer of the person, and stops all its processes. The loop is one of the things that
  it runs. Phase 2.5 adds checkpoints and recovery to it.
- `.production-line/RUN.md`, committed, read only by `spl`:

  ```markdown
  ## Routing

  - Planning: claude, <model>, high
  - Risk High: claude, <model>, high; codex, <model>, high
  - Stage 4-review: codex, <model>, high
  - Stage 2-test: codex, -, medium

  ## Resources

  - postgres: 1
  ```

  A task may add `Route: <tool>, <model>, <effort>` in `TASKS.md`. The user default is in
  `~/.config/spl/config.toml`, as `default` under `[route]`, in the same form. A stage without a task takes
  the highest `Risk` of the feature's open tasks.
- After `;` come the fallback candidates, in their order. Phase 2 resolves and shows them, and always runs
  the first. Only the recovery of phase 2.5 can take another one.
- The first rule that applies chooses the tool. `-` leaves the model or the effort to the next rule that
  applies and has the same tool, and else to the tool. A value never moves to another tool.
- `Planning` is the one route of stages 0 and 1, because they share a conversation. A rule for only one of
  them is refused unless both have the same route, and the message names the two lines.
- The command line. With `--agent`, that adapter and the arguments after `--` go to every session and no
  rule counts, as today. Without `--agent`, arguments after `--` are refused if the routes need more
  than one tool, or if the arguments set the model or effort that a route sets too. Without `RUN.md`,
  a `Route` or a user default, everything is as today, also `$PRODUCTION_LINE_AGENT`. With one of them, the
  variable counts only for a session that no rule applies to.

```go
type Route struct {
    Tool, Model, Effort             string
    Rule                            string // "task T03", "risk High", "stage 4-review", "user default"
    ModelRule, EffortRule           string // the rule that each value comes from, empty for the tool itself
}

// Resolve returns the candidates in their order. The first one runs.
func Resolve(task *artifacts.Task, stage string, run RunFile, user UserConfig) ([]Route, error)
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
  A decision on a plan commits `PLAN.md` and `TASKS.md` together, because the loop needs both.
- Requirements and versions of a plan. `templates/REQUIREMENTS.md` has a status, the request in the words
  of the person, and what stage 0 works out. Stage 0 writes it only in direct-write mode, as stage 4
  does with its report, so the manual way stays as it is. `spl` writes the request into it and refuses a
  session that changed the request.

  | The person | Status after it | Commit |
  | --- | --- | --- |
  | Approves the requirements | `APPROVED` | `REQUIREMENTS.md` |
  | Asks for changes to the requirements | `PROPOSED` | `REQUIREMENTS.md`, with the feedback in the message |
  | Approves the plan | `APPROVED` | `PLAN.md`, `TASKS.md` |
  | Asks for changes to the plan | `PROPOSED` | `PLAN.md`, `TASKS.md`, with the feedback in the message |
  | Rejects either | `REJECTED` | The same files, with the reason in the message |

  The commits of these files are the versions. `REJECTED` is a decision of a person, like the one of a
  finding. After it the next action is to plan again, and only stage 0 or 1 sets it back to `PROPOSED`.

## Alternatives Considered

- Routing rules in `PROJECT.md`: rejected, every routing change would reset its approval, which
  approves commands, not cost.
- Building prompts in Go: rejected, two copies drift.
- Events on stdout or on an inherited file descriptor: rejected, a session could write there too.
- An interactive mode outside the adapters: rejected, what depends on one agent stays in
  `adapters/`.
- The terminal of the agent embedded in `spl`: rejected by the person on 2026-12-27. It needs one more
  library, and `spl` could not reliably tell when the agent waits for an answer. Turn by turn needs only the
  resume by ID that both tools document. The agent's own screen stays for adapters without `turn`.
- Plan versions and requirements in the database: rejected by the person on 2026-12-27, because they would
  be lost with the clone and are decisions of the workflow.
- A default route for the project, as in issue #51: left out, because the order of the rules is fixed and a
  rule for each stage says the same.

## Affected Components

`spl/`, `scripts/session-text.sh` (new), `scripts/ralph.sh`,
`scripts/loop/`, `adapters/`, `templates/TASKS.md`, `templates/RUN.md` and
`templates/REQUIREMENTS.md` (new), `scripts/artifacts.sh`, `production-line.md`,
`prompts/0-requirements.md`, `prompts/1-plan.md`, `examples/`, `README.md`.

## API and Data Contracts

- `spl init`, `spl feature new <slug>`, `spl continue [feature-dir]`, `spl route preview
  --stage <stage> [--task <id>]`, `spl route resolve --format env`, `spl decide <file> <id>
  <status>` (interactive terminal only).
- Adapter variables above; exit 64 means unsupported option. A line of an adapter's capabilities or of a
  session's events that `spl` does not know is left out.
- `~/.config/spl/config.toml`, read with `github.com/pelletier/go-toml/v2`, which a person adds.
- Stage 2 may add empty functions and types in the packages `agents`, `app`, `artifacts`, `gitx`, `loop`,
  `project`, `route`, `session`, `store`, `testagent`, `tui` and `workflow` of `spl/internal/`, and in
  `spl/cmd/`, for every task of this phase, as in phase 1.
- `PL_EVENTS_FILE` and the events above. A new field keeps the version. Another meaning of a field, or
  an event that goes away, gets a new one.

## Failure Scenarios

- The person edits `REVIEW.md` while the decision screen is open: the write is refused and the
  screen reloads.
- `artifacts.sh` fails after the write: the file is restored and the problems are shown.
- The conversation ends without `PLAN.md`: Continue stays on Plan and says what is missing. Without approved
  requirements it stays on Requirements.
- A session of stage 0 or 1 changes another file than its own: the attempt fails, and the screen names the
  files. Nothing is committed.
- A route names a tool without an adapter: the preview stops with the name.
- The events end without an `end`, or in the middle of a line: the outcome is UNKNOWN, never DONE. An
  event that `spl` does not know is stored as `log`.
- The loop cannot write its events: it goes on without them and prints a warning.

## Test Strategy

- `spl/cmd/spl-fake-agent` plays every stage with prepared files, and the conversation, an interruption, and
  each cause of a failure from a script, so Continue runs end to end on the three fixtures in CI. It is not
  under `Test paths`, so stage 3 can build it.
- Shell tests for `session-text.sh` and the adapter contract, in `tests/`.
- Go tests for routing precedence with one case per rule and per tie.

## Risks

- The interactive flags of each agent CLI change: the dry run tests each adapter's command line.
- Codex documents no field for a used-up quota, only a text. `spl/internal/agents` keeps the known texts in one
  table with their source. Any other text is `unknown`, never a guess.
- The conversation was never tried with a real agent. That needs a session that the person allows.
- A decision commit could include staged files of the person: `spl` commits with an explicit
  pathspec and refuses if other files are staged.

## Migration and Rollback

Projects without `RUN.md` use the user default. Removing `spl` leaves valid artifacts.

## Out of Scope

Evals, replay, parallel runs, the web UI.

## Definition of Done

All tasks ticked, the cross-tool demo works, and Continue ends DONE on the three fixtures with the
simulated agent.

## Defaults to confirm

These are proposals, and not among the five choices of 2026-12-27. Approving the plan confirms them, unless
the person names others.

- `x` cancels a session, after one question. While a session runs, `q` asks if it should be cancelled.
- Stage 2 may add empty functions and types in the packages under API and Data Contracts, for every task of
  this phase. This was allowed for phase 1 only.
- The name reported by the tool counts in the filter by model, which settles the deferred finding R-007.

## Amendments

2026-12-27, after the brief of the person for an integrated workspace. The person chose the five options that
shape it. IDs stay as they are. The order in `TASKS.md` is the order of work: T16, T17 and T18 are new, T15
stands before T17 now, and T09 before T08.

| Criterion | What changed |
| --- | --- |
| AC-03 | A conversation inside `spl`, and stage 1 only after the requirements were approved with a key |
| AC-04 | Fallback candidates in the preview, a rule for each value, and `--agent` before all rules |
| AC-05 | `spl` never takes another tool or model instead |
| AC-06 | A key of its own cancels, and Escape only goes back |
| AC-07 | The requirements too, and a commit has all files that were shown for the decision |
| AC-11 to AC-15 | New: capabilities, events of a session, one session service, requirements and versions of a plan in Git, and what was asked for apart from what was reported |

Under API and Data Contracts, the permission for stage 2 to add empty functions and types is new.

| Task | Before | Now |
| --- | --- | --- |
| T02 | `PL_INTERACTIVE=1` | Capabilities, one turn or the agent's screen, resume, and a line that says that the adapter has the contract |
| T03, T04 | One route for each rule | Ordered candidates, one route for planning, `-` for a value, and the command line first |
| T05 | Records the route. `spl loop` always uses it | Also what was asked for and what the tool reported, for issue #51 and R-007. `spl loop` uses it only if there is a route |
| T06 | Plays the stages | Also questions, interruptions and quota errors |
| T07 | | Uses the session service. Depends on T17 too |
| T08 | The app steps aside for the agent, and gets the texts of both stages at once | A conversation inside `spl`. Stage 1 is sent after the approval. Depends on T09 and T18 too |
| T09 | Commits only the file with the decision | A plan with its `TASKS.md`, a request for changes, and a rejection. Depends on T18 |
| T11 | | Asks for the request, with which T08 starts. Depends on T08 too |
| T12 | Escape cancels | A key of its own cancels. A recovery text for committed tests of an interrupted stage 2. Uses the events of T15. Depends on T15 and T17 too |
| T13 | | Uses the events of T15. Depends on T15 too |
| T15 | | Only its place: before T17 |
| T16, T17, T18 | | New |
| T01, T10, T14 | | No change |
