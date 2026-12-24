# Project — duration

- Status: APPROVED
- Discovered at: @COMMIT@

## Settings

- Check: `.production-line/check.sh`
- Base branch: main
- Test paths: test/
- Gate paths: package.json, .production-line/check.sh
- Allowed commands: node
- Sources: package.json, README.md, .production-line/check.sh
- Features: .production-line/features
- Learnings: .production-line/LEARNINGS.md
- Test report: `node .production-line/test-report.mjs`

## Languages and frameworks

- TypeScript, run by Node.js 22.18 or newer without a build (`package.json:5`, `README.md:3`).

## Architecture and boundaries

- One module without input or output (`src/duration.ts:1`).
- Only syntax that Node.js can remove: no enums, no namespaces (`README.md:4`).

## Dependencies

- None (`package.json`).

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| All checks | `npm run check` | `package.json:7` |
| Tests | `node --test 'test/*.test.ts'` | `.production-line/check.sh:8` |

## Quality gates

- All tests (`.production-line/check.sh:8`). Nothing checks the types.

## Tests

- In `test/`, with `node:test` and `node:assert` (`test/duration.test.ts:1`).

## CI

- None: there is no CI configuration in the repository.

## External services

- None.

## Git conventions

- The checks run before every commit (`README.md:7`). There are no hooks.

## Agent instructions

- None.

## Change together

- None known.

## Prevention mechanisms

- The tests, in `.production-line/check.sh:8`.

## Assumptions

- None.
