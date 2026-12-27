# Verification — @FEATURE@

- Reviewed commit: @REVIEWED@
- Verified commit: @HEAD@
- Executed: `scripts/check.sh`, passes
- Inspection only: none

## R-001 — A title that ends with a sign gives a slug that ends with a dash

Status: RESOLVED

Evidence:
- slugs/__init__.py: the dashes at both ends are removed.

Regression test:
- `test_has_no_dash_at_the_start_or_end` in tests/test_slugs.py fails without the fix and passes with it.

Remaining risks:
- none

## New defects

None.

## Recommendation

APPROVE — R-001 is resolved, and the quality gates pass.
