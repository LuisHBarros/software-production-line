# Verification — @FEATURE@

- Reviewed commit: @REVIEWED@
- Verified commit: @HEAD@
- Executed: `.production-line/check.sh`, passes
- Inspection only: none

## R-001 — Split loses cents if the total is not a multiple

Status: RESOLVED

Evidence:
- bill.go: the first people pay the cents that are left.

Regression test:
- `TestSplitRemainder` in bill_test.go fails without the fix and passes with it.

Remaining risks:
- none

## New defects

None.

## Recommendation

APPROVE — R-001 is resolved, and the quality gates pass.
