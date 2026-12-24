# Review — unique-slugs

- Base: main, @COMMIT@
- Merge base: @COMMIT@
- Reviewed commit: @COMMIT@
- Scope and limitations: the existing `slugify`, before `unique` is added

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | UNMET | T01 is open |
| AC-02 | UNMET | R-001 |

## Verification evidence

- Executed: `scripts/check.sh`, passes
- CI: unavailable
- Inspection only: none

## Findings

### R-001 — A title that ends with a sign gives a slug that ends with a dash

- Severity: P2
- Confidence: High
- File: slugs/__init__.py:8
- Requirement: AC-02
- Decision: APPROVED

**Problem** — Signs at the start and end of the title also become a dash.
**Impact** — URLs such as `/what-now-`, which break when they are copied by hand.
**Reproduction** — `slugify("What now?")` returns `what-now-`.
**Expected behavior** — A slug starts and ends with a letter or a digit.
**Regression test** — The slug of `"What now?"`, with the quotes, is `what-now`.

## Risks and optional improvements

None.

## Recommendation

REQUEST_CHANGES — R-001 breaks AC-02.
