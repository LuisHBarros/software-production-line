# Review — @FEATURE@

- Base: @BASE@, @MERGE_BASE@
- Merge base: @MERGE_BASE@
- Reviewed commit: @HEAD@
- Scope and limitations: the whole branch. No gate path changed, and no test was removed

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | `UniqueTest` in tests/test_slugs.py |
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
- Decision: PENDING

**Problem** — Signs at the start and end of the title also become a dash.
**Impact** — URLs such as `/what-now-`, which break when they are copied by hand.
**Reproduction** — `slugify("What now?")` returns `what-now-`.
**Expected behavior** — A slug starts and ends with a letter or a digit.
**Regression test** — The slug of `"What now?"`, with the quotes, is `what-now`.

## Risks and optional improvements

None.

## Recommendation

REQUEST_CHANGES — R-001 breaks AC-02.
