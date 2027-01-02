# Software Production Line

Prompts, skills and scripts that take a feature from an idea to verified code with an AI coding
agent. Each stage is one session, and leaves a file or a commit for the next one. You decide in
between; the agent only recommends.

It works with any language and any repository. What depends on your project is in one file of
your project, `PROJECT.md`, that the agent writes and you approve. It comes with adapters for
Claude Code and Codex.

New here? [How to use it](How%20to%20use%20it/README.md) goes through one feature step by step.

- [Installation](#installation)
- [Project onboarding](#project-onboarding)
- [Manual use](#manual-use)
- [Stages](#stages)
- [The loop](#the-loop)
- [The terminal app](#the-terminal-app)
- [Configuration](#configuration)
- [Skills](#skills)
- [Agent adapters](#agent-adapters)
- [Architecture](#architecture)
- [Migration](#migration)
- [Extension points](#extension-points)

## Installation

You need Git, Bash 4.4 or newer, `timeout` from GNU coreutils, `flock` from
util-linux and an agent. It was tried on Linux
with Bash 5.3 only. There is nothing to build:

```sh
git clone https://github.com/LuisHBarros/software-production-line.git ~/software-production-line
```

[The terminal app](#the-terminal-app) `spl` is optional, and the only part that you build.

Never edit this folder for a project. All that a project needs is in the project.

## Project onboarding

Once for each project, start your agent at the root of that project:

> Follow ~/software-production-line/skills/project-discovery/SKILL.md for this project.

It writes `.production-line/PROJECT.md`, a check script if the project has no single command for
all its checks, and a script for the [test report](#the-test-report) if it needs one. Every fact
names its source; what has none is under Assumptions.

Read it, above all `Check`, `Test report`, `Allowed commands`, `Test paths` and `Gate paths`. Then
change `Status` to `APPROVED` and commit it with the scripts. **Approving it lets the sessions run
those commands without asking.**

If a file under `Sources` changes later, the loop stops and names it. Ask for a refresh with the
same skill, then approve again.

In a terminal [`spl init`](#starting-a-project-and-a-feature) starts these sessions, the first one and a refresh, and you approve
the file with a key.

## Manual use

Start the agent at the root of your project, not in this folder. Claude Code needs `--add-dir`
to read this folder without asking:

```sh
git switch -c feature/bookmarks
claude --add-dir ~/software-production-line
```

Then name the stage and fill in what it needs:

> Read production-line.md in ~/software-production-line, then follow
> prompts/0-requirements.md there. The feature request: readers can save bookmarks.

Answer its questions. Then approve the requirements **in the same session**, because until
stage 1 writes them into `PLAN.md` they exist only in that chat:

> Approved. Now follow prompts/1-plan.md. FEATURE_DIR is .production-line/features/bookmarks.

Read `PLAN.md` and `TASKS.md`. To approve them, change `Status` in `PLAN.md` to `APPROVED` and
commit both. From stage 2 on, use a new session for each stage, or [the loop](#the-loop):

> Read production-line.md in ~/software-production-line, then follow prompts/2-test.md there.
> FEATURE_DIR is .production-line/features/bookmarks, TASK_ID is T01.

## Stages

| Stage | Needs | Leaves | Then you |
| --- | --- | --- | --- |
| [0 Requirements](prompts/0-requirements.md) | The feature request | An answer in the chat, or `REQUIREMENTS.md` | Approve the requirements |
| [1 Plan](prompts/1-plan.md) | `FEATURE_DIR` | `PLAN.md`, `TASKS.md` | Approve the plan |
| [2 Test](prompts/2-test.md) | `FEATURE_DIR`, `TASK_ID` | A commit with failing tests | |
| [3 Build](prompts/3-build.md) | `FEATURE_DIR`, `TASK_ID` | A commit that makes them pass | |
| [4 Review](prompts/4-review.md) | `FEATURE_DIR` | `REVIEW.md` | Set the `Decision` of each finding |
| [5 Fix planning](prompts/5-fix-planning.md) | `FEATURE_DIR` | Fix tasks in `TASKS.md` | Approve the tasks by committing them |
| [6 Fix execution](prompts/6-fix-execution.md) | `FEATURE_DIR`, `TASK_ID` | A commit with a failing test, one with the fix | |
| [7 Verification](prompts/7-verification.md) | `FEATURE_DIR` | `VERIFICATION.md` | Go on, or go back to stage 5 |
| [8 Learn](prompts/8-learn.md) | `FEATURE_DIR` | Proposals in `LEARNINGS.md` | Set the `Status` of each one |
| [9 Apply learnings](prompts/9-apply-learnings.md) | `LEARNING_IDS` | Lint rules, scripts or tests | |

- Stages 2 and 3 run once for each task, and stage 6 once for each fix task.
- Stage 0 answers in the chat. Name the feature directory and add "in direct-write mode", and it
  writes `REQUIREMENTS.md` there. Change its `Status` to `APPROVED` and commit it. Stage 1 then takes the
  requirements from it, also in a new session.
- To reject requirements or a plan, change the `Status` in `REQUIREMENTS.md` or `PLAN.md` to `REJECTED`, and
  commit the file with your reason in the message. Then do stage 0 or 1 again. The loop
  does not start with a rejected plan.
- Stage 4 answers with the report. Add "in direct-write mode" and it writes `REVIEW.md`.
- Findings start as `PENDING`, and stage 5 plans only those that you change to `APPROVED`.
  The other answers are `REJECTED` and `DEFERRED`. Learnings work the same way, from
  `PROPOSED`.
- A finding with `Leads to: learning` needs a rule, a test or an instruction instead of a
  correction. If you approve it, stage 5 leaves it to stage 8.
- If no approved finding needs a fix, skip stages 5 to 7. If stage 7 says `BLOCKED`, provide what is
  missing and repeat it.
- To repeat a task, revert all its commits. Its box must be `- [ ]` again.
- IDs are never used again: `AC-01`, `T01`, `FIX-001`, `R-001`, `L-001`.

```mermaid
flowchart TD
    R[Requirements] --> A[Plan]
    A --> P{Human Approval}
    P --> B[Test]
    B --> C[Build]
    C --> D[Check]
    D --> E[Review]
    E --> F[Human Triage]
    F --> X[Fix Planning]
    X --> Y{Human Approval}
    Y --> G[Fix Execution]
    G --> H[Verification]
    H --> I{Approved?}
    I -->|No| X
    I -->|Yes| J[Learn]
    J --> K[Learning Proposals]
    K --> L{Human Approval}
    L -->|Approved| M[Apply Learnings]
    L -->|Deferred| N[LEARNINGS.md]
    M --> O[Validate Prevention]
    O --> N
    N --> R
    M -.-> B
    M -.-> D
    M -.-> E
```

`templates/` has the structure of each file that a stage writes. `examples/` has short
samples, for an imaginary bank. Where the two differ, the template is right.

## The loop

`scripts/ralph.sh` does the open tasks of `TASKS.md` without you. Run it in your project, on the
feature branch:

```sh
~/software-production-line/scripts/ralph.sh .production-line/features/bookmarks 3
```

```text
ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <arguments for the agent>]
```

It does at most 10 tasks unless you say otherwise. `T01` tasks take two sessions, stages 2 and 3,
and `FIX-001` tasks one, stage 6.

**Before the first session** it wants `PROJECT.md` and `PLAN.md` approved and committed, the files that
`Check` and `Test report` run committed, valid artifacts, an allowed branch, no uncommitted changes,
checks that pass, and a valid test report without failures. Only one loop can run in a worktree.

**After each session** it verifies the result itself, with Git and exit codes:

- There is a commit, on the same branch, without a merge or rewritten history, and no file is
  left behind. The Git configuration and hooks are the same.
- No session changed a file under `Gate paths` or an approved artifact, unless the task has it
  under `May change`. Only the box of the task changed in `TASKS.md`.
- Stage 2 changed a test, and its red is valid. After stage 3 the checks pass, and stage 3 changed
  no test.
- A fix has a commit with only its test, whose red is valid, and then the correction.

It warns, but goes on, if a session deleted tests, deleted files that were not in Git, or changed a
`.gitignore`.

**Red is valid** only if the new tests ran and failed. The loop compares the test report of the
commit before the tests with two reports of the commit with them. That takes up to three more runs
of all tests for each task.

- Before the tests, nothing failed. With them, the checks fail.
- At least one test is `failed` that is new, or that passed before and also fails with only the
  changes that the task made under `Test paths`, and none is `error`. So a test that the code
  breaks does not count. For this, if no new test failed, the loop makes a commit without a branch
  with these changes, and reports it once. With `Test paths: none` only a new test counts. A
  changed test that needs a new declaration cannot run alone, so such a task needs a new test too.
- Every new test is `failed`, and no earlier test is gone or became `skipped`, unless the task
  names it under `Red exceptions`. You approve those with the task.
- Both reports with the tests have the same results.
- Every commit of stage 2 has its trailer.

Under `Red exceptions`, each ID is on its own line, exactly as in the report. Put no backticks
around it, because they count as a part of the ID.

The loop prints the verdict with the path of its evidence,
`production-line-red/<feature>-<task>` in the Git directory. This file has the two commits, the
three reports, the report with only the changes of the tests if there is one, and the reasons, for accepted and rejected reds. It does not have the output of the
tests, which can contain secrets. It is not committed, and the next verdict on the task replaces
it. If there is no verdict, for example because a report is not valid, there is no file.

**It stops at the first problem.** The last line is the result:

| Last line | Exit code |
| --- | --- |
| `ralph: DONE: no open tasks` | 0 |
| `ralph: LIMIT: 3 tasks finished, next is T04` | 0 |
| `ralph: FAILED T04 3-build: the checks fail` | 1 |
| `ralph: FAILED T04 2-test: red is not valid: a new test did not fail, it is passed: <ID>` | 1 |

**For a program,** set `PL_EVENTS_FILE` to a file. The loop then also appends what happens to it, one
line of JSON for each event, because a session can print the same lines as the loop. `spl loop` reads
them. The output and the exit code stay the same. No session, check or test gets the variable.

```sh
PL_EVENTS_FILE=/tmp/events.jsonl ~/software-production-line/scripts/ralph.sh .production-line/features/bookmarks 3
```

```json
{"v":1,"event":"start","feature":".production-line/features/bookmarks","sha":"<commit>"}
{"v":1,"event":"session","task":"T01","stage":"2-test","sha":"<commit before it>"}
{"v":1,"event":"red","task":"T01","valid":true,"evidence":".git/production-line-red/bookmarks-T01"}
{"v":1,"event":"accepted","task":"T01","stage":"2-test","sha":"<last commit>"}
{"v":1,"event":"warning","text":"flock is not installed, so make sure that no other loop runs here"}
{"v":1,"event":"end","outcome":"FAILED","task":"T01","stage":"3-build","reason":"the checks fail","sha":"<last commit>"}
```

- `v` is the version. It changes if a field gets another meaning or an event goes away, but not for a new
  field or event, so leave out what you do not know.
- `outcome` is `DONE`, `LIMIT`, `FAILED`, `CANCELLED` (Ctrl+C or a signal) or `USAGE` (wrong arguments,
  the only event then). If there is no whole `end`, the loop was killed or could not write.
- A field that has nothing to say is missing: a failure before the first session has no `task`, and one
  between two tasks no `stage`. A red that is not valid has its `reason`.
- The texts are not redacted. If the loop cannot write to the file, it warns once and goes on without it.

After an interruption, start it again: it goes on with the stage that is missing, and first checks
what the last session did. A failure stays until you remove the problem or commit on top, which
means that you have seen it. The exception is a rejected red, for `T` and `FIX` tasks: a commit on
top does not accept it. For this, the loop keeps a small state file in the Git directory until it
accepts a session. A red is judged with the `Test paths` as they were before the first commit of
the task. The state records which project file was active, so moving it over a fallback
cannot change the verdict. After a full revert the next attempt uses today's settings.
If the loop was killed, start it once before you commit: it cannot tell your
commits from those of the session yet. After a kill in stage 2, a commit on top that has no trailer
and changes a test makes red not valid; with `Test paths: none`, every such commit does. It never
throws away uncommitted work. If tracked files have changes, it lists them and stops.

To judge a red, the loop looks at older commits. If the check or the test report changes tracked
files there, it puts these changes in a Git stash, goes back to your branch and names the stash. If
a new file of theirs blocks the way back, also an ignored one, it stays on the older commit and says
so: remove the file and switch back. It never replaces an ignored file to switch, in either
direction. It also stays there, and makes no stash, if they put a directory where a tracked
file was, or a file or a link where a tracked directory was, or removed a file from Git and left or
wrote one at its path, because a stash could take or remove files that Git does not track. Save what you need from there, restore the tracked files and switch back.

**After a rejected red,** revert or remove the commits of the task. Then it starts again. If the
only reason is a commit without its trailer, take away just that one.

If the report script or the `Red exceptions` were wrong, correct them too. The correction alone
does not help, because the loop judges the old commits with what they contain: a task with a
rejected red starts again, also after a correction of the report script.

**What it does not protect you from:** the allowed commands are not a sandbox, because `make` or
`npm run` can start anything. It never pushes, and it blocks `git push` in the sessions, but not
if your Git configuration has a `pushurl` or `pushInsteadOf`: then it warns. It cannot prove that
a person wrote an approval. A fix task without a regression test may change tests, and with
`Test paths: none` the red of a fix is not judged. Without its state file, for example in another
clone, the loop does not judge the commits of a session that have no trailer, and it accepts a
rejected fix if there is a commit on top. A valid red proves that a test failed, not that it checks
the right thing. Use a container for code that you do not trust, and read the commits before you
merge.

## The terminal app

`spl` shows in a terminal where a feature stands, what it changes, and what the sessions of the loop
took and cost. It is optional: no stage and no script needs it, and only `spl` needs Go, 1.27 or newer.
It was tried on Linux only. Build it from your clone into a directory of your `PATH`:

```sh
go build -C ~/software-production-line/spl -o ~/.local/bin/spl ./cmd/spl
spl version
```

Build it again when you update the clone. `spl version` also names the framework whose loop `spl` runs: the
clone that it was built from. If you moved that clone or want another one, set `SPL_FRAMEWORK_DIR`:

```sh
export SPL_FRAMEWORK_DIR=~/software-production-line
```

Run the commands in your project:

- `spl` opens [the app](#the-screens), if you are in a terminal.
- `spl init` gets a project ready that has no `PROJECT.md` yet, and refreshes one that is outdated. See [Starting a project and a feature](#starting-a-project-and-a-feature).
- `spl feature new <slug>` makes the branch and the directory of a new feature. In a terminal the app then asks for your request.
- `spl status [--json] [feature-dir]` prints the next stage or decision, and what blocks it. Without a
  directory, the name of the branch says which feature.
- `spl diff <from> <to>` prints what changed between two points: `merge-base`, `reviewed` or `verified` (the
  commits in `REVIEW.md` and `VERIFICATION.md`), a fix such as `FIX-001`, `head`, `worktree`, or any commit.
- `spl decide <file> <id> <status>` shows a file with something that you decide, and
  [writes the decision](#deciding) when you press the key for it. The ID is that of a finding, a learning or a new
  fix task, or `Status` for the whole file.
- `spl continue [feature-dir]` opens the app with the next step: your decision, the conversation with the agent, or the
  session that `y` starts. See [Going on](#going-on).
- `spl loop [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]` runs
  [the loop](#the-loop) and records it. The arguments, the output and the exit code are those of `ralph.sh`.
  Without `--agent` it follows [the rules for the agent](#which-agent-runs-a-session), if there are any.
- `spl route preview --stage <stage> [--task <id>] [--agent <name or path>] [feature-dir] [-- <agent arguments>]`
  shows [which agent a session would get](#which-agent-runs-a-session) and why, and starts nothing.
- `spl import <feature-dir>` adds the sessions and decisions that only the commits of the branch show.
- `spl metrics [--export json|csv] [--feature <dir>] [--risk <risk>] [--stage <stage>] [--model <model>]`
  prints the figures as text, or exports them with every attempt behind them.
- `spl version` prints the version and the directory of the framework.

```sh
spl init
spl feature new bookmarks
spl status
spl diff merge-base worktree
spl decide .production-line/features/bookmarks/PLAN.md Status APPROVED
spl continue .production-line/features/bookmarks
spl loop .production-line/features/bookmarks 3
spl route preview --stage 2-test --task T01 .production-line/features/bookmarks
spl import .production-line/features/bookmarks
spl metrics --feature .production-line/features/bookmarks
spl metrics --export csv > ~/metrics.csv
```

Only what you committed is decided. So for the stages that the loop does not run, `spl status` also names `PROJECT.md`, the plan and the
other files that the stage goes by if they are not as in the last commit. Stage 9 commits, so it also waits until your
own changes to files in Git are committed or put away. If stage 9 fails, its commits stay, and `spl` starts nothing over them
until [you have looked at them](#going-on).

### The screens

`spl` opens with the status of the feature. If the branch names none, choose one from the list.

| Key | Screen | What you see |
| --- | --- | --- |
| | Home | The next stage or decision, and what blocks it |
| `d` | Diff | What the feature changes, or the difference between two other points |
| `f` | Findings | The findings of `REVIEW.md`, and which are stale. `enter` opens the diff at the line, with the finding under it. See [Deciding](#deciding) |
| `enter` | Decision | What you have to decide next, if that is the next step. See [Deciding](#deciding) |
| `enter` | Conversation | The one with the agent about the requirements and the plan, if that is the next step. See [Planning](#planning) |
| `enter` | Next session | What runs next and with which agent, if that is the next step. Only `y` starts it. See [Going on](#going-on) |
| `n` | New feature | Asks for its name, and goes on with [the conversation](#planning). See [Starting a project and a feature](#starting-a-project-and-a-feature) |
| `m` | Metrics | The figures, the attempts and the decisions. `enter` opens an attempt with its log |
| `l` | Log | What the session does that the app started. See [Following a session](#following-a-session) |

`?` shows all keys of a screen, `esc` goes back and `q` quits. The home screen reads the status again when
you come back to it, and when you press `r`.

### Starting a project and a feature

```sh
spl init
git add .production-line && git commit -m "chore: the scripts of the production line"
spl feature new bookmarks
```

**`spl init`** does [the project onboarding](#project-onboarding) in a terminal. It shows which tool, model and effort the
session gets, which is [your own default](#which-agent-runs-a-session), and starts it when you press `enter`. The agent writes
`PROJECT.md`, and the scripts for the checks and the test report if the project needs them. Read what it says at its end, and
press `enter` again. The screen begins with `Check`, `Test report`, `Allowed commands`, `Test paths` and `Gate paths`, and `a`
[approves the file](#deciding) and commits it.

- **You commit the scripts.** `spl` commits only `PROJECT.md`, because that is the file with your decision. The loop also wants
  the scripts in Git that `Check` and `Test report` run. The screen names those that are not there yet, and `spl` names them
  again after your approval. Read them first, because the sessions run them.
- If you leave without a decision, `spl init` shows the same file again, without another session. If the session fails, or you
  stop it with Ctrl+C, there is nothing to approve: look at `git status`, and delete what it left before you start again.
- The session may not commit. If it does, `spl` does not go by that `PROJECT.md`, whatever its `Status` says, until
  [you have looked at the commit](#planning).
- Without a branch, with other files staged or in the middle of a merge you could not approve the file, so then no session starts.

**If `PROJECT.md` is approved already**, `spl init` only says so, unless the loop would refuse the file because it is outdated: a
committed change of a file under `Sources`, or an unknown commit in `Discovered at`. Then it names the reason, and `enter` starts
an agent that refreshes the file. Your approved version stays in the last commit until you approve the new one, and the screen of
the decision begins with what changed since then, after the settings.

- **Changes of your own come first.** If you have changed `PROJECT.md` and not committed it, `spl init` shows that version for your
  approval and starts no session, because the agent would write over it. If it is outdated too, `spl init` says so after your
  approval. If somebody changes the project while `spl init` waits for your `enter`, it starts nothing.
- **If you stop the session, or `spl` does not accept it,** the file can be half changed. `spl` does not take that back itself. It
  prints the command that does: `git restore --staged --worktree .production-line/PROJECT.md`. Until you run it, `spl init` shows
  the file as it is, with a note about that session, and starts no new one.
- The refresh is about the last commit, so `spl init` warns you about changes that are not committed.
- If a loop was killed in a session that changed a source, the loop can look at that session only after the refresh. `spl init`
  shows what to look at before you press `enter`.

**`spl feature new bookmarks`**, or `n` on the home screen, makes the branch `feature/bookmarks` and the directory `bookmarks`
under `Features`, and opens [the conversation](#planning), which asks for your request. Without a terminal it only makes the two.
A name has small letters, digits and hyphens.

It starts from the branch where you are, and says so if that is not the base branch. It changes nothing and names the reason if
that is a protected branch, if files in Git have changes that are not committed, if `PROJECT.md` or a script of the loop is not
approved and committed, if a session is running, or if the branch is there already, also if Git knows it only from `origin`. New files that Git does not know are no reason. They stay where they are.

### Planning

You can do stages 0 and 1 in one conversation with the agent, without leaving `spl`. [`spl feature new`](#starting-a-project-and-a-feature)
opens it for a new feature, and `enter` on the home screen goes on with it.

Before the first session starts, the screen shows the tool, the model and the effort with
[the rule for each](#which-agent-runs-a-session). They stay the same for the whole conversation.

1. Write your request, and send it with `ctrl+s`. `spl` puts your words into `REQUIREMENTS.md` first, and no session may
   change them.
2. The agent answers, or asks something. `enter` opens the text for your next message.
3. Once `REQUIREMENTS.md` is complete, `enter` opens [the decision](#deciding). If you ask for changes, the agent gets your
   text at once. If you approve, it gets stage 1 and writes `PLAN.md` and `TASKS.md`.
4. You decide about the plan in the same way. Its approval ends the conversation.

**Nothing that you or the agent write in the conversation is an approval.** Only the key on the screen of the decision is
one. If a session sets the `Status` itself, changes your request or other files, or commits, `spl` says so and does not go
on to the next stage. After a commit, or a change of the branch or the settings of Git, it starts no turn until you have
looked at that: take it back, or make a commit on top.

As long as a commit of such a session is the last one, it is also a blocker of the next action (`unseen`). Until you have
looked at it, you can decide nothing, and neither `spl loop`, another session nor a new feature starts. The same is true for a
commit of [`spl init`](#starting-a-project-and-a-feature) or of any other stage outside the loop, and of stage 9 if `spl` did not accept it. This holds for each of its commits, so also if you take
back only some of them, go to another branch, or move them with `git rebase` or `git cherry-pick`. The message names the
commit to go back to. If nothing is wrong, `git commit --allow-empty -m "I have seen it"` is enough. `ralph.sh` alone does
not know it, so look before you start that. `spl` does not see a commit that a session makes in another worktree.

If a version is missing or not complete, the next action stays where it is, and the screen says what is missing. The agent
goes on when you leave the screen with `esc`. `x` cancels it, after one question that only `y` answers with yes. While it
works, `q` and Ctrl+C ask the same question, and `spl` stays open. As long as the conversation is open, `enter` on the home
screen leads back to it, also for a decision. If a session fails or you cancel it, nobody knows if it has read your message,
so the message is there to send it again. If you start `spl` again, a new conversation goes on with what the
files have. `spl` records every turn as a session of its stage.

After a new start, `spl` knows only the files, the commits and which of them a session made:

- If `spl` was killed during a session (`kill -9`, or the computer went off), it does not know a commit of that session. So
  read `git log` before you go on.
- If a session changed your request and you quit before your next message, the changed words count as yours. So read the
  request again before you approve the requirements.
- If you approved new requirements and quit before the new plan was there, an old plan that is `APPROVED` counts again.
  Send it back with `spl decide <PLAN.md> Status PROPOSED`. Then the conversation goes on with stage 1.

An adapter whose agent cannot go on with a conversation turn by turn gets the whole terminal, and `spl` says that before.
You talk with the agent on its own screen, and are back in `spl` once you leave it. Then you decide there as above, and the
next stage is a new session. The `Stage timeout` does not end an agent while it has the terminal, because you would lose
the conversation while you write. If the adapter can do neither, `spl` names it and starts nothing. `RUN.md` or
[your own default](#which-agent-runs-a-session) can choose another tool for `Planning`.

### Going on

`enter` on the home screen always does the next step, from the request to the last learning, and `spl continue` opens the app
with it. If that is a decision or the conversation, its screen opens. If it is a session of an agent, `spl` first shows what it
would start: the stage and its task, the tool, the model and the effort with [the rule for each](#which-agent-runs-a-session),
the fallbacks, and what you have to know before that. It never asks for a tool or a model. To change them, change the rules.

Only `y` starts it, and only once the footer names it: after 0.7 seconds without a `y`, so nothing that you typed before
starts a session. For a task that is stages 2 and 3, or the fix, of this one task in the loop, as with
`spl loop <feature-dir> 1`. For any other stage it is one session. [The log](#following-a-session) opens, and at the end it
says what you can do now. `esc` leads back to the home screen, and `enter` does the next step.

- **Your yes is for what you saw.** If the commit, the branch, the next step or a route is another one by then, nothing starts.
  `spl` shows the new step, and `enter` and `y` start that one.
- **Nothing goes on over a commit that `spl` did not accept.** If a session outside the loop commits something that it may not,
  or stage 9 fails after a commit, `spl` starts no session and opens no decision until you have looked at it: take it back, or
  make a commit on top, as [in the conversation](#planning).
- If the last session outside the loop was not accepted, or `spl` was killed while it ran, the screen says so before you start
  the next one. Its files can still be there.
- A review and a verification are about the last commit. The screen names what you have not committed.
- `spl` commits no report. After stage 7, read `VERIFICATION.md` and commit it yourself. Until then the screen reminds you.
- Until the session runs, `x`, `q` and Ctrl+C ask if you want to cancel the start.

### Following a session

While the app runs the loop or a stage, the log shows what the agent says and uses, the verdicts of the loop and its
warnings. It goes on at its end, unless you scroll up. `esc` only goes back: the session goes on, and `l` on the home
screen opens the same log again.

`x` cancels, after one question that only `y` answers with yes. `spl` then ends all processes of the session, which can
take a few seconds, and the metrics have it as cancelled. While a session runs, `q` and Ctrl+C ask the same question, and
the app stays open. If you close the terminal or end `spl` with a signal, it cancels the session first.

After every end the log says what you can do now, for example how to revert the commits of a task whose red was rejected.
If stage 2 ended early after it had committed a test, the next run goes on with stage 3, so the text also says what to do
if tests are missing. It also names the files that a session left, and how to put them away, because the loop does not
start with them. If a merge is among the commits of a session, the text goes back to the commit before the session in place
of a revert, keeps everything in another branch first, and says how your own commits come back. If somebody kills only the
loop, its session goes on, and `x` still ends it.

What an adapter without events prints is in this log too, and so is what the checks print after it. With events, the
checks and the test report show there only after a failure, with their last lines. The log of the attempt in the metrics
has all that they print. If a log gets very long, the screen keeps only its last part. If an adapter prints faster than
`spl` can read, the log leaves out the lines from there to the next session, and says how many.

### Deciding

**Only you decide, with a key.** If the next step is a decision, `enter` on the home screen opens it. It shows the
files as they will be committed, and these keys write the value, check it with `scripts/artifacts.sh` and commit:

| Key | Value | For | Commit |
| --- | --- | --- | --- |
| `a` | `APPROVED` | The requirements, the plan, `PROJECT.md`, a finding, a learning or new fix tasks | That file. `PLAN.md` and `TASKS.md` go together |
| `c` | `PROPOSED` | The requirements or the plan, to ask for changes | The same, with your text in the message |
| `r` | `REJECTED` | All but `PROJECT.md` and fix tasks. The requirements and the plan need a reason | The same, with your reason in the message |
| `d` | `DEFERRED` | A finding or a learning | That file |

You can decide a finding next to its code too. Choose it in the findings (`f`) and press `enter`: the finding is under its
diff, and `a`, `r` and `d` decide it there while the diff stays open. `enter` shows all of `REVIEW.md`, which is the file
that gets into the commit, and has the same keys. In a terminal with fewer than 16 lines only that screen has them. If the
file has other changes that are not committed yet, a line above the finding or the learning names them, because they get
into the commit too.

Fix tasks have no status: the commit is their approval. So for them the screen shows what is new in `TASKS.md` since the
last commit, and `a` commits all of that together. It warns you if something else in the file changed too, and if the box
of a new task is ticked already. If a task is not right, correct it in the file first. You can still commit `TASKS.md`
yourself. The loop takes that as well, but the metrics count only the key as a decision, and your own commit as a manual
one.

`spl decide` opens the same screen for one of them, with only the key for the status that you name. So there is no way
to decide in a script: `spl` refuses without a terminal, and in a session of an agent (if `PL_TASK` or `PL_STAGE` is
set).

`spl` never pushes, and commits exactly the text that it showed. It refuses if a file changed since you saw it, and then
shows the new version, if other files are staged or Git ignores the file, if a loop is running, and if `HEAD` is on no
branch. It also refuses in two cases in which an agent can have decided something:

- **The file has another decision that no commit has,** for example because a review set a finding to `APPROVED` itself. The
  decision would commit that one too. Take it back in the file, or commit it yourself if it is yours.
- **The loop did not accept its last session,** and you have not looked at it yet. Any commit on top tells the loop that you
  have. So look at the commits of that session first. Then start the loop again, take them back, or say that you have seen
  them: `git commit --allow-empty -m seen`.

If the loop was killed in the middle of a session, only the loop can look at that first, and a commit on top does not help.
So start it once before you decide. If it cannot start because `PLAN.md` or `PROJECT.md` is not approved, you can decide that
first, and nothing else. The screen then shows what has changed in these files since the session began, and names the other
files that were committed since then. Look at them too (`git diff` with the commit that it names), because the loop stops at
its next start and names only the first commit that it refuses. If everything is right, commit on top then. If the directory
of the feature has another name now, the loop cannot look any more. Then look yourself, and remove the file that `spl` names.

If the last session outside the loop was not accepted, or `spl` was killed while it ran, the screen says so before you start
  the next one. Its files can still be there.
- A review and a verification are about the last commit. The screen names what you have not committed.
- `spl` commits no report. After stage 7, read `VERIFICATION.md` and commit it yourself. Until then the screen reminds you.
- Until the session runs, `x`, `q` and Ctrl+C ask if you want to cancel the start.

### Following a session

While the app runs the loop or a stage, the log shows what the agent says and uses, the verdicts of the loop and its
warnings. It goes on at its end, unless you scroll up. `esc` only goes back: the session goes on, and `l` on the home
screen opens the same log again.

`x` cancels, after one question that only `y` answers with yes. `spl` then ends all processes of the session, which can
take a few seconds, and the metrics have it as cancelled. While a session runs, `q` and Ctrl+C ask the same question, and
the app stays open. If you close the terminal or end `spl` with a signal, it cancels the session first.

After every end the log says what you can do now, for example how to revert the commits of a task whose red was rejected.
If stage 2 ended early after it had committed a test, the next run goes on with stage 3, so the text also says what to do
if tests are missing. It also names the files that a session left, and how to put them away, because the loop does not
start with them. If a merge is among the commits of a session, the text goes back to the commit before the session in place
of a revert, keeps everything in another branch first, and says how your own commits come back. If somebody kills only the
loop, its session goes on, and `x` still ends it.

What an adapter without events prints is in this log too, and so is what the checks print after it. With events, the
checks and the test report show there only after a failure, with their last lines. The log of the attempt in the metrics
has all that they print. If a log gets very long, the screen keeps only its last part. If an adapter prints faster than
`spl` can read, the log leaves out the lines from there to the next session, and says how many.

### Deciding

**Only you decide, with a key.** If the next step is a decision, `enter` on the home screen opens it. It shows the
files as they will be committed, and these keys write the value, check it with `scripts/artifacts.sh` and commit:

| Key | Value | For | Commit |
| --- | --- | --- | --- |
| `a` | `APPROVED` | The requirements, the plan, `PROJECT.md`, a finding, a learning or new fix tasks | That file. `PLAN.md` and `TASKS.md` go together |
| `c` | `PROPOSED` | The requirements or the plan, to ask for changes | The same, with your text in the message |
| `r` | `REJECTED` | All but `PROJECT.md` and fix tasks. The requirements and the plan need a reason | The same, with your reason in the message |
| `d` | `DEFERRED` | A finding or a learning | That file |

You can decide a finding next to its code too. Choose it in the findings (`f`) and press `enter`: the finding is under its
diff, and `a`, `r` and `d` decide it there while the diff stays open. `enter` shows all of `REVIEW.md`, which is the file
that gets into the commit, and has the same keys. In a terminal with fewer than 16 lines only that screen has them. If the
file has other changes that are not committed yet, a line above the finding or the learning names them, because they get
into the commit too.

Fix tasks have no status: the commit is their approval. So for them the screen shows what is new in `TASKS.md` since the
last commit, and `a` commits all of that together. It warns you if something else in the file changed too, and if the box
of a new task is ticked already. If a task is not right, correct it in the file first. You can still commit `TASKS.md`
yourself. The loop takes that as well, but the metrics count only the key as a decision, and your own commit as a manual
one.

`spl decide` opens the same screen for one of them, with only the key for the status that you name. So there is no way
to decide in a script: `spl` refuses without a terminal, and in a session of an agent (if `PL_TASK` or `PL_STAGE` is
set).

`spl` never pushes, and commits exactly the text that it showed. It refuses if a file changed since you saw it, and then
shows the new version, if other files are staged or Git ignores the file, if a loop is running, and if `HEAD` is on no
branch. It also refuses in two cases in which an agent can have decided something:

- **The file has another decision that no commit has,** for example because a review set a finding to `APPROVED` itself. The
  decision would commit that one too. Take it back in the file, or commit it yourself if it is yours.
- **The loop did not accept its last session,** and you have not looked at it yet. Any commit on top tells the loop that you
  have. So look at the commits of that session first. Then start the loop again, take them back, or say that you have seen
  them: `git commit --allow-empty -m seen`.

If the loop was killed in the middle of a session, only the loop can look at that first, and a commit on top does not help.
So start it once before you decide. If it cannot start because `PLAN.md` or `PROJECT.md` is not approved, you can decide, and
a note above the file says what happened. At its next start the loop checks your commits together with those of the session,
and can stop because of them. If it names only what you did, a commit on top is enough then.

If the last session outside the loop was not accepted, or `spl` was killed while it ran, a note above the file says so, because
that session can have written the file. If somebody saves a file at the last moment, that edit is not in the commit and stays on the disk as a change.

The hooks of your project run, and can refuse the commit or change its message. The decision is taken back if the
artifact check or a hook fails, if a hook changes a file of the commit, if somebody else commits in the meantime, and if
you stop `spl` with Ctrl+C, close the terminal or end it with a signal. If the project has a hook for commits, Git has
to be 2.36 or newer.

After a request for changes, stage 0 or 1 is the next step again until there is a new version. Each version of a plan that
you approved, sent back or rejected is a commit, and the loop starts only with an approved
one.

### Which agent runs a session

`.production-line/RUN.md` can name the tool, the model and the effort for the sessions of a project. You write and
commit it. [templates/RUN.md](templates/RUN.md) has every kind of rule:

```markdown
# Run

## Routing

- Planning: claude, opus, high
- Risk High: claude, opus, high; codex, -, high
- Stage 2-test: claude, -, medium
- Stage 4-review: codex, -, high
```

A task can have a route of its own in `TASKS.md`, for example `Route: codex, -, high`. Your own default for all
projects is in `~/.config/spl/config.toml`:

```toml
[route]
default = "claude, sonnet, medium"
```

The first of these that applies chooses the tool:

1. `--agent` on the command line. Then no rule counts, and the arguments after `--` go to that adapter.
2. The `Route` of the task.
3. The rule for its `Risk`. A stage without a task takes the highest risk of the open tasks.
4. The rule for the stage. `Planning` is the one for stages 0 and 1, which share a conversation.
5. Your own default.
6. `$PRODUCTION_LINE_AGENT`, and without it Claude Code.

- `-` leaves the model or the effort to the next rule that applies and has the same tool, and else to the tool. In the
  example, `2-test` for a task with a low risk gets the model `sonnet` from the default.
- After `;` come the fallbacks, in their order. So far they are only shown, and the first one runs.
- Without `--agent`, arguments after `--` are refused if the sessions need more than one tool, or if they set the model
  or the effort that a rule sets too.
- A tool is a file in `adapters/` of the framework, without `.sh`. An adapter of your own, in another directory, works
  only with `--agent` or `$PRODUCTION_LINE_AGENT`.

`spl route preview` shows the result with the rule behind each value, and the command that the adapter would run. It
fails if an adapter is not there or does not support what a rule asks for. An adapter without the line
`# production-line-adapter: 2` is never started for this, and a rule cannot set its model or effort.

`spl loop` follows these rules. Before it starts, it checks the sessions of all tasks that it may do, and refuses
if one of them could not start or if `RUN.md` is not committed. If no rule applies to them, it starts the agent as
`ralph.sh` does. For the rules without a record, use `ralph.sh --agent route`, which needs `spl` in your `PATH`.

Only you change `RUN.md`: the loop stops a session that does it, also through a link or a submodule. `spl` takes only a
regular file with the content of the last commit.

### What it records

**Only `spl loop` records what a session took and cost.** `ralph.sh` alone records nothing, and neither do
sessions that you start by hand. For those, run `spl import` on the branch of the feature **before you merge
it**, because commits that the base branch has do not count. It finds them by their trailers.

Git does not say how long an imported session took, which agent it was or what it cost, and a session that
committed nothing is missing. Two sessions of the same stage can look like one.

The database is `spl/spl.db` in the Git directory of your project, and the logs of the sessions are in
`spl/logs/` there. All worktrees share them, and Git never commits or pushes them, so another clone does not
have them. `spl` replaces the secrets that it recognizes with `[redacted]`. It can miss one, so read a log
before you share it.

### Reading the metrics

- Without `--feature` they are about the whole project. A feature is its directory, such as `docs/tips`, and
  `--risk ""` finds the attempts whose risk is unknown. The decisions follow only `--feature`.
- If nothing has the value of a filter, `spl` warns and names the values that there are. The exit code is
  still 0.
- A model has the name that the agent reported or, if it reported none, the one that you asked for. The screen of
  an attempt shows both if they differ. An attempt from before `spl` kept both has only one of them.
- "First pass" is the share of finished tasks that needed no second attempt.
- The app and the exports mark imported attempts. A task that only an import shows is left out of the first
  pass, and one that is partly imported never counts as passed. The cost per task leaves out every task
  with an imported session.
- With a filter for the risk, stage or model, an export can hide the imported session that is the reason
  why the cost per task leaves a task out.
- A cost of Claude Code is an estimate, and Codex gives none. A total without all costs is called partial.

## Configuration

The scripts read these lines of `PROJECT.md`. Lists are separated by commas, and paths are Git
pathspecs.

| Key | Required | Example |
| --- | --- | --- |
| `Status` | yes | `APPROVED`, set by a person |
| `Discovered at` | yes | The full SHA of the commit that was read |
| `Check` | yes | `.production-line/check.sh` or `make check`, without shell operators |
| `Test report` | yes | `.production-line/test-report.sh`, which writes the result of each test, without shell operators |
| `Base branch` | yes | `main` |
| `Protected branches` | no | `release/*` |
| `Test paths` | yes | `*_test.go, testdata/`, or `none` if tests are inside source files |
| `Gate paths` | yes | `Makefile, .github/workflows/` |
| `Allowed commands` | yes | `go test, make lint`: the beginnings of allowed command lines |
| `Sources` | yes | The files that define commands, gates and conventions |
| `Features`, `Learnings` | yes | `.production-line/features`, `.production-line/LEARNINGS.md` |
| `Stage timeout`, `Check timeout` | no | `60m`, `30m` (the defaults) |

What `Check` and `Test report` run is a gate too: every file of the project that a word of the
command leads to, also through links, and the command itself if `PATH` finds it in the project.
Such a file must be committed, or the loop does not start. A tool in a directory that Git ignores,
for example in a local environment on `PATH`, stops it: call a committed script instead, or use a
tool from outside the project. The loop checks the selection again before each run.
Adding an executable earlier on `PATH` cannot silently replace a protected command.

`PROJECT.md` is searched in `$PRODUCTION_LINE_DIR`, `.production-line/` and `docs/`, in this
order. `$PRODUCTION_LINE_AGENT` changes the default agent.

Four scripts are also useful alone, in your project:

- `scripts/check.sh` runs the `Check` of the project. A check that cannot run is a failure.
- `scripts/test-report.sh` runs the `Test report` of the project, and prints the report or the
  reason why it is not valid.
- `scripts/artifacts.sh [feature-dir]` finds duplicate IDs, unknown statuses and broken
  references in the artifacts.
- `scripts/session-text.sh <feature-dir> <task or -> <stage>` prints the text that a session of a
  stage gets, for example `T01 2-test` or `- 4-review`, and starts nothing. Stage 0 needs the request in
  `REQUIREMENTS.md` of the feature, and stage 9 gets the approved learnings that name no commit yet.
  `- - project-discovery` prints the skill that writes `PROJECT.md`, with the rules of the stages.

### The test report

The command in `Test report` runs all tests and writes one line for each to the file
`$PL_TEST_REPORT`: the result, a tab and the ID of the test. The last line is `complete`, so that
a run that ends too early is noticed.

| Result | Meaning |
| --- | --- |
| `passed` | The test ran and passed |
| `failed` | The test started and did not pass |
| `error` | A test, file or package could not load or start, setup failed, or a test timed out |
| `skipped` | The test was skipped |

A later cleanup cannot turn a setup error into a skip or an ordinary failure.
Report each test under the suite and file that ran it, even if a helper declared it
or its name matches a file. Two different tests never share an ID. A runner may say nothing
about the tests of a skipped group. The report then has one `skipped` line with the ID of the
group.

Keep file, suite and test names distinguishable even when they contain the separator.
Otherwise a new test can take the ID of a removed one across two reports.
An ID is the same in every run, is there only once and has no control characters. The exit code of
the command does not matter.

Start from [templates/test-report.sh](templates/test-report.sh), and try your script with
`scripts/test-report.sh`. The exit code of that one is 0 if the report is valid, also with failed
tests.

## Skills

Each procedure is in one skill. The stages use them, and you can use them alone.

| Skill | Use it to |
| --- | --- |
| [project-discovery](skills/project-discovery/SKILL.md) | Write or refresh `PROJECT.md` |
| [test-driven-development](skills/test-driven-development/SKILL.md) | Write a failing test, then the code |
| [systematic-debugging](skills/systematic-debugging/SKILL.md) | Find the root cause before a fix |
| [code-review](skills/code-review/SKILL.md) | Find what a branch breaks |
| [architecture-review](skills/architecture-review/SKILL.md) | Find what makes the next mistake easy, in a branch, a component or a plan |
| [fix-verification](skills/fix-verification/SKILL.md) | Check that a defect is really gone |
| [engineering-learn](skills/engineering-learn/SKILL.md) | Turn findings into rules that prevent them |

- **Claude Code:** `claude --plugin-dir ~/software-production-line`. They are called
  `/production-line:code-review` and so on, so they replace none of yours.
- **Codex:** `mkdir -p ~/.agents/skills && ln -s ~/software-production-line/skills/* ~/.agents/skills/`
- **Any other agent:** name the file, as in the onboarding above.

The loop puts the skills into the text of the session, so it needs none of this.

## Agent adapters

An adapter starts one session of one agent. `--agent codex` uses `adapters/codex.sh`; a value
with a slash is the path of your own.

| It gets | |
| --- | --- |
| stdin | The complete prompt |
| Current directory | The root of the project |
| Arguments | What follows `--`, for example the model |
| `PL_ALLOWED_COMMANDS` | The commands the session may run, one per line |
| `PL_TASK`, `PL_STAGE` | For example `T01` and `2-test` |
| `PL_USAGE_FILE` | Only from `spl`: a file for the tokens and the cost of the session |
| `PL_SESSION_FILE` | A file for the events of the session |
| `PL_USAGE_READER` | With one of these files: the path of `spl`, which reads what the agent prints |
| `PL_MODEL`, `PL_EFFORT` | The model and the effort of the session |
| `PL_INTERACTIVE=turn` | One turn of a conversation: stdin has the message, and the turn ends with the agent |
| `PL_INTERACTIVE=screen` | The agent uses the terminal itself, and starts with the prompt from stdin |
| `PL_RESUME=<id>` | Go on with this session of the agent |
| `PL_CAPABILITIES=1` | Start nothing, and print what the agent supports |
| `PL_DRY_RUN=1` | Start nothing, and print the command that would run |

It ends with exit code 0 if the session ended normally.

`adapters/route.sh` is no agent. It asks `spl` [which agent gets the session](#which-agent-runs-a-session), and then
starts the adapter of that one.

An adapter that knows the variables from `PL_MODEL` on says so in a line of its own,
`# production-line-adapter: 2`. An older one would ignore `PL_DRY_RUN` and start a real session. Without
these variables, or if they are empty, everything is as before. `PL_CAPABILITIES` prints:

```text
installed: yes
models: any
efforts: low, medium, high, xhigh, max
interactive: turn, screen
resume: yes
tokens: yes
cost: yes
```

- `installed` only says if the program was found. It was not started.
- `models` is a list, or `any` if only the agent itself can refuse a name. `efforts` has every level of the
  agent, and a model can have fewer.
- `interactive` has `turn`, `screen` or both, or is `none`. `resume` is about `PL_RESUME`.
- `tokens` and `cost` say if the agent reports them, as described below.

If the agent does not take what a variable asks for, the adapter starts nothing, prints
`unsupported: <option>` on stderr and ends with exit code 64, also in a dry run. So it does if an argument
after `--` sets the model or the effort that a variable sets too. In the command of a dry run, `<prompt>`
stands for a prompt that would be an argument.

With `PL_USAGE_FILE` the adapter appends one line of JSON for each session. Your own adapter can do the
same, and `null` is for what it does not know:

```json
{"task":"T01","stage":"2-test","tool":"claude","model":"claude-opus-5","tokens_in":35009,"tokens_out":850,"cost_usd":0.1234,"cost_source":"estimated"}
```

`tokens_in` has the tokens from a cache too. `cost_source` is `reported` if the provider says that it charged
the cost, and `estimated` if it was worked out from tokens and prices. Claude Code estimates the cost itself,
and Codex gives none. A stage outside the loop has no `task`. Without `PL_USAGE_FILE` nothing changes.

With `PL_SESSION_FILE` the adapter appends one line of JSON for each thing that the session does. The lines are
the same for every agent, and your own adapter can write them too. What a person sees and the exit code stay
the same. The agent, its commands and the checks of the loop do not get the variable. Every line also has
`task` and `stage`, as here the first one:

```json
{"v":1,"event":"started","task":"T01","stage":"2-test","session":"<ID of the agent, for PL_RESUME>","model":"claude-opus-5"}
{"v":1,"event":"output","text":"I write the test first."}
{"v":1,"event":"tool","name":"Bash","state":"started"}
{"v":1,"event":"tool","name":"Bash","state":"ended"}
{"v":1,"event":"waiting","text":"Which database?"}
{"v":1,"event":"usage","tokens_in":35009,"tokens_out":850}
{"v":1,"event":"ended","cause":"quota","text":"You've hit your session limit · resets 3:45pm"}
```

- `v` is the version. A new field or event does not change it, so leave out what you do not know. A field that
  has nothing to say is missing.
- `task` and `stage` are `PL_TASK` and `PL_STAGE`. All sessions of a loop write to the same file, and without
  them `spl` can only guess which one a line is about. Outside the loop a stage can have no task.
- `name` is what the agent calls its tool, such as `Bash` or `command_execution`. `ended` does not say that the
  tool worked, and a tool that the end of the session stopped has no `ended`.
- `waiting` is a question that the agent asked with a tool for that and that nobody answered. Claude Code has
  such a tool. Codex has none here, so a question of it is only in its `output`.
- `cause` is `none` if the session ended normally. Otherwise it is `quota` (what the account may use is used up),
  `rate_limit` (too many requests for now), `outage`, `context` (the conversation is too long for the model),
  `auth`, `cancelled` (by a signal) or `unknown`. It is `unknown` unless the agent names the cause in a field or
  in a text that `spl` knows. Failing tests are no cause.
- If there is no last `ended`, the session was killed with `spl`. A session with the terminal of the agent, or
  without `PL_USAGE_READER`, has no events at all. Codex does not name its model.
- The texts are not redacted, and one of more than 1 MB is cut.
- A full disk can leave a part of a line, which is no JSON. The next session starts a new line after it.

```sh
ralph.sh .production-line/features/bookmarks 3 -- --model opus
ralph.sh --agent codex .production-line/features/bookmarks
```

- **Claude Code** may edit files and run the allowed commands and some Git commands.
- **Codex** has no list of commands. Its sandbox limits it to the project, and the adapter also
  opens the Git directory, because sessions commit. The sandbox has no network and no
  `localhost`: for tests with a database add
  `-- -c sandbox_workspace_write.network_access=true`, and for a build cache outside the project
  `-- --add-dir <cache>`.

## Architecture

```text
software-production-line/      the framework, the same for every project
  production-line.md           rules of every stage
  prompts/                     contract of each stage: inputs, outputs, when to stop
  skills/                      procedures
  templates/  examples/        structure of the artifacts, and samples
  scripts/                     the loop, the check, the test report and the artifact checks
  scripts/loop/                the parts of the loop, which ralph.sh loads
  adapters/                    one file for each agent
  spl/                         the terminal app, which nothing else here needs

your project/
  .production-line/
    PROJECT.md                 facts, settings and conventions
    check.sh                   the quality gates, if there is no command for them
    test-report.sh             the result of each test, if there is no command for it
    LEARNINGS.md               shared by all features
    features/<feature>/        REQUIREMENTS.md if you want one, PLAN.md, TASKS.md, REVIEW.md,
                               VERIFICATION.md
```

The state of the work is only in files and commits, so every session starts fresh and every step
can be read in Git. The scripts judge results by Git and exit codes, never by what an agent says.

## Migration

For projects that used the version for go-museion:

| Change | What to do |
| --- | --- |
| The scripts need `PROJECT.md` | Run discovery, read it, approve it, commit it |
| `check.sh` no longer knows `make` | Put your commands in the check of the project |
| The loop needs an approved plan | Add `- Status: APPROVED` under the title of `PLAN.md` |
| The loop needs its artifacts in Git | Commit `PROJECT.md`, `PLAN.md` and `TASKS.md` |
| Open boxes must be tasks | Write them as `- [ ] T01 — title`; the loop used to skip others silently |
| Failed verification goes to stage 5, not 6 | Stage 5 plans a new fix task |

Features in `docs/<feature>/` stay there: put `PROJECT.md` in `docs/` as well.

Every project without a `Test report` needs one, or the loop does not start. Refresh `PROJECT.md`
with the skill project-discovery, which adds the setting and writes the script. Read both, approve
`PROJECT.md` again and commit them. Existing `TASKS.md` files stay valid: a task without the field
`Red exceptions` has none. If a task already has its test commit but is not finished, revert or
remove its commits, so that it starts again: the loop cannot make a report of the commits from
before the setting.

## Extension points

- **Another agent:** one file in `adapters/`, or anywhere with `--agent <path>`.
- **A technology:** a skill or instructions in your project, listed in `PROJECT.md` under Agent
  instructions. The framework names no technology.
- **Your gates:** the `Check` of the project, any program with an exit code.
- **Your conventions:** `PROJECT.md`, above all Change together and Prevention mechanisms.

## License

[MIT](LICENSE)
