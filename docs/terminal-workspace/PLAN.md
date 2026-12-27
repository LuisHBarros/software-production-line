# Terminal: workspace and session recovery

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

After phase 2 a developer can run every stage from `spl`, but each screen stands alone, settings are files
that they edit by hand, and a session that ends early leaves them to clean up. This phase makes one workspace
out of the screens: describe a feature, answer questions, revise and approve the plan, watch the work, review
and verify it without leaving the terminal. A used-up quota or an outage leaves work that can be recovered.

Starts after `docs/terminal-guided-execution` is merged. It is phase 2.5: evals, replay and managed parallel
runs stay in [phase 3](../terminal-backlog/PLAN.md), and the web UI in v2.

## Requirements

- One workspace for all views. Moving between them never touches running work.
- Every action has a key. The mouse only helps to get around.
- The route of a session is chosen by settings, never by a question in the middle of the work.
- Whatever ends a session, nothing that it or a person wrote is lost.
- Another provider takes over only if a person allowed it before, within limits that they set.
- Git and Markdown decide the workflow. The database and the snapshots only help to recover.
- Only Ralph's own way of going on is used for stages 2, 3 and 6.

## Acceptance Criteria

- AC-01: The workspace has a navigation, a main view, a panel for the context and a status bar with the
  project, branch, feature, stage, blockers and next action. At 60x20 only the main view and the status bar
  are left, and a key opens the others.
- AC-02: Home, Features, Planning, Tasks, Sessions, Changes, Review, Learnings, Metrics and Settings are
  views. Going to another view and back keeps its place and selection, and starts, stops or restarts no
  session.
- AC-03: Every action has a key, is in the help of its view and in the command palette. A test fails for one
  that is not.
- AC-04: Clicks, the wheel and dragging a divider work on what is on the screen now, also after a resize or a
  scroll. A setting and a key turn the mouse off. No click writes a decision: it can only open its preview.
- AC-05: Settings shows the adapters with their models, efforts and kinds of sessions, and if the program of
  each one is installed, and changes the user default, `RUN.md`, the `Route` of a task and the settings of
  `PROJECT.md`. It shows the change first. One key writes it, and commits it if the file is in Git. A changed
  `PROJECT.md` is PROPOSED again.
- AC-06: The presets Economy, Balanced, Quality, Cross-provider and Custom fill in routes that can be edited,
  only with what the adapters support, with a reason for each stage.
- AC-07: A route that is not valid stops before any session, and one key opens the setting that is wrong. The
  tool, model, effort and the rule that chose them are on the screen before and during a session.
- AC-08: Each run, task attempt and session of a tool has an identity that never changes. A session that
  replaces another one names it.
- AC-09: A checkpoint is saved at every stage, after verified progress, every five minutes and when a session
  is interrupted. After a crash at any moment, the last complete checkpoint can be read.
- AC-10: Staged, unstaged and new files that are not in Git are saved apart, outside the worktree, readable
  only by the user. Ignored files, recognized secrets and files that were there before are not in it. A person
  can list, open, put back and delete them. They are deleted after a time that can be set, and never take more
  than a total that can be set.
- AC-11: Before anything goes on, `spl` compares the branch, commits, index, files, protected files and the
  state of Ralph with the checkpoint. It never writes over a newer change. If something differs, it pauses,
  and offers to look at it or to go on in a separate checkout.
- AC-12: If a session of stage 2, 3 or 6 leaves half-written code, `spl` can save it, take it out of the
  worktree and start the step again from the last commit. It does so only as the policy or a key says, and
  only if the snapshot is complete. The saved code can be put back. If a session of stage 2 was interrupted
  after it committed a test, `spl` pauses with every policy, because `ralph.sh` would go on with stage 3.
- AC-13: In the other stages an interrupted session goes on by its ID if the tool can do that, and else a new
  one gets a handoff: the instructions of the stage, the approved files, the verified progress, what is left,
  and the diff without secrets. What an agent said is marked as not verified. A handoff has no transcript.
- AC-14: The policies are Pause and resume (the default), Ask before switching, and Automatic. The table under
  Proposed Design says what follows each way in which a session can end.
- AC-15: `spl` sends work to another provider only if a person allowed this destination for this project
  before, by a key, after seeing what it gets.
- AC-16: There are limits for tokens, dollars, retries and switches of one piece of work, which is a task, the
  planning of a feature, or one run of another stage. A tool that reports no cost is held to the limit for
  tokens. A session that reports no tokens counts with a fixed estimate. If no limit for tokens is set, or
  what was used and the estimates reach a limit, Automatic pauses.
- AC-17: A person creates a feature, types a request of several lines, answers questions, and sees `PLAN.md`
  and `TASKS.md` together, with the difference to the version before. Approve, Request changes and Reject are
  keys. Planning that ended early goes on from the last thing that was approved or written.
- AC-18: While a session runs, its log, the changed files, the diff, the checks, the Red evidence, the
  duration, the tokens and the cost are on the screen. Opening a view never starts a task again.
- AC-19: Review, fixes, verification, learnings and their enforcement can be done in the workspace, each
  decision beside what it is about. A learning is ENFORCED only after its prevention was shown.
- AC-20: One finished task counts once, also with several sessions and tools. The metrics show the switches,
  their causes, the time and success of recoveries, and the total cost. What is missing is never 0.
- AC-21: `ralph.sh`, `spl loop` and the other commands, old adapters, and projects without new settings work
  as before. The README has the supported tools, the limits, the settings, the recovery and one feature from
  start to end.

## Business Invariants

- Only a person decides, with a key in an interactive terminal. The guards of phase 2 stay: `PL_TASK`,
  `PL_STAGE`, stdin, files that changed since they were shown. A click, a preset or a policy decides nothing.
- A failed test, a rejected Red, a changed protected file or an inconsistent Git state never leads to another
  provider.
- An attempt that was interrupted is never complete. Only `ralph.sh` accepts a session of stages 2, 3 and 6.
- Only one process writes in a worktree. Another one starts after the processes of the last one are gone.
- `spl` never pushes, merges or rewrites history, and never sends credentials or a transcript to another tool.
- No setting in a repository can allow a destination or raise a limit of the person.

## Existing Architecture

- Phase 2 leaves the session service (`spl/internal/session`), the events of a session and of the loop, the
  resolver with its fallback candidates, the safe write of a decision, the conversation, and the versions of a
  plan as commits.
- Each screen of phase 1 draws the whole terminal, in `spl/internal/tui`, which may call only `app`.
- `ralph.sh` goes on by itself after a session that failed: it starts the stage that is missing, in a new
  session. For it, stage 2 is not missing any more once a test is committed whose red is valid, also if the
  session was to write more of them. It refuses to start while files in Git have changes, and never throws
  them away. All of this was tried with the simulated agent: once the changes were put away, it finished the
  task.
- The database is `<git common dir>/spl/spl.db`. The logs beside it are redacted.
- `spl/internal/redact` replaces the secrets that it recognizes, and can miss one.

## Proposed Design

### Workspace

- `tui` gets a shell that divides the terminal into boxes. A view draws itself into the box that it gets, so
  the screens of phases 1 and 2 stay. Below 100 columns the context panel closes, and below 80 the navigation
  too.
- Every action is one entry in a list: name, key, view, and what it does. The help, the palette, the footer
  and the mouse use this list, so none of them can have an action of its own.
- The shell keeps the regions of the last picture that it drew, with the number of that picture. A click with
  an older number does nothing. The wheel scrolls the box below the pointer.
- Sessions belong to the session service and not to a view.

### Settings

- `spl/internal/settings` reads and changes four places. All changes go through the safe write of phase 2.

  | What | Where | Commit |
  | --- | --- | --- |
  | User default, limits, policy, mouse, retention | `~/.config/spl/config.toml` | none |
  | Routes and fallback candidates of the project | `.production-line/RUN.md` | this file alone |
  | Route of a task | `TASKS.md` | this file alone |
  | Commands and gates | `PROJECT.md`, with `PROPOSED` | none: the person approves it, which commits it |

- It changes only the lines of the setting, so comments and order stay.
- A preset is a list of rules made of the words small, medium and large, for the model and the effort of each
  stage. An adapter says in its capabilities which of its models each word means. So no Go package but
  `agents` knows a model. A tool that does not say it can only be used in Custom.
- `RUN.md` can name a policy and candidates. The stricter one of the project and the person counts.

### Identity and checkpoints

```sql
CREATE TABLE sessions (
  id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES runs(id),
  work TEXT NOT NULL,                                  -- like docs/tips T04, or docs/tips 4-review 2
  attempt_id INTEGER REFERENCES attempts(id),          -- NULL for a turn before there is an attempt
  replaces INTEGER REFERENCES sessions(id),
  tool TEXT NOT NULL, tool_session TEXT,               -- the ID that the tool gave
  cause TEXT,                                          -- why it ended, as in the events
  tokens_in INTEGER, tokens_out INTEGER,               -- of this session alone, with all its turns
  tokens_reserved INTEGER NOT NULL DEFAULT 0,          -- estimate for turns without figures, only for limits
  cost_nanousd INTEGER, cost_source TEXT,              -- NULL if unknown, as in attempts
  switch_reason TEXT, started_at TEXT NOT NULL, ended_at TEXT);
CREATE TABLE checkpoints (
  id INTEGER PRIMARY KEY, session_id INTEGER NOT NULL REFERENCES sessions(id), at TEXT NOT NULL,
  feature TEXT NOT NULL, task TEXT, stage TEXT NOT NULL, branch TEXT NOT NULL,
  start_sha TEXT NOT NULL, head_sha TEXT NOT NULL,
  route TEXT NOT NULL, artifacts TEXT NOT NULL,        -- JSON: file and blob hash
  verified TEXT NOT NULL, remaining TEXT NOT NULL,     -- JSON: steps, with what shows them
  red_evidence TEXT, pending_input TEXT,               -- redacted
  tokens INTEGER, cost_nanousd INTEGER,                -- of the piece of work so far, NULL if unknown
  tokens_reserved INTEGER NOT NULL DEFAULT 0,          -- the estimates among them, apart from what is known
  snapshot TEXT, complete INTEGER NOT NULL,            -- the directory, and if nothing was left out
  set_aside_at TEXT);                                  -- when its files were taken out of the worktree
CREATE TABLE settings_commits (
  sha TEXT PRIMARY KEY, at TEXT NOT NULL, file TEXT NOT NULL); -- only those that spl made
CREATE TABLE permissions (
  tool TEXT PRIMARY KEY, allowed_at TEXT NOT NULL, shown TEXT NOT NULL); -- what the person saw
```

- A snapshot is a directory `<git common dir>/spl/snapshots/<id>` with mode 0700: `manifest.json` and the
  content of each file under its hash. The manifest has for each path its content in HEAD, in the index and in
  the worktree, with mode and type. It uses no Git objects, refs or index, so Git and the checks of `ralph.sh`
  see nothing of it.
- It is written under another name, synced, and renamed. Only then does the database name it. Reading one
  checks every hash. The one before stays until the new one is complete.
- What was not in Git when the session started is only listed with its hash. A file with a recognized secret,
  one that cannot be read, or more than 200 MB in one snapshot is left out, and then the snapshot is not
  complete.
- A new snapshot is only made if something changed since the last one. A piece of work keeps its last three,
  and all snapshots of a project together take at most 1 GB. To make room, `spl` deletes those of finished
  work first and then the oldest, but never the last valid one of open work. If there is still no room, there
  is no new one, and the screen says so.
- A snapshot whose files were taken out of the worktree is the only copy of them. It is marked before the
  first of them is taken out, does not count among the three, and is never deleted to make room. It goes only
  when the days after the end of the work are over, or when a person deletes it. It counts for the total. If
  there is no room for it, nothing is taken out.
- A session is each start of a tool, so a retry is one too and names the one that it replaces. The turns of a
  conversation are one session. The use is stored for each session, and the one of an attempt is the sum of
  its sessions.

### Recovery

`spl/internal/recovery` decides, and the session service does it. Each step reads the state again:

1. The processes of the last session are gone, and the lock of `ralph.sh` is free.
2. The branch, HEAD, index, files, artifacts and protected files are as in the last checkpoint. New commits
   with the trailer of the task are left to `ralph.sh`, which judges them. A commit that `spl` made for a
   setting after the checkpoint is no difference: its SHA is in `settings_commits`, and it changed nothing but
   `RUN.md` or the `Route` of a task. Neither is a revert that names only commits of the interrupted session
   and takes back all that they changed. Any other difference pauses.
3. The way in which the session ended decides:

| The session ended with | Then |
| --- | --- |
| `quota` | Checkpoint, then the policy |
| `rate_limit`, `outage` | Up to 3 retries after 1, 2 and 4 minutes, then the policy |
| `context` | Once a new session of the same tool with a smaller handoff, or the step again for stages 2, 3 and 6. Then the policy |
| `auth`, `unknown`, `cancelled`, or no candidate is left | Pause, and show what can be done |
| No cause: failed tests, a rejected Red, changed protected files, inconsistent Git | The recovery text of phase 2. Never another tool |

- **Pause and resume** shows the choices and waits. **Ask before switching** asks before a switch and before
  it takes half-written code out of the worktree. **Automatic** does both without a question. The retries of
  the table happen with every policy, but with the first two only if no half-written code is in the way.
- **Committed tests** of a stage 2 that was interrupted. `ralph.sh` would take them for all the tests of the
  task. So `spl` pauses with every policy, shows the commits, and offers two ways: a key that says that the
  tests are complete, and the way back to stage 2. For that, it first puts half-written files aside on a key,
  as below, and then shows the commands that revert the commits. In the other order `ralph.sh` would find the
  new files and stop because the checks fail. After the revert, stage 2 starts again. In stage 6 this is not
  needed, because `ralph.sh` starts the same stage again.
- **Half-written code** in stages 2, 3 and 6. The snapshot is complete, and every file still has the hash in
  it. Then exactly these paths go back to HEAD, new ones are removed, a new checkpoint has the state after it,
  and `ralph.sh <feature> 1` starts the step again. A change that a person made during the session is in the
  snapshot too, because nothing tells it apart, and the screen says so. A change after the end of the session
  differs from the snapshot, so `spl` pauses.
- **Which candidate** a stage takes is in `SPL_CANDIDATE`, for one task and stage. `adapters/route.sh` passes
  it to the resolver. `ralph.sh` does not know about it, and everything else still takes its first candidate.
- **Outside the loop** a session that changed a file which its stage may not change is not continued.
  Otherwise it goes on by its ID with the same tool, or a new one gets the handoff after the text of the
  stage.
- **Separate checkout:** on a key, a worktree beside the project with a new branch at the last commit of the
  session, where the snapshot can be put back. The original worktree stays as it is.
- **Permission:** the person sees the tool and what it can get, which is the text of the stage, the files of
  the project that it reads, and the handoff. The permission is for this project and can be taken back.
- **Limits** are for all sessions of one piece of work: 2 switches and 3 retries unless changed, and no tokens
  or dollars until the person sets them. The planning of a feature is one piece of work from the request to
  the approved plan. Each run of stage 4, 5, 7, 8 or 9 is one too. `spl` knows what was used at the end of a
  turn or a session, so one session can go over a limit, and the next one does not start. The screen says
  that.
- **A session without figures:** a tool can end without saying how many tokens it used, above all when it
  failed or was killed. Each turn that ends like that counts for the limit with `unknown_tokens`, 5,000,000
  unless changed. A session of the loop is one turn. If the turn had shown a higher figure before it ended,
  that one counts. A tool that never started counts nothing. The estimate is stored in `tokens_reserved`,
  apart from what the tool reported, and the screen shows it as an estimate. It is never a figure in metrics,
  exports or costs, where such a session stays unknown.
- **Why 5,000,000:** the tokens of `spl` include what is read from the cache, so each step of an agent counts
  its whole context again. 50 steps with a context of 100,000 tokens are 5,000,000. That is a long session, so
  the limit is reached too early rather than too late. It is a guess, not a measurement: no paid session was
  run for this plan. Settings shows how many such sessions fit in the limit.

### Go API

```go
// package settings
func Read(root string) (Settings, error)
func (s Settings) Preview(change Change) (Diff, error) // writes nothing
func (s Settings) Write(change Change) error           // refuses if a file changed since Read

// package checkpoint
func (s *Store) Save(ctx context.Context, state State) (Checkpoint, error)
func (s *Store) Last(ctx context.Context, feature string) (Checkpoint, error) // the last that is valid
func (s *Store) PutBack(ctx context.Context, id int64) error                  // refuses to write over a change
func (s *Store) Delete(ctx context.Context, id int64) error

// package recovery
func Compare(ctx context.Context, root string, last checkpoint.Checkpoint) ([]Difference, error)
func Decide(end session.End, policy Policy, used Used, candidates []route.Route) Step
func Handoff(last checkpoint.Checkpoint, limit int) (string, error)
```

## Alternatives Considered

- Wait for the person whenever code is half-written: the brief allows it. The person chose on 2026-12-27 to
  put it aside and start again, because a switch would otherwise work only before the first change.
- Let the next agent go on from half-written code: rejected by the person. State passes between the sessions
  of the loop only through commits, and nobody checked that code.
- Dollars worked out from a table of prices, or a pause before each tool without a cost: rejected by the
  person for a limit in tokens beside the one in dollars.
- Always pause after a session that reports no tokens: a failed session often reports none, so Automatic would
  hardly ever switch. Count only what is known: the limit would not hold. The person chose the estimate on
  2026-12-27.
- An adapter for Gemini CLI: left for later by the person. A simulated third tool shows that the chain works,
  and an adapter with the contract of phase 2 can join without a change in `spl`.
- Snapshots as Git stashes or hidden refs: rejected. A stash changes the worktree, a ref can be pushed or
  shown by other tools, and both put the content into the repository for good.
- Changing `ralph.sh` to switch the agent itself: rejected, it already goes on correctly when it is started
  again.

## Affected Components

`spl/`, `adapters/` (the capabilities of the models), `production-line.md` (one sentence on the handoff
outside the loop), `scripts/session-text.sh` (its text can end with a handoff), `scripts/artifacts.sh` and
`templates/RUN.md` (policy), `README.md`. `scripts/ralph.sh` and `scripts/loop/` do not change.

## API and Data Contracts

- `spl` opens the workspace. `spl sessions [--json]`, `spl sessions delete <id>`, `spl settings [--json]`. The
  commands of phases 1 and 2 keep their arguments, output and exit codes.
- The Go functions above. Stage 2 may add empty functions and types in the packages `agents`, `app`,
  `checkpoint`, `loop`, `metrics`, `recovery`, `route`, `session`, `settings`, `store`, `testagent`, `tui` and
  `workflow` of `spl/internal/`, and in `spl/cmd/`, for every task of this phase.
- `RUN.md` gets `## Recovery` with `- Policy: pause | ask | automatic`. `config.toml` gets `[recovery]`
  (`policy`, `max_tokens`, `max_usd`, `max_retries`, `max_switches`, `unknown_tokens`), `[checkpoints]`
  (`keep_days`, `keep_mb`) and `[screen]` (`mouse`).
- `SPL_CANDIDATE=<task or ->/<stage>/<number>`. The agent does not get it.
- The capabilities of an adapter get `small`, `medium` and `large`, each with a model and an effort. Without
  them, no preset uses the tool.
- No new library. Phase 2 adds the one for TOML.

## Failure Scenarios

- `spl` is killed while it writes a checkpoint: the half-written directory has no row and is deleted later.
  The one before is used.
- The disk is full, or the snapshots have reached their total: the session goes on, the screen says that there
  is no new checkpoint, and nothing is taken out of the worktree.
- A person edits a file after the session ended: `spl` names it and pauses.
- The branch was rebased, or a commit on top is from a person: `spl` pauses, and `ralph.sh` judges it by its
  own rules.
- The second tool ends with a quota error too: the next candidate, until the limit for switches.
- A session ends without figures, also because it was killed with `spl`: it counts with the estimate, and
  Automatic goes on while the limit allows it.
- A permission is taken back while a retry waits: the switch does not happen.
- `config.toml` has an error: Settings shows the line, and nothing starts that needs it.

## Test Strategy

- Simulated agents only, in the tests and in CI. A run with a real agent needs the word of the person each
  time.
- Tables for `Decide` with every way to end, policy and limit, and for `Compare` with every kind of
  difference.
- `spl` is killed at each step of a checkpoint and of taking code out of the worktree, in real processes.
- Whole features on the Go, Python and TypeScript fixtures, from onboarding to a learning.
- teatest at 60x20, 80x24 and 160x50. A program under a real terminal device for the mouse, a resize, and the
  end of `spl`.
- One made-up secret of each kind goes through logs, checkpoints, handoffs and exports, and is found in none.
- SSH and tmux cannot run in CI. A person or the review tries them with a written list, and the result is in
  `REVIEW.md`.

## Risks

- This is the largest phase, with 25 tasks. Each part is usable by itself, and the order follows the brief, so
  it can stop after any part.
- Taking code out of the worktree is the most dangerous step. So the snapshot is read back and compared first,
  it touches only paths that it saved, and the default policy never does it by itself.
- A recognized secret in a changed file stops the automatic recovery, because the file is not in the snapshot.
- Codex documents no field for a used-up quota. If its text changes, the cause is `unknown`, and `spl` pauses.
- Every check runs longer. Whole features run once for each fixture and not for each policy.
- The mouse keeps a terminal from selecting text as usual. The README names the key that turns it off.

## Migration and Rollback

Four migrations add tables and change none. Without new settings the policy is Pause and resume, and no
destination is allowed. Without `spl`, all files of the workflow stay valid, and `ralph.sh` goes on as before.
Deleting `<git common dir>/spl/` removes the history, the checkpoints and the permissions.

## Out of Scope

Evals, replay and managed parallel runs, an adapter for another tool, the agent's terminal inside `spl`, the
web UI, macOS and Windows.

## Defaults to confirm

These are proposals, and not among the five choices of 2026-12-27. Approving the plan confirms them, unless
the person names others.

| Default | Value |
| --- | --- |
| Policy | Pause and resume |
| Switches and retries of one piece of work | 2 and 3, with 1, 2 and 4 minutes before the retries |
| Tokens and dollars | No limit is set, and Automatic pauses until there is one for tokens |
| A session that reports no tokens | Counts as 5,000,000 tokens for the limit, marked as an estimate |
| Checkpoint while a session runs | Every five minutes |
| Saved code | 200 MB for one snapshot, the last three of open work, 1 GB in all. 14 days after the work is finished they are deleted. Code that was set aside is never deleted to make room |
| Mouse | On |
| Stage 2 | May add empty functions and types in the packages under API and Data Contracts. This was allowed for phase 1 only |

## Definition of Done

After each part (T05, T08, T18, T21 and T25) `docs/terminal-status.md` gets a short report: which tests ran
with which result, what was tried by hand, and which limits remain.

All tasks ticked, `.production-line/check.sh` passes, and these are shown with simulated agents:

| Shown | By |
| --- | --- |
| Onboarding to a learning on the three fixtures, without a copied prompt, an edited approval or a choice of an agent on the way | T23 |
| A plan is sent back, compared, rejected, and only the approved version runs | T20 |
| Only the keyboard, then with the mouse, with a resize. No click approves, and none reaches an old picture | T04, T05 |
| A quota and then an outage, and the third tool finishes, without retries: one task, three linked sessions, two switches, all evidence | T18, T24 |
| `spl` is killed while it writes, the last checkpoint is used, and the changes of a person are still there | T11, T12, T13 |
| No permission, no limit for tokens, a used-up limit, a rejected Red, a cancel or a protected file never lead to a switch | T18 |
| No made-up secret in logs, exports and handoffs | T10, T15, T24 |
| The commands of phases 1 and 2 and `ralph.sh` alone behave as before | every task |
| The README has the tools, limits, settings, recovery and one feature from start to end | T25 |
