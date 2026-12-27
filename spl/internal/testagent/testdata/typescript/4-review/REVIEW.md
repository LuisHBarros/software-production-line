# Review — @FEATURE@

- Base: @BASE@, @MERGE_BASE@
- Merge base: @MERGE_BASE@
- Reviewed commit: @HEAD@
- Scope and limitations: the whole branch. No gate path changed, and no test was removed

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | `format leaves out the units that are zero` in test/duration.test.ts |
| AC-02 | UNMET | R-001 |

## Verification evidence

- Executed: `npm run check`, passes
- CI: unavailable
- Inspection only: none

## Findings

### R-001 — parse returns a wrong number for text that is not a duration

- Severity: P1
- Confidence: High
- File: src/duration.ts:6
- Requirement: AC-02
- Decision: PENDING

**Problem** — Text that does not match the pattern is skipped without an error.
**Impact** — A typing error becomes a limit of 0 seconds, and nobody notices.
**Reproduction** — `parse('5 minutes')` returns 0, and `parse('1h 30')` returns 3600.
**Expected behavior** — `parse` throws an error that quotes the text.
**Regression test** — `5 minutes`, `1h 30` and the empty text throw an error.

## Risks and optional improvements

None.

## Recommendation

REQUEST_CHANGES — R-001 breaks AC-02.
