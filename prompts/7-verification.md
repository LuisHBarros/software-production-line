Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

Act as an independent software engineer
verifying previously reported defects.

Read:
- PLAN.md
- TASKS.md
- REVIEW.md
- Relevant regression tests
- Original reviewed revision
- Current implementation

For each approved finding:

1. Confirm the original failure scenario.
2. Inspect the implemented correction.
3. Verify that the root cause was addressed.
4. Evaluate regression test effectiveness.
5. Identify unintended behavior changes.
6. Check for newly introduced defects.
7. Verify relevant acceptance criteria.

Do not assume that passing tests or completed
checkboxes prove correctness.

Classify each finding as:
- RESOLVED
- PARTIALLY_RESOLVED
- UNRESOLVED
- INVALID
- BLOCKED

Provide concrete evidence for each classification.

Distinguish inspected evidence from checks
that were actually executed.

Write the verification report to VERIFICATION.md,
with the structure of
../templates/VERIFICATION.md.

Do not modify production code or tests.

Provide a final recommendation:
APPROVE or REQUEST_CHANGES.
