Feature directory: [FEATURE_DIR]

# Stage 6 — Fix execution

Implement only the approved fix task [TASK_ID].

## Inputs

- The task in `TASKS.md`, its finding in `REVIEW.md`, and `PLAN.md`.
- The affected code, its callers and dependencies.
- Tests in `PROJECT.md`: the conventions, and the environments that the tests need.
- [The check](../scripts/check.sh), which runs all quality gates.

## Outputs

- First, a commit with the regression test only. Its trailer is
  `Production-Line: <feature>/[TASK_ID] test`.
- Then a separate commit with the fix and the ticked box in `TASKS.md`, and without changes to
  tests. Its trailer is `Production-Line: <feature>/[TASK_ID] fix`.
- If the task says `Regression test: none — <reason>`, only the commit with the fix.

## Procedure

1. Run the checks first. Confirm that the defect exists, understand its root cause and inspect
   the affected callers and dependencies.
2. Write a regression test that reproduces the defect, confirm that it fails for the expected
   reason, and commit it.
3. Implement the smallest safe correction.
4. Run the regression test again, then the check. If the task has no regression test, do the
   other verification that it names.
5. Inspect the final diff for unintended changes, and commit the fix.

## Limits

- Do not fix other findings.
- Do not change a test after the commit with the regression test.

## Stop if

- The finding of the task is not `APPROVED`.
- The defect does not exist.
- The task asks for a regression test, but it is inappropriate or cannot fail before the fix.
  Explain why and propose another way to verify the fix.
- The fix requires architectural changes, conflicts with `PLAN.md` or reveals a larger problem.

## Report

- Finding ID and root cause.
- Changes made.
- Results of the regression test, before and after the fix.
- Results of the quality gates.
- Remaining risks.
