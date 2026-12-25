# Project — software-production-line

- Status: APPROVED
- Discovered at: 8a0ad5ccc26ca489096a7bf429a8d0b090be8a78

<!-- Only a person changes the status to APPROVED. That also approves the commands below. -->

Every fact names its source in parentheses: a file with a line or a name in it, or a command that
was run.
What has no source goes only under Assumptions.

## Settings

- Check: .production-line/check.sh
- Base branch: main
- Test paths: tests/
- Gate paths: .production-line/check.sh, .shellcheckrc, tests/run.sh, tests/report.sh, tests/helpers.sh
- Allowed commands: .production-line/check.sh, tests/run.sh, shellcheck, bash -n
- Sources: CLAUDE.md, .production-line/check.sh, .shellcheckrc, tests/run.sh
- Features: docs
- Learnings: docs/LEARNINGS.md
- Test report: tests/report.sh

## Languages and frameworks

- Markdown: the prompts, skills and templates are the product (CLAUDE.md, first paragraph)
- Bash, for the scripts, the adapters and the tests, with no test framework (`git ls-files`,
  tests/run.sh)
- Go, Python and TypeScript only as small projects that the tests use (tests/stacks_test.sh)

## Architecture and boundaries

- Where each kind of rule belongs (CLAUDE.md, Where something goes)
- The core names no language, tool or agent (tests/text_test.sh, `project_words`)
- What depends on one agent is only in `adapters/` (CLAUDE.md, Where something goes)
- The loop sends the rules, the prompt and its skills as one text (scripts/loop/prompt.sh,
  `session_text`)
- Files and commits carry the state between sessions (CLAUDE.md, How the parts fit together)
- Only a person sets `APPROVED`, `REJECTED` or `DEFERRED` (CLAUDE.md, How the parts fit together)

## Dependencies

- No package manager or lock file (`git ls-files`)
- The gates need Git, Bash, shellcheck, Go, Python 3 and Node.js (CLAUDE.md, Commands)

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| Build | none | CLAUDE.md, first paragraph |
| Every gate | `.production-line/check.sh` | CLAUDE.md, Commands |
| Syntax of one script | `bash -n <file>` | .production-line/check.sh |
| Lint of one script | `shellcheck <file>` | .production-line/check.sh |
| Every test | `tests/run.sh` | tests/run.sh |
| One test file | `tests/run.sh <name>_test.sh` | CLAUDE.md, Commands |

## Quality gates

- `bash -n` and shellcheck on every `*.sh` file, also those that are not committed yet, and
  then the tests (.production-line/check.sh)
- It fails if shellcheck is not installed (.production-line/check.sh)
- Last run: exit code 0, 20 s, every gate (`.production-line/check.sh`)

## Tests

- Conventions: `tests/<name>_test.sh` sources `helpers.sh`, defines functions called `test_*`
  and ends with `run_tests` (CLAUDE.md, Commands)
- Never start a real agent in a test (CLAUDE.md, Commands). `run_tests` puts failing stubs of
  the agents first in `PATH` (tests/helpers.sh)

| Kind of change | Tests it needs | What they need to run |
| --- | --- | --- |
| The loop | `tests/loop_*_test.sh` | nothing more (tests/helpers.sh) |
| An adapter | `tests/adapters_test.sh` | nothing more (tests/adapters_test.sh) |
| The settings, check or artifact checks | `settings`, `check` or `artifacts_test.sh` | nothing more (`ls tests`) |
| A prompt, skill or template | `tests/text_test.sh` | nothing more (tests/text_test.sh) |
| The loop on a real project | `tests/stacks_test.sh` | Go, Python 3, Node.js (tests/stacks_test.sh) |

## CI

- None: there is no `.github/` or other CI configuration (`git ls-files`)

## External services

- None in the tests, which use stubs (tests/helpers.sh)

## Git conventions

- Subjects of recent commits start with a type, such as `docs:` or `test:` (`git log --oneline`)
- Hooks: none (`git config core.hooksPath`, and only samples in the hooks folder)

## Agent instructions

- `CLAUDE.md`: read it before any change (CLAUDE.md)

## Change together

- Stage names, the task line, settings, fields of templates, messages of the loop, and what an
  adapter gets (CLAUDE.md, Change these together)

## Prevention mechanisms

- Tests: a new `tests/*_test.sh` runs without being registered (tests/run.sh)
- Rules about texts: `tests/text_test.sh` (CLAUDE.md, Where something goes)
- Lint: the rules of shellcheck, configured in `.shellcheckrc` (.production-line/check.sh)
- Instructions: `CLAUDE.md` (CLAUDE.md)

## Assumptions

- The scripts should work with Bash 4.4. Only 5.3 was tried here. To confirm: run
  `.production-line/check.sh` with 4.4.
- Real sessions of both agents work with their adapters. Only stubs were tried.
