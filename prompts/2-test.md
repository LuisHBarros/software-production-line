Feature directory: [FEATURE_DIR]

Implement tests for the following task:
[TASK_ID]

Read the approved requirements, PLAN.md,
TASKS.md and project conventions.

Before writing tests:
- Inspect existing tests and testing patterns.
- Run the baseline checks.
- Stop if unrelated failures exist.

Write tests that verify:
- Observable expected behavior.
- Acceptance criteria.
- Relevant failure scenarios.
- Business invariants.
- Boundary conditions.
- Relevant concurrency and security constraints.

Requirements:
- Test behavior rather than implementation details.
- Follow existing project testing conventions.
- Avoid unnecessary mocks.
- Do not modify production code.
- Do not weaken existing tests.
- Do not modify quality gates.
- Do not introduce unapproved dependencies.

Run the new tests. A test ending in Dialect is
skipped on SQLite: run it on PostgreSQL and MySQL.

Confirm that they fail because the required
behavior is missing or incorrect.

Compilation errors, infrastructure failures
and unrelated failures are not valid evidence.

If a meaningful failing test cannot be produced,
stop and explain why.

Commit the failing tests separately.

Report:
- Task ID.
- Covered acceptance criteria.
- Tests created.
- Expected failure.
- Actual failure.
- Remaining coverage gaps.
