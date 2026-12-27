# Review — @FEATURE@

- Base: @BASE@, @MERGE_BASE@
- Merge base: @MERGE_BASE@
- Reviewed commit: @HEAD@
- Scope and limitations: the whole branch. No gate path changed, and no test was removed

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | `TestAddTip` in bill_test.go |
| AC-02 | UNMET | R-001 |

## Verification evidence

- Executed: `.production-line/check.sh`, passes
- CI: unavailable
- Inspection only: none

## Findings

### R-001 — Split loses cents if the total is not a multiple

- Severity: P1
- Confidence: High
- File: bill.go:8
- Requirement: AC-02
- Decision: PENDING

**Problem** — `total / people` drops the remainder.
**Impact** — The people together pay less than the bill.
**Reproduction** — `Split(1000, 3)` returns 333, 333, 333, which is 999.
**Expected behavior** — The parts add up to the total and differ by at most one cent.
**Regression test** — `Split(1000, 3)` is 334, 333, 333.

## Risks and optional improvements

None.

## Recommendation

REQUEST_CHANGES — R-001 breaks AC-02.
