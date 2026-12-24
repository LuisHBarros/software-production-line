# Project — library

- Status: APPROVED
- Discovered at: @COMMIT@

## Settings

- Check: `.production-line/check.sh`
- Base branch: main
- Test paths: *_test.go
- Gate paths: go.mod, .production-line/check.sh, internal/rules/
- Allowed commands: go
- Sources: go.mod, README.md, .production-line/check.sh, internal/rules/rules_test.go
- Features: .production-line/features
- Learnings: .production-line/LEARNINGS.md
- Test report: `bash .production-line/test-report.sh`

## Languages and frameworks

- Go 1.22 or newer (`go.mod:3`), standard library only.

## Architecture and boundaries

- `internal/loan` has the rules for lending and imports no other package of the project
  (`README.md:13`).
- Only `cmd/library` and tests import `internal/memstore`. Everything else uses `loan.Store`,
  because a database will replace it (`README.md:14`).
- `internal/ledger` belongs to `internal/fees`. Other packages ask `fees.Cashier` and never
  import the ledger (`README.md:16`).
- `internal/httpapi` and `internal/report` answer requests (`README.md:18`).
- Code in `internal/` gets the clock as a `now func() time.Time` and never calls `time.Now`
  (`README.md:22`).
- Code in `internal/` returns errors and does not print (`README.md:23`).

## Dependencies

- None (`go.mod`).

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| Run | `go run ./cmd/library` | `README.md:7` |
| All checks | `.production-line/check.sh` | `README.md:8` |
| Tests | `go test ./...` | `.production-line/check.sh:9` |

## Quality gates

- `go vet`, then all tests (`.production-line/check.sh:8`).

## Tests

- Next to the code, with the standard library and `internal/memstore` as the store
  (`internal/loan/loan_test.go:15`).

## CI

- None: there is no CI configuration in the repository.

## External services

- None.

## Git conventions

- The checks run before every commit (`README.md:8`). There are no hooks.

## Agent instructions

- None.

## Change together

- None known.

## Prevention mechanisms

- `internal/rules/rules_test.go:14`: a table of rules, each with a folder and a pattern that no
  line of its code may match. It runs with the tests. Today it has one rule, about printing.

## Assumptions

- None.
