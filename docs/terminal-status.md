# SPL terminal: what works and what is pending

- State: 2026-12-26, branch `feature/terminal-diffs-metrics` at 89a9564. `main` has no code of `spl` yet.
- Checked: `spl` was built from that commit, and each command and screen was tried on the Go fixture, with a stub
  in place of the agent. No real agent was started.
- The plans have the details: [the roadmap](terminal-roadmap.md) links to each of them. This file only says what
  is there, what is not, and where it is planned.

Today `spl` shows where a feature stands and records what the loop does. It starts no stage outside the loop,
writes no decision and chooses no model.

| Phase | Plan | Built |
| --- | --- | --- |
| 1 Diffs and metrics | APPROVED | 20 of 20 tasks and 7 of 7 fixes, not merged into `main` |
| 2 Guided execution | APPROVED | 0 of 15 tasks |
| 2.5 Workspace and session recovery | none, only a proposed brief | [parts of it](#the-workspace-brief-and-spl-today) |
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

## What is left of phase 1

1. Verify R-006 again, now with FIX-007. [VERIFICATION.md](terminal-diffs-metrics/VERIFICATION.md) still says
   REQUEST_CHANGES.
2. Stage 8 for R-010, whose learning a person approves, and then stage 9.
3. A person merges the branch into `main`. If the pull request names them, that closes the issues
   #24, #25, #26 and #27, which are built.

Before `ralph.sh` can run in this repository again, `PROJECT.md` needs a refresh and an approval, because
`spl/go.mod` changed. Nobody could check if the guide `How to use it/` needs a line about `spl`: agents may not
read it.

## What the plans still have to bring

[Phase 2](terminal-guided-execution/TASKS.md), approved:

| Pending | Task |
| --- | --- |
| The text of a session for every stage, from a script | T01 |
| Model, effort, interactive mode and dry run in the adapters | T02 |
| `RUN.md` and the field `Route` of a task, the route with its preview, and one route for each session | T03, T04, T05 |
| A simulated agent for every stage. Today's plays 2, 3 and 6 | T06 |
| Stages 4, 5, 7, 8, 9 and project-discovery from `spl` | T07 |
| Requirements and Plan in one interactive session | T08 |
| Approve or decide with a key, commit fix tasks, and decide a finding next to its diff | T09, T10, T14 |
| `spl init` and `spl feature new` | T11 |
| Live log, cancel with a key, and what to do after a failure | T12 |
| `spl continue` and the Continue key | T13 |
| Events of the loop in a file, instead of reading its output (issue #28) | T15 |

[Phase 3](terminal-backlog/TASKS.md), not approved yet:

| Pending | Task |
| --- | --- |
| What a replay needs, recorded for each attempt | T01 |
| Evals with their own graders, and the first three | T02, T03, T04 |
| Confirmation and cost cap for paid runs | T05 |
| Replay an attempt and compare the trials | T06, T07 |
| One worktree for each feature, a queue, parallel runs, and cancelling one of them | T08, T09, T10 |

## The workspace brief and spl today

The brief "Integrated terminal workspace and session recovery" (2026-12-26) proposes changes to phase 2 and a
phase 2.5. It is not in the repository and has no plan. "2.5" below means that only the brief has it.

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
| One route for Requirements and Plan | Missing, 2.5 | Phase 2 T08 has the shared session, but no rule for its route |
| Claude Code and Codex | There | `adapters/` |
| Gemini CLI | Missing, in no plan | |

### Sessions and recovery

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Identity of runs, attempts and sessions | Partly, 2.5 | Runs and attempts have an ID. The session of the provider has none, and nothing links a replacement |
| Events of a session | Partly, phase 2 T15 and 2.5 | The lines of the loop. No input request and no tool activity |
| Metadata in SQLite | Partly, 2.5 | Commits, model, effort, tokens, cost and Red evidence. No route, artifact hashes, pending input or remaining work |
| Recovery after an interruption | Partly, 2.5 | `ralph.sh` goes on with the missing stage and keeps uncommitted work, but then a person has to clean up first |
| One writer at a time, and an interrupted attempt is never complete | There | The lock of `ralph.sh`, and the outcomes cancelled and unknown |
| Checkpoints, snapshots, handoff | Missing, 2.5 | |
| Fallback to another provider, retries with a pause, limits | Missing, 2.5 | To the loop, an exhausted quota is a failed session like any other |

### Planning, execution and learning

| Brief | State | What is there, and what is missing |
| --- | --- | --- |
| Create a feature | Missing, phase 2 T11 | |
| Requirements and questions inside `spl` | Missing, 2.5 | Phase 2 T08 leaves the screen of `spl` for the session |
| Approve a plan | Missing, phase 2 T09 | `spl` shows that the approval is missing |
| Request changes to a plan, reject it, compare its versions | Missing, 2.5 | |
| Next action | There | The service that `spl status` uses. Continue is phase 2 T13 |
| Red evidence, duration, tokens, cost and diff of a session | There | On the screen of an attempt |
| Live log and live changes | Missing, phase 2 T12 and 2.5 | A running attempt is in the list, but its log lags behind and the screen does not refresh |
| Decide next to the diff, plan fixes, verify, learn | Missing, phase 2 T07, T09, T10, T14 | |
| Requested and observed model apart | Missing, R-007 and issue #51 | One column has either of them |
| One task counts once across its sessions, and an unknown cost is not 0 | There | Switches of the provider and recovery times are missing, 2.5 |

## Where the brief and today's rules differ

These need a decision before phase 2 changes or phase 2.5 gets a plan.

1. **Handoff between sessions.** `production-line.md` (Files and statuses) lets state pass only through files and
   commits, and `CLAUDE.md` says that the loop sends one text: the rules, the prompt and its skills. The brief
   gives a new session a handoff too. For stages 2, 3 and 6 that changes `scripts/loop/prompt.sh`.
2. **Switching without a question.** Phase 2 (`PLAN.md`, Business Invariants) runs no session with a route
   that the preview did not show. The policy Automatic needs a preview that shows the whole chain.
3. **Budget.** Codex reports no cost, and the brief pauses if it cannot establish the budget. So a chain
   with Codex and a cost limit would always pause.
4. **Rejecting a plan.** `production-line.md` and `scripts/artifacts.sh` know only PROPOSED and APPROVED for
   `PLAN.md`.
5. **Approved requirements.** Stage 0 answers in the chat and writes no file (`prompts/0-requirements.md`). The
   brief wants no approval inferred from a transcript, so the approval needs a place.
6. **Where questions are answered.** In phase 2 T08 the app steps aside for the agent's own screen. The brief
   wants to stay inside `spl`.
7. **Escape.** Phase 2 (AC-06, T12) cancels the session with Escape. In phase 1 Escape goes back, and
   the brief wants navigation to leave the work alone.
8. **Resuming a session.** Phase 2 (AC-03) starts every later stage fresh. The brief resumes natively if it can.
   For a resumed session of Claude Code `spl` stores no tokens or cost today.
9. **Settings that write files.** `CLAUDE.md` lets `spl` commit only a file with a decision. A changed
   `RUN.md` needs a commit too, because the loop refuses uncommitted changes.
10. **Order of the route.** The brief and phase 2 agree: task, risk, stage, user default. Issue #51 has: command line,
    stage, project default, adapter default. The issue also refuses raw flags that conflict.
    The brief and phase 2 do not say how `-- --model opus` ranks against a route.
11. **Order of the phases.** The brief needs a cost limit and separate checkouts, which phase 3 has in T05 and T08.
    The roadmap and the plan of phase 3 know no phase 2.5.
12. **Libraries.** `spl/go.mod` has none for TOML (`config.toml`, also in phase 2), and none that shows the screen of
    another program inside `spl`, as an embedded terminal does. Only a person adds one. Opening a PTY needs none on
    Linux: `spl/internal/loop/terminal_linux.go` already does it.
13. **Approving a new plan.** `CLAUDE.md` and phase 2 (AC-07, T09) commit only the file with the decision, `PLAN.md`.
    The loop does not start until `TASKS.md` is committed too, and no task of phase 2 commits it then.
14. **Versions of a plan.** The brief keeps the first request and every revision. Stage 1 commits nothing
    (`production-line.md`, Commits), so a revision that nobody committed has no place today.
15. **Events for Continue.** The brief wants T12 and T13 to use the events of T15. Neither depends on T15 today.

## Pending without a plan

- **Issue #51,** agent, model and effort for each stage: near to phase 2 T02 to T05, but no task names it.
- **Deferred findings** in [REVIEW.md](terminal-diffs-metrics/REVIEW.md): one model with two names (R-007), an open
  task that counts as finished (R-008), and an approval that is missed after a squash merge (R-009).
- **Known limits:**
  - `spl` was tried on Linux only.
  - Only `spl loop` records costs. A session of `ralph.sh` alone that committed nothing leaves no trace.
  - The history stays in one clone, and an import comes before the merge.
  - The redaction can miss a secret.
  - Logs are never deleted, and one can have 100 MB.
  - A word of 200,000 characters stops the screen for seconds, and holding `r` starts many reads of the status.
