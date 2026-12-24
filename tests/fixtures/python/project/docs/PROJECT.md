# Project — slugs

- Status: APPROVED
- Discovered at: @COMMIT@

## Settings

- Check: `scripts/check.sh`
- Base branch: main
- Test paths: tests/
- Gate paths: pyproject.toml, scripts/
- Allowed commands: python3
- Sources: pyproject.toml, README.md, scripts/check.sh
- Features: docs
- Learnings: docs/LEARNINGS.md
- Test report: `python3 scripts/report_tests.py`

## Languages and frameworks

- Python 3.9 or newer (`pyproject.toml:4`), standard library only.

## Architecture and boundaries

- One package, `slugs`, without input or output (`slugs/__init__.py:1`).

## Dependencies

- None (`pyproject.toml:5`).

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| All checks | `scripts/check.sh` | `README.md:5` |
| Tests | `python3 -m unittest discover` | `scripts/check.sh:8` |

## Quality gates

- All tests (`scripts/check.sh:8`).

## Tests

- In `tests/`, with `unittest` (`tests/test_slugs.py:1`).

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

- The tests, in `scripts/check.sh:8`.

## Assumptions

- None.
