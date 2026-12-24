Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

Read CLAUDE.md, PLAN.md, REVIEW.md and TASKS.md.

Implement only the following approved fix task:
[TASK_ID]

Before making changes:
- Confirm the reported defect exists.
- Understand its root cause.
- Inspect affected callers and dependencies.
- Run the baseline checks.

Follow this workflow:

1. Write a regression test that reproduces
   the defect, when applicable.
2. Run the test and confirm it fails for
   the expected reason.
3. Commit the failing regression test separately.
4. Implement the smallest safe correction.
5. Run the regression test again.
6. Run ../scripts/check.sh from the project.
7. Inspect the final diff for unintended changes.

Constraints:
- Preserve existing public contracts.
- Preserve unrelated behavior.
- Do not weaken, remove or bypass tests.
- Do not modify quality gates.
- Do not introduce unrelated refactoring.
- Do not add dependencies without approval.
- Do not fix unrelated findings.
- Do not suppress errors to make checks pass.

If a regression test is inappropriate, explain
why and provide an alternative verification.

If the fix requires architectural changes,
conflicts with PLAN.md or reveals a larger
problem, stop and report it.

Mark the task as completed only after all
required checks pass.

Commit the fix separately.

Report:
- Finding ID
- Root cause
- Changes made
- Regression test results
- Quality gate results
- Remaining risks
