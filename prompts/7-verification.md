Feature directory: [FEATURE_DIR]

# Stage 7 — Verification

Verify as an independent engineer that the approved findings are really resolved.

## Inputs

- `PLAN.md`, `TASKS.md` and `REVIEW.md`.
- The revision that the review looked at, and the current implementation.
- The regression tests of the fixes.

## Outputs

- `VERIFICATION.md`, with the structure of
  [the verification template](../templates/VERIFICATION.md): one section for each finding with
  `Decision: APPROVED`, and a final recommendation, `APPROVE` or `REQUEST_CHANGES`.

## Procedure

Use [fix-verification](../skills/fix-verification/SKILL.md).

## Limits

- Do not modify production code or tests.
- Do not correct what you find. Report it.

## Stop if

- No finding is approved, or the reviewed commit is unknown.
