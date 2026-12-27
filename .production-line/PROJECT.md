# Project — software-production-line

- Status: APPROVED
- Discovered at: e8453d99248ae485e277b863f966d0a886609e45

<!-- Only a person changes the status to APPROVED. That also approves the commands below. -->

Every fact names its source in parentheses: a file with a line or a name in it, or a command that
was run.
What has no source goes only under Assumptions.

## Settings

- Check: .production-line/check.sh
- Base branch: main
- Test paths: tests/, spl/*_test.go, spl/*testdata/*
- Gate paths: .production-line/check.sh, .production-line/check-loop-variables.sh, .shellcheckrc, tests/run.sh, tests/report.sh, tests/helpers.sh, .github/workflows/, spl/go.mod, spl/go.sum
- Allowed commands: .production-line/check.sh, tests/run.sh, shellcheck, bash -n, go test, go vet, gofmt
- Sources: CLAUDE.md, .production-line/check.sh, .shellcheckrc, tests/run.sh, tests/report.sh, spl/go.mod, .github/workflows/
- Features: docs
- Learnings: docs/LEARNINGS.md
- Test report: tests/report.sh

## Languages and frameworks

- Markdown: the prompts, skills and templates are the product (CLAUDE.md, first paragraph)
- Bash, for the scripts, the adapters and the tests, with no test framework (`git ls-files`,
  tests/run.sh)
- Go, Python and TypeScript only as small projects that the tests use (tests/stacks_test.sh)
- Go 1.27 for `spl/`, the terminal app, a module of its own (spl/go.mod)

## Architecture and boundaries

- Where each kind of rule belongs (CLAUDE.md, Where something goes)
- The core names no language, tool or agent (tests/text_test.sh, `project_words`)
- What depends on one agent is only in `adapters/` (CLAUDE.md, Where something goes)
- The loop sends the rules, the prompt and its skills as one text (scripts/loop/prompt.sh,
  `session_text`)
- Files and commits carry the state between sessions (CLAUDE.md, How the parts fit together)
- Only a person sets `APPROVED`, `REJECTED` or `DEFERRED`; `spl` only on a key press in an
  interactive terminal (CLAUDE.md, How the parts fit together)
- What depends on one agent in `spl/` is only in `spl/internal/agents/` (CLAUDE.md, Where something
  goes)
- `spl/internal/tui` uses only `spl/internal/app` of the packages of `spl`
  (spl/internal/tui/tui_test.go, `TestTheTUICallsOnlyApp`)

## Dependencies

- No package manager or lock file for the framework (`git ls-files`)
- Go modules for `spl/`: `spl/go.mod` and `spl/go.sum` hold every library, added by a person. Bubble
  Tea, Bubbles and Lip Gloss v2 (charm.land), Chroma v2, modernc.org/sqlite, golang.org/x/term and
  go-toml v2, and for the tests `x/exp/golden`, `x/exp/teatest/v2` and go-udiff. A session may not
  change them (spl/go.mod, CLAUDE.md, Where something goes)
- They are all still marked `// indirect`, also those that code imports (spl/go.mod,
  spl/internal/tui/tui_test.go). No code imports go-toml yet, so `go mod tidy` would remove it
  (`git grep go-toml -- 'spl/*.go'`)
- The gates need Git, Bash, shellcheck, Go, Python 3 and Node.js (CLAUDE.md, Commands)

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| Build | none | CLAUDE.md, first paragraph |
| Every gate | `.production-line/check.sh` | CLAUDE.md, Commands |
| Syntax of one script | `bash -n <file>` | .production-line/check.sh |
| Lint of one script | `shellcheck <file>` | .production-line/check.sh |
| Every test | `tests/run.sh` | tests/run.sh |
| Go tests of spl | `go test ./...` in `spl/` | .production-line/check.sh |
| Vet and format of spl | `go vet ./...` and `gofmt -l .` in `spl/` | .production-line/check.sh |
| One test file | `tests/run.sh <name>_test.sh` | CLAUDE.md, Commands |

## Quality gates

- `bash -n` and shellcheck on every `*.sh` file, also those that are not committed yet, and
  then the tests (.production-line/check.sh)
- It fails if shellcheck is not installed (.production-line/check.sh)
- Once `spl/` has a Go file: `gofmt -l`, `go vet ./...` and `go test ./...` there, and it fails if
  Go is not installed (.production-line/check.sh)
- Last run: success, every gate, 8 minutes on GitHub at e8453d9 (`gh run list`)

## Tests

- Conventions: `tests/<name>_test.sh` sources `helpers.sh`, defines functions called `test_*`
  and ends with `run_tests` (CLAUDE.md, Commands)
- `TEST_FILES_AT_ONCE` limits how many test files run at the same time, for a slow machine
  (tests/run.sh)
- Never start a real agent in a test (CLAUDE.md, Commands). `run_tests` puts failing stubs of
  the agents first in `PATH` (tests/helpers.sh)

| Kind of change | Tests it needs | What they need to run |
| --- | --- | --- |
| The loop | `tests/loop_*_test.sh` | nothing more (tests/helpers.sh) |
| An adapter | `tests/adapters_test.sh` | nothing more (tests/adapters_test.sh) |
| The settings, check or artifact checks | `settings`, `check` or `artifacts_test.sh` | nothing more (`ls tests`) |
| A prompt, skill or template | `tests/text_test.sh` | nothing more (tests/text_test.sh) |
| The terminal app | `spl/*_test.go`, in the test report as `<package> <test>` | Go (tests/report.sh) |
| The loop on a real project | `tests/stacks_test.sh` | Go, Python 3, Node.js (tests/stacks_test.sh) |

## CI

- `.github/workflows/check.yml` runs `.production-line/check.sh` on a push to main and on pull
  requests, one test file at a time, with gawk, shellcheck 0.12 and Node 24, the stub agents only
  and no secrets
  (.github/workflows/check.yml)
- The four latest runs, on pull requests, passed in 7 to 10 minutes (`gh run list --limit 4`)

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
- Lint: the rules of shellcheck, configured in `.shellcheckrc`, and `go vet` and `gofmt` for
  `spl/` (.production-line/check.sh)
- Rules about the code of `spl/`: Go tests that read the source, such as
  `spl/internal/gitx/path_test.go`, `spl/internal/artifacts/framework_test.go` and
  `spl/cmd/spl/print_test.go` (docs/LEARNINGS.md, L-008 to L-010)
- Instructions: `CLAUDE.md` (CLAUDE.md)
- Variables of the loop declared too high: `.production-line/check-loop-variables.sh`, run by
  `tests/loop_files_test.sh` (tests/loop_files_test.sh)

## Assumptions

- The scripts should work with Bash 4.4. Only 5.2 and 5.3 were tried. To confirm: run
  `.production-line/check.sh` with 4.4.
- `TestLoopIsTheSameAsWithoutSpl/no_repository` and `TestImportOfAHistoryThatIsPartlyRecorded` of
  `spl/cmd/spl` failed on the machine of the person before c395540 corrected them. To confirm that they
  pass there now: run `.production-line/check.sh` on that machine.
- Real sessions of both agents work with their adapters. Only stubs were tried.
