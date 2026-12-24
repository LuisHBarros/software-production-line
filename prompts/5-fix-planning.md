Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

Read CLAUDE.md, PLAN.md, TASKS.md and REVIEW.md.

Analyze each human-approved finding against the
current implementation and original requirements.

For each finding:

1. Verify that the reported problem actually exists.
2. Identify its root cause.
3. Identify affected components and dependencies.
4. Define the smallest safe correction.
5. Define a regression test that demonstrates
   the defect before the fix, when applicable.
6. Identify potential side effects.
7. Classify implementation complexity and risk.

Group findings that share the same root cause.
Order tasks by severity and dependencies.

Append actionable tasks to TASKS.md, preserving
existing completed tasks.

Use the fix task format of
../templates/TASKS.md.

Each task must include:
- Finding ID
- Severity
- Root cause
- Expected behavior
- Proposed correction
- Regression test
- Acceptance criteria
- Affected files
- Risk level

If a finding is invalid, ambiguous, outdated or
conflicts with the approved plan, flag it for
human review instead of creating a fix task.

If the root cause is an architectural or
requirements issue, recommend updating PLAN.md
before implementation.

Do not modify production code.
Do not modify tests.
Do not implement fixes yet.
