Feature directory: [FEATURE_DIR]

# Stage 2 — Test

Write the tests of task [TASK_ID], and nothing that makes them pass.

## Inputs

- `PLAN.md` with the approved requirements, and the task in `TASKS.md`.
- Tests in `PROJECT.md`: the conventions, and the environments that the tests need.
- The existing tests and the code around the task.
- [The check](../scripts/check.sh), which runs all quality gates.

## Outputs

- A commit with the failing tests only. Its trailer is
  `Production-Line: <feature>/[TASK_ID] test`.
- The box in `TASKS.md` stays open.

## Procedure

1. Inspect the existing tests and their patterns.
2. Run the checks first. Stop if unrelated failures exist.
3. Write tests for observable expected behavior, the acceptance criteria, failure scenarios,
   business invariants, boundary conditions, and concurrency and security constraints. Test
   behavior rather than implementation details, and avoid unnecessary mocks.
4. Run the new tests in every environment that they need.
5. Confirm that they fail because the required behavior is missing or incorrect. Compilation
   errors, infrastructure failures and unrelated failures are not valid evidence.

## Limits

- Do not change production code.

## Stop if

- The checks already fail for another reason.
- You cannot produce a meaningful failing test. Explain why.

## Report

- Task ID and the acceptance criteria that the tests cover.
- Tests created.
- The expected failure and the actual failure.
- Remaining gaps in coverage.
