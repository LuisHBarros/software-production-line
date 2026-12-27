# Verification — @FEATURE@

- Reviewed commit: @REVIEWED@
- Verified commit: @HEAD@
- Executed: `.production-line/check.sh`, passes
- Inspection only: none

## R-001 — parse returns a wrong number for text that is not a duration

Status: RESOLVED

Evidence:
- src/duration.ts: the whole text is compared with the pattern first.

Regression test:
- `parse refuses text that is not a duration` in test/duration.test.ts fails without the fix and passes with it.

Remaining risks:
- none

## New defects

None.

## Recommendation

APPROVE — R-001 is resolved, and the quality gates pass.
