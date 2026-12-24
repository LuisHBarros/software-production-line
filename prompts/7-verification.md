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
- No section for a finding with `Leads to: learning`. It needs no fix, does not count as
  unresolved, and goes to stage 8.

## Procedure

1. Use [fix-verification](../skills/fix-verification/SKILL.md).
2. Run [the artifact check](../scripts/artifacts.sh) with the feature directory, and correct
   what it reports about `VERIFICATION.md`.

## Limits

- Do not modify production code or tests.
- Do not correct what you find. Report it.

## Stop if

- No approved finding leads to a fix, or the reviewed commit is unknown.
