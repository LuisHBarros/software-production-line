# SPL terminal: what works and what is pending

- State: 2026-12-27, `main` at 87a2eb9, which has all of phase 1.
- Checked: each command and screen was tried on 2026-12-26 on the Go fixture, with a stub in place of the
  agent. No real agent was started.
- The plans have the details: [the roadmap](terminal-roadmap.md) links to each of them. This file only says what
  is there, what is not, and where it is planned.

Today `spl` shows where a feature stands and records what the loop does. It starts no stage outside the loop,
writes no decision and chooses no model.

| Phase | Plan | Built |
| --- | --- | --- |
| 1 Diffs and metrics | APPROVED | 20 of 20 tasks and 7 of 7 fixes, merged into `main` on 2026-12-26 |
| 2 Guided execution | APPROVED again on 2026-12-27, with [amendments](terminal-guided-execution/PLAN.md#amendments) for the workspace | 0 of 18 tasks |
| 2.5 Workspace and session recovery | [APPROVED](terminal-workspace/PLAN.md) on 2026-12-27 | 0 of 25 tasks, but [parts of it](#the-workspace-brief-and-spl-today) are there |
| 3 Evals, replay and parallel runs | PROPOSED | 0 of 10 tasks |

## What works today

| You can | With | Built by |
| --- | --- | --- |
| See the project, branch, feature, next stage or decision, and blockers | `spl`, `spl status [--json]` | T02 to T07, FIX-001 |
| Compare two of: merge base, reviewed or verified commit, a fix, HEAD, worktree. `spl diff` also takes any commit | `d`, `spl diff` | T08, T09 |
| Read a diff unified or side by side, by file and hunk, with colors, a search and spaces ignored | `d` | T09 |
| Read the findings of a review, see which are stale, and open the diff at the line | `f` | T10 |
| Run the loop as before, and record its runs, attempts, events and Red evidence | `spl loop` | T11, T12, T20 |
| Have the known kinds of secrets replaced in the database, logs and exports | `spl loop`, `spl metrics` | T13, T18 |
| See the tokens and the estimated cost of Claude Code, and the tokens of Codex | `m`, `spl metrics` | T14 |
| See retries, decisions of a person and inferred interventions | `m`, `spl metrics` | T15 |
| Filter by feature, risk, stage and model, and read the first pass rate, durations and costs | `m`, `spl metrics` | T16, T17, FIX-002, FIX-004 |
| Open an attempt with its events, Red evidence, log and diff | `m`, then `enter` | T17 |
| Export the figures and attempts | `spl metrics --export json\|csv` | T18, FIX-005 |
| Add sessions and decisions that only the commits show | `spl import` | T19 |

Every screen works with the keyboard at 60x20 and 120x40, also in tmux. `ralph.sh` works without `spl`.
[The README](../README.md#the-terminal-app) explains how to build and use it.

## How phase 1 ended

- [VERIFICATION.md](terminal-diffs-metrics/VERIFICATION.md) says APPROVE. The approved findings R-001 to R-006
  are resolved.
- Two learnings are ENFORCED, each by a Go test: L-009 compares the statuses and fields of the framework with
  those that `spl` knows, and L-010 fails for text that is printed without the function that makes it safe.
- The issues #24 to #27 are closed.

Before `ralph.sh` can run in this repository again, `PROJECT.md` needs a refresh and an approval, because
`CLAUDE.md` and `spl/go.mod` changed. The best time is after the amended plan of phase 2 is approved, because
both change once more then ([the steps](terminal-roadmap.md#before-phase-2-prerequisites-a-person-does)).
Nobody could check if the guide `How to use it/` needs a line about `spl`: agents may not read it.

## What the plans still have to bring

[Phase 2](terminal-guided-execution/TASKS.md), waiting for the approval of its amendments:

| Pending | Task |
| --- | --- |
| The text of a session for every stage, from a script | T01 |
| Capabilities, model, effort, conversations and dry run in the adapters | T02 |
| The same events of a session for every tool | T16 |
| `RUN.md` and the field `Route` of a task, the route with its candidates and preview, and one route for each session | T03, T04, T05 |
| A simulated agent for every stage. Today's plays 2, 3 and 6 | T06 |
| Events of the loop in a file, instead of reading its output (issue #28) | T15 |
| One service that starts, answers and stops sessions | T17 |
| Stages 4, 5, 7, 8, 9 and project-discovery from `spl` | T07 |
| The requirements in a file, and a rejected plan | T18 |
| Requirements and Plan in one conversation inside `spl` | T08 |
| Approve, send back, reject or decide with a key, commit fix tasks, and decide a finding next to its diff | T09, T10, T14 |
| `spl init` and `spl feature new` | T11 |
| Live log, cancel with a key, and what to do after a failure | T12 |
| `spl continue` and the Continue key | T13 |

[Phase 2.5](terminal-workspace/TASKS.md), not approved yet:

| Pending | Task |
| --- | --- |
| The workspace, its ten views, the command palette and the mouse | T01 to T05 |
| Settings, the routes in them, and presets | T06, T07, T08 |
| Linked sessions, snapshots and checkpoints | T09, T10, T11 |
| Compare before going on, put half-written code aside, recover by hand | T12, T13, T14 |
| Resume or handoff outside the loop, permissions, limits, and the recovery policies | T15 to T18 |
| Planning in the workspace, versions of a plan, and planning that ended early | T19, T20, T21 |
| Live work, review to learning, metrics of switches, and the README | T22 to T25 |

[Phase 3](terminal-backlog/TASKS.md), not approved yet:

| Pending | Task |
| --- | --- |
| What a replay needs, recorded for each attempt | T01 |
| Evals with their own graders, and the first three | T02, T03, T04 |
| Confirmation and cost cap for paid runs | T05 |
| Replay an attempt and compare the trials | T06, T07 |
| One worktree for each feature, a queue, parallel runs, and cancelling one of them | T08, T09, T10 |

## The workspace brief and spl today

The brief "Integrated terminal workspace and session recovery" (2026-12-26) asks for changes to phase 2 and a
phase 2.5. It is not in the repository. Both plans are approved now, and "2.5" below means the second one.

### Workspace and input

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Project, branch, feature, stage, blockers, next action | There | The home screen |
| Shell with navigation, panels and a status bar | Missing, 2.5 | Each screen fills the terminal. Below 80 columns the panels of the home screen stack |
| Home, Changes, Review, Metrics | There | Home, `d`, `f` and `m`, to read only |
| Features | Partly, 2.5 | The list shows only if the branch names no feature |
| Planning, Tasks, Sessions, Learnings, Settings | Missing, 2.5 | The attempts under `m` are the nearest to Sessions |
| Keys for everything, help on each screen | There | |
| Command palette, mouse | Missing, 2.5 | |
| Guards for a decision | Missing, phase 2 T09 | Only the rule in `CLAUDE.md` exists, because `spl` writes no decision yet |

### Settings and routing

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Arguments of the command line as today | There | `spl loop --agent codex`, `-- --model opus` |
| Route by task, risk, stage and user default, with a preview | Missing, phase 2 T02 to T05 | One agent and one set of arguments for the whole run. The column for the winning rule is empty |
| Settings screen, presets, recommendations, capabilities | Missing, 2.5 | |
| One route for Requirements and Plan | Missing, phase 2 T03 and T04 | |
| Claude Code and Codex | There | `adapters/` |
| Gemini CLI | Missing, in no plan | Left for later on 2026-12-27. A simulated third tool shows the chain |

### Sessions and recovery

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Identity of runs, attempts and sessions | Partly, 2.5 | Runs and attempts have an ID. The session of the provider has none, and nothing links a replacement |
| Events of a session | Partly, phase 2 T15 and T16 | The lines of the loop. No input request and no tool activity |
| Metadata in SQLite | Partly, 2.5 | Commits, model, effort, tokens, cost and Red evidence. No route, artifact hashes, pending input or remaining work |
| Recovery after an interruption | Partly, 2.5 | `ralph.sh` goes on with the missing stage and keeps uncommitted work, but then a person has to clean up first |
| One writer at a time, and an interrupted attempt is never complete | There | The lock of `ralph.sh`, and the outcomes cancelled and unknown |
| Checkpoints, snapshots, handoff | Missing, 2.5 | |
| Fallback to another provider, retries with a pause, limits | Missing, 2.5 | To the loop, an exhausted quota is a failed session like any other |

### Planning, execution and learning

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Create a feature | Missing, phase 2 T11 | |
| Requirements and questions inside `spl` | Missing, phase 2 T08 and 2.5 | |
| Approve a plan | Missing, phase 2 T09 | `spl` shows that the approval is missing |
| Request changes to a plan, reject it, compare its versions | Missing, phase 2 T09 and 2.5 | |
| Next action | There | The service that `spl status` uses. Continue is phase 2 T13 |
| Red evidence, duration, tokens, cost and diff of a session | There | On the screen of an attempt |
| Live log and live changes | Missing, phase 2 T12 and 2.5 | A running attempt is in the list, but its log lags behind and the screen does not refresh |
| Decide next to the diff, plan fixes, verify, learn | Missing, phase 2 T07, T09, T10, T14 | |
| Requested and observed model apart | Missing, phase 2 T05 | One column has either of them |
| One task counts once across its sessions, and an unknown cost is not 0 | There | Switches of the provider and recovery times are missing, 2.5 |

## How the differences between the brief and the rules are settled

The person chose five of them on 2026-12-27. The others follow from the brief. All of them are in the plans
that were approved that day.

| Question | Settled as | Where |
| --- | --- | --- |
| Half-written code after a session of stages 2, 3 and 6 | **Chosen:** save it, take it out, and start the step again. No handoff there, and `ralph.sh` stays as it is | 2.5 T10, T13 |
| Handoff between other sessions | Only outside the loop, marked as not verified | 2.5 T15 |
| Request, requirements, versions and rejection of a plan, and settings | **Chosen:** in Git, committed on a key press. New: `REQUIREMENTS.md`, and `REJECTED` for a plan. `CLAUDE.md` has to allow the commits | 2 T09, T18, 2.5 T06 |
| Questions of an agent | **Chosen:** a conversation inside `spl`, turn by turn. The agent's own screen only for adapters without that | 2 T08 |
| A limit without a cost | **Chosen:** a limit for tokens beside the one for dollars | 2.5 T17 |
| A session that reports no tokens | **Chosen:** it counts for the limit with an estimate. The number, 5,000,000 tokens, is a default of the plan | 2.5 T17, T18 |
| Gemini CLI | **Chosen:** later | none |
| Switching without a question | The preview shows all candidates, and each tool was allowed before with a key | 2 T04, 2.5 T16 |
| Escape | Only goes back. `x` cancels, after a question | 2 T12 |
| Resuming a session | Only one that was interrupted, in its own stage, outside the loop | 2.5 T15 |
| Order of the route | Command line, task, risk, stage, user default, then the tool itself. Raw arguments that conflict are refused | 2 T04 |
| Cost limit and separate checkout, planned for phase 3 | 2.5 builds them for one task and one recovery, and phase 3 uses them | 2.5 T14, T17 |
| Libraries | One, for `config.toml`, which a person adds | [the steps](terminal-roadmap.md#before-phase-2-prerequisites-a-person-does) |
| `TASKS.md` of a new plan, which nobody committed | Committed with the decision on the plan | 2 T09 |
| Events for Continue | T12 and T13 depend on T15 | 2 T12, T13 |
| Session service, which phase 2 needs and the brief has in 2.5 | A small one in phase 2, and its recovery in 2.5 | 2 T17 |

## Pending without a plan

- **R-009,** a deferred finding of [phase 1](terminal-diffs-metrics/REVIEW.md): an approval that is missed
  after a squash merge. R-007 is in phase 2 T05 now, and R-008 in 2.5 T24.
- **Issue #51** is in phase 2 T02 to T05, and its editing in the app in 2.5 T07. It stays open until then.
  `ralph.sh` without `spl` keeps one adapter for all stages.
- **Known limits:**
  - `spl` was tried on Linux only.
  - Only `spl loop` records costs. A session of `ralph.sh` alone that committed nothing leaves no trace.
  - The history stays in one clone, and an import comes before the merge.
  - The redaction can miss a secret.
  - Logs are never deleted, and one can have 100 MB.
  - A word of 200,000 characters stops the screen for seconds, and holding `r` starts many reads of the status.
