# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

This is a framework of prompts, skills and scripts for coding agents: ten stages that take a
feature from requirements to verified code. The work itself happens in another project, in any
language. Here you change the framework; there is nothing to build. `README.md` says how it is
used, and `production-line.md` has the rules for the agent that runs a stage.

## Commands

```sh
.production-line/check.sh          # every gate: bash -n, shellcheck and all tests
tests/run.sh loop_test.sh          # one test file, or several
```

The gate needs shellcheck, Go, Python 3 and Node.js with support for TypeScript. A missing one is
a failure.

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
| What depends on one agent | `adapters/` only |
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
- **The loop verifies with Git and exit codes**, never by what a session says.
- **Only a person decides.** No prompt or script may set `APPROVED`, `REJECTED` or `DEFERRED`, or
  go past a point where a stage stops for approval.
- **The prompts use the templates, never the examples.** Where they differ, the template is
  right.
- `How to use it/` is a guide for people. `.claude/settings.json` stops Claude Code from reading or
  changing it. If a change needs an update there, tell the user the exact text. Do not work around
  the rule.

## Change these together

- **The name or number of a stage:** its links in `README.md` and in the guide, the list in
  `production-line.md`, and `scripts/ralph.sh`.
- **The task line or a field of a task:** `templates/TASKS.md`, `scripts/lib.sh`,
  `scripts/ralph.sh`, `scripts/artifacts.sh`, and the two task examples.
- **A setting of `PROJECT.md`:** `templates/PROJECT.md`, the script that reads it,
  `scripts/artifacts.sh`, the skill project-discovery, and the table in `README.md`.
- **A field or status of another template:** the stage or skill that writes it, those that read it,
  `scripts/artifacts.sh`, and the example.
- **A message of the loop:** its test, and the table in `How to use it/README.md`.
- **What an adapter gets:** `scripts/ralph.sh`, every file in `adapters/`, and the table in
  `README.md`.
