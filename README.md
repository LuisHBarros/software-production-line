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

Never edit this folder for a project. All that a project needs is in the project.

## Project onboarding

Once for each project, start your agent at the root of that project:

> Follow ~/software-production-line/skills/project-discovery/SKILL.md for this project.

It writes `.production-line/PROJECT.md`, and a check script if the project has no single command
for all its checks. Every fact names its source; what has none is under Assumptions.

Read it, above all `Check`, `Allowed commands`, `Test paths` and `Gate paths`. Then change
`Status` to `APPROVED` and commit both files. **Approving it lets the sessions run those
commands without asking.**

If a file under `Sources` changes later, the loop stops and names it. Ask for a refresh with the
same skill, then approve again.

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
| [0 Requirements](prompts/0-requirements.md) | The feature request | An answer in the chat | Approve the requirements |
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
- Stage 2 changed a test. After it the checks fail, after stage 3 they pass, and stage 3 changed no test.
- A fix has a commit with only its test, on which the checks fail, and then the correction.

It warns, but goes on, if a session deleted tests, deleted files that were not in Git, or changed a
`.gitignore`.

**It stops at the first problem.** The last line is the result:

| Last line | Exit code |
| --- | --- |
| `ralph: DONE: no open tasks` | 0 |
| `ralph: LIMIT: 3 tasks finished, next is T04` | 0 |
| `ralph: FAILED T04 3-build: the checks fail` | 1 |

After an interruption, start it again: it goes on with the stage that is missing, and first checks
what the last session did. A failure stays until you remove the problem or commit on top, which
means that you have seen it. For this, the loop keeps a small file in the Git directory until it
accepts a session. If the loop was killed, start it once before you commit: it cannot tell your
commits from those of the session yet. It never throws away uncommitted work. If tracked files have changes, it lists
them and stops.

**What it does not protect you from:** the allowed commands are not a sandbox, because `make` or
`npm run` can start anything. It never pushes, and it blocks `git push` in the sessions, but not
if your Git configuration has a `pushurl` or `pushInsteadOf`: then it warns. It cannot prove that
a person wrote an approval. A fix task without a regression test may change tests. Use a container
for code that you do not trust, and read the commits before you merge.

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

`PROJECT.md` is searched in `$PRODUCTION_LINE_DIR`, `.production-line/` and `docs/`, in this
order. `$PRODUCTION_LINE_AGENT` changes the default agent.

Two scripts are also useful alone, in your project:

- `scripts/check.sh` runs the `Check` of the project. A check that cannot run is a failure.
- `scripts/artifacts.sh [feature-dir]` finds duplicate IDs, unknown statuses and broken
  references in the artifacts.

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

It ends with exit code 0 if the session ended normally.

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
  scripts/                     the loop, the check and the artifact checks
  adapters/                    one file for each agent

your project/
  .production-line/
    PROJECT.md                 facts, settings and conventions
    check.sh                   the quality gates, if there is no command for them
    LEARNINGS.md               shared by all features
    features/<feature>/        PLAN.md, TASKS.md, REVIEW.md, VERIFICATION.md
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

## Extension points

- **Another agent:** one file in `adapters/`, or anywhere with `--agent <path>`.
- **A technology:** a skill or instructions in your project, listed in `PROJECT.md` under Agent
  instructions. The framework names no technology.
- **Your gates:** the `Check` of the project, any program with an exit code.
- **Your conventions:** `PROJECT.md`, above all Change together and Prevention mechanisms.

## License

[MIT](LICENSE)
