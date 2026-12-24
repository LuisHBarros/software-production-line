# Project — bill

- Status: APPROVED
- Discovered at: @COMMIT@

## Settings

- Check: `.production-line/check.sh`
- Base branch: main
- Test paths: *_test.go
- Gate paths: go.mod, .production-line/check.sh
- Allowed commands: go
- Sources: go.mod, README.md, .production-line/check.sh
- Features: .production-line/features
- Learnings: .production-line/LEARNINGS.md
- Test report: `bash .production-line/test-report.sh`

## Languages and frameworks

- Go 1.22 or newer (`go.mod:3`), standard library only.

## Architecture and boundaries

- One package, `bill`, without input or output (`bill.go:1`).
- Amounts are whole cents, never floats (`README.md:3`).

## Dependencies

- None (`go.mod`).

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| All checks | `.production-line/check.sh` | `README.md:5` |
| Tests | `go test ./...` | `.production-line/check.sh:9` |

## Quality gates

- `go vet`, then all tests (`.production-line/check.sh:8`).

## Tests

- Next to the code, in the same package, with the standard library (`bill_test.go:1`).

## CI

- None: there is no CI configuration in the repository.

## External services

- None.

## Git conventions

- The checks run before every commit (`README.md:5`). There are no hooks.

## Agent instructions

- None.

## Change together

- None known.

## Prevention mechanisms

- `go vet` and the tests, both in `.production-line/check.sh:8`.

## Assumptions

- None.
