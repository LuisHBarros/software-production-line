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

For each approved finding:

1. Confirm the original failure scenario.
2. Inspect the correction, and verify that it addresses the root cause.
3. Evaluate whether the regression test is effective.
4. Identify unintended behavior changes and newly introduced defects.
5. Verify the relevant acceptance criteria.
6. Classify it as `RESOLVED`, `PARTIALLY_RESOLVED`, `UNRESOLVED`, `INVALID` or `BLOCKED`, with
   concrete evidence. Passing tests and ticked boxes do not prove correctness.

## Limits

- Do not modify production code or tests.
- Do not correct what you find. Report it.

## Stop if

- No finding is approved, or the reviewed commit is unknown.
