# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

This is a set of prompts for Claude Code: ten stages that take a feature from requirements
to verified code. The work itself happens in another project, go-museion for now. Here you
change the prompts, templates and scripts; there is nothing to build. `README.md` says how
they are used, and `production-line.md` has the rules for the agent that runs a stage.

## Commands

```sh
for f in scripts/*.sh; do bash -n "$f"; done   # syntax; also shellcheck, if it is installed
```

There are no automatic tests. Never try out `ralph.sh` with the real `claude`: it starts
real sessions, which count towards the user's limits, and makes commits. Use a throwaway git
repository, on a branch other than `master`, with stubs for `claude`, `make` and
`golangci-lint` first in `PATH`:

- The `claude` stub reads the prompt from stdin, commits something and, except in stage 2,
  changes the box of the task to `- [x]`. The script must reach "no open tasks".
- Then break one thing at a time: no commit, a box left open, a `make` that fails. Each must
  stop the script with exit code 1.

## How the parts fit together

- **A stage runs in the other project.** Its session starts there, so do not count on it
  reading this file. A rule for one stage goes in its prompt, a rule for all of them in
  `production-line.md`. `ralph.sh` sends only the prompt, so stages 2, 3 and 6 must also
  work without `production-line.md`.
- **Paths.** In a prompt, `../` is relative to the prompt's own file and any other path to
  the root of the other project. `CLAUDE.md` and `scripts/` in a prompt are therefore the
  other project's, not these. `ralph.sh` replaces `../scripts/check.sh` with its full path;
  a new `../` path in stages 2, 3 or 6 needs the same.
- **Placeholders** are `[description]`, `[FEATURE_DIR]`, `[TASK_ID]` and `[LEARNING_IDS]`.
  `ralph.sh` fills in `[FEATURE_DIR]` and `[TASK_ID]` only.
- **Files carry the state between sessions.** Stage 1 writes `PLAN.md` and `TASKS.md`, 4
  writes `REVIEW.md`, 5 turns its approved findings into tasks for 6, 7 writes
  `VERIFICATION.md`, and 8 turns the findings into `LEARNINGS.md` for 9.
- **Only a person decides.** No prompt or script may set `APPROVED`, `REJECTED` or
  `DEFERRED`, or go past a point where a stage stops for approval.
- **The prompts use the templates, never the examples.** Where they differ, the template is
  right.

## Change these together

- **The name or number of a stage:** its links in `README.md`, the list and the diagram in
  `production-line.md`, and `ralph.sh`, which has the file names of stages 2, 3 and 6.
- **The task line**, `- [ ] T01 — title` or `- [ ] FIX-001 — title`: `ralph.sh`, which reads
  it with `sed` and `grep`, `templates/TASKS.md`, and the two task examples.
- **A field of a template:** the stage that writes it, the stages that read it, and the
  example.
- **Something only true for go-museion:** the table under "Another project" in `README.md`.
