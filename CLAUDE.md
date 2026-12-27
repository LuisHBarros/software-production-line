# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

This is a framework of prompts, skills and scripts for coding agents: ten stages that take a
feature from requirements to verified code. The work itself happens in another project, in any
language. Here you change the framework. The shell framework has nothing to build. The one
exception is `spl/`, the terminal app: a Go module with its own `go.mod`, which no script of the
framework needs. `README.md` says how the framework is used, and `production-line.md` has the
rules for the agent that runs a stage.

## Commands

```sh
.production-line/check.sh          # every gate: bash -n, shellcheck, Go in spl/ and all tests
tests/run.sh loop_test.sh          # one test file, or several
(cd spl && go test ./...)          # the Go tests of spl only
```

The gate needs shellcheck, Go, Python 3 and Node.js with support for TypeScript. A missing one is
a failure. The gate runs `gofmt -l`, `go vet ./...` and `go test ./...` in `spl/` once it has a
Go file, and `tests/report.sh` adds the result of each Go test from `go test -json`.

**Never start a real agent in a test:** its sessions count towards the user's limits, and it makes
commits. The tests use a throwaway repository and a stub (`tests/helpers.sh`), and
`tests/fixtures/agent.sh` plays the agent for the Go, Python and TypeScript projects.

A new `tests/*_test.sh` runs without being registered. It sources `helpers.sh`, defines functions
called `test_*` and ends with `run_tests`.

## Where something goes

| What | Where |
| --- | --- |
| A rule for every stage | `production-line.md` |
| Inputs, outputs and stop conditions of one stage | its file in `prompts/` |
| How something is done | one file in `skills/`, which a stage links to |
| The structure of an artifact | `templates/` |
| The arguments of the loop, and the order of its steps | `scripts/ralph.sh` |
| Anything else in the loop | the file in `scripts/loop/` whose first lines name it |
| What depends on one agent | `adapters/`, and in `spl/` only `spl/internal/agents/` |
| The terminal app `spl` | `spl/`, which reads the files of the framework and changes none of them |
| A Go library of `spl` | `spl/go.mod` and `spl/go.sum`, which only a person changes, also for a new library |
| Test helpers and simulated agents of `spl` | `spl/internal/testrepo/` and `spl/cmd/`, outside `Test paths` |
| What depends on one project or technology | not here: in the `PROJECT.md` of that project |

A test fails if `production-line.md`, `prompts/`, `skills/`, `templates/` or `scripts/` name a
language, a tool or an agent.

## How the parts fit together

- **A stage runs in the other project.** Its session starts there and does not read this file.
- **The loop sends one text:** `production-line.md`, the prompt of the stage and the skills that it
  links to. It makes links absolute and fills in `[FEATURE_DIR]` and `[TASK_ID]`. Nobody can answer
  a question there, so stages 2, 3 and 6 stop and report instead of asking.
- **Paths.** A Markdown link is relative to its own file. A path in `code` is relative to the root
  of the other project.
- **Files and commits carry the state between sessions.** The trailer
  `Production-Line: <feature>/<task> <test|build|fix>` lets the loop continue after an interruption.
  A session that the loop has not accepted is also described in `production-line.<hash>` in the Git
  directory, so that the next run finds the same failure.
- **The files of the loop are a chain.** `scripts/ralph.sh` loads `scripts/loop/start.sh`, and each file
  loads only the one below it: start, recovery, checks, verdict, session, commits, prompt, tasks, git,
  process, end. All are loaded before the first session, so no session can change the loop that runs.
  Loading a file only defines functions and variables.
- **A shared variable of the loop** is declared, with a comment, in the lowest file that reads it. A file
  uses only the variables that it or a file below declares. If shellcheck says that one is unused or not
  assigned, move the declaration and do not suppress the warning. Functions may call up the chain, as
  `fail` does. A function that uses a local variable of its caller says so.
- **The loop verifies with Git and exit codes**, never by what a session says.
- **Only a person decides.** No prompt or script may set `APPROVED`, `REJECTED` or `DEFERRED`, or
  go past a point where a stage stops for approval. The one exception is `spl`: it writes such a
  value only when a person presses a key in an interactive terminal. It refuses when `PL_TASK` or
  `PL_STAGE` is set or when stdin is not a terminal, commits only the files that it has just shown for
  that key press, which are the one with the decision, a plan with its `TASKS.md`, `REQUIREMENTS.md`,
  `RUN.md` with a changed route or recovery policy, or `TASKS.md` with a changed route, and never pushes.
  No flag, setting or environment variable turns this check off.
- **The prompts use the templates, never the examples.** Where they differ, the template is
  right.
- `How to use it/` is a guide for people. `.claude/settings.json` stops Claude Code from reading or
  changing it. If a change needs an update there, tell the user the exact text. Do not work around
  the rule.

## Change these together

- **The name or number of a stage:** its links in `README.md` and in the guide, the list in
  `production-line.md`, `scripts/ralph.sh`, and in `scripts/loop/` the files `commits.sh`, `recovery.sh`
  and `verdict.sh`. In `spl/internal/` the packages `workflow`, `loop` and `metrics`.
- **The task line or a field of a task:** `templates/TASKS.md`, `scripts/lib.sh`,
  `scripts/artifacts.sh`, the two task examples, and in `scripts/loop/` the files `tasks.sh` for the line
  and `commits.sh`, `start.sh`, `tasks.sh` and `verdict.sh` for the fields. In `spl/internal/` the
  packages `artifacts`, `workflow`, `loop` and `gitx`.
- **A setting of `PROJECT.md`:** `templates/PROJECT.md`, the script that reads it
  (for the loop mostly `scripts/loop/start.sh`),
  `scripts/artifacts.sh`, the skill project-discovery, the table in `README.md`, and in `spl/internal/`
  the package `project` and those that ask it for the setting.
- **A field or status of another template:** the stage or skill that writes it, those that read it,
  `scripts/artifacts.sh`, the example, and in `spl/internal/` the packages `artifacts`, `workflow`
  and `loop`. `spl/internal/artifacts/framework_test.go` fails if `spl` does not know a status or field of
  `scripts/artifacts.sh`, or does not find in a template a field that it reads.
- **A message of the loop:** its test, and the table in `How to use it/README.md`.
- **What an adapter gets:** `scripts/loop/session.sh`, `scripts/loop/prompt.sh`, every file in
  `adapters/`, `spl/internal/agents/`, and the table in `README.md`.
- **What an adapter supports, or an event of a session:** `adapters/`, `spl/internal/agents/`, the
  simulated agent in `spl/cmd/`, and the table in `README.md`.
- **A line that `ralph.sh` prints at the end (DONE, LIMIT or FAILED):** its test, and the code in
  `spl/` that reads it.
