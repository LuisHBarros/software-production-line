# Project — software-production-line

- Status: PROPOSED
- Discovered at: accaa2e38ce6f3f0225955176fcf2499a5632e65

<!-- Only a person changes the status to APPROVED. That also approves the commands below. -->

Every fact names its source in parentheses: a file and line, or a command that was run.
What has no source goes only under Assumptions.

## Settings

- Check: .production-line/check.sh
- Base branch: main
- Test paths: tests/
- Gate paths: .production-line/check.sh, .shellcheckrc, tests/run.sh
- Allowed commands: bash, shellcheck, .production-line/check.sh, tests/run.sh
- Sources: CLAUDE.md, .production-line/check.sh, .shellcheckrc, tests/run.sh
- Features: docs
- Learnings: docs/LEARNINGS.md

## Languages and frameworks

- Markdown: the prompts, templates and examples are the product (CLAUDE.md:5)
- Bash, for the scripts and the tests, with no test framework (`git ls-files`, tests/run.sh:1)

## Architecture and boundaries

- A stage runs in another project, so its session may not have read the files of this
  repository. A rule for one stage goes in its prompt, a rule for all of them in
  `production-line.md` (CLAUDE.md:28)
- `ralph.sh` sends only the prompt: stages 2, 3 and 6 must also work without
  `production-line.md` (CLAUDE.md:30)
- In a prompt, `../` is relative to the file of the prompt and any other path to the root of
  the other project (CLAUDE.md:32)
- Files carry the state between sessions (CLAUDE.md:38)
- Only a person sets `APPROVED`, `REJECTED` or `DEFERRED` (CLAUDE.md:41)
- The prompts use the templates, never the examples (CLAUDE.md:43)

## Dependencies

- No package manager or lock file (`git ls-files`)
- The gates need Git, Bash and shellcheck (.production-line/check.sh:4)

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| Build | none | CLAUDE.md:7 |
| Every gate | `.production-line/check.sh` | .production-line/check.sh:1 |
| Syntax of one script | `bash -n <file>` | .production-line/check.sh:9 |
| Lint of one script | `shellcheck <file>` | .production-line/check.sh:10 |
| Every test | `tests/run.sh` | tests/run.sh:3 |
| One test file | `bash tests/<name>_test.sh` | tests/run.sh:16 |

## Quality gates

- `bash -n` and shellcheck on every `*.sh` file, also those that are not committed yet, and
  then the tests (.production-line/check.sh:8)
- It fails if shellcheck is not installed (.production-line/check.sh:6)
- shellcheck follows the files that a script sources (.shellcheckrc:1)

## Tests

- Conventions: `tests/<name>_test.sh` sources `helpers.sh`, defines functions called `test_*`
  and ends with `run_tests`. Each one runs in its own temporary directory
  (tests/helpers.sh:3)
- Never start the real `claude` in a test: use a throwaway repository and stubs that are
  first in `PATH` (CLAUDE.md:16)

| Kind of change | Tests it needs | What they need to run |
| --- | --- | --- |
| The loop | `tests/loop_test.sh`, with a stub agent | nothing more (tests/loop_test.sh:2) |
| The settings | `tests/settings_test.sh` | nothing more (tests/settings_test.sh:2) |
| The check | `tests/check_test.sh` | nothing more (tests/check_test.sh:2) |

## CI

- None: there is no `.github/` or other CI configuration (`git ls-files`)

## External services

- None in the tests, which use stubs (tests/helpers.sh:71)

## Git conventions

- Subjects of recent commits start with a type, such as `docs:` or `test:` (`git log --oneline`)
- Hooks: none (`git config core.hooksPath`, and only samples in the hooks folder)

## Agent instructions

- `CLAUDE.md`: read it before any change (CLAUDE.md:3)

## Change together

- The name or number of a stage: `README.md`, `production-line.md`, `ralph.sh` (CLAUDE.md:48)
- The task line: `ralph.sh`, `templates/TASKS.md`, the two task examples (CLAUDE.md:50)
- A field of a template: the stages that write and read it, and the example (CLAUDE.md:52)
- What is only true for go-museion: "Another project" in `README.md` (CLAUDE.md:54)

## Prevention mechanisms

- Tests: a new `tests/*_test.sh` runs without being registered (tests/run.sh:10)
- Lint: the rules of shellcheck, configured in `.shellcheckrc` (.production-line/check.sh:10)
- Instructions: `CLAUDE.md` (CLAUDE.md:3)

## Assumptions

- The scripts should work with Bash 4.4. Only 5.3 was tried here. To confirm: run
  `.production-line/check.sh` with 4.4.
- `CLAUDE.md` still says that there are no automatic tests, but `tests/` has them. The tests
  are taken as right.
