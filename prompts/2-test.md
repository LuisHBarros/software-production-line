Feature directory: [FEATURE_DIR]

# Stage 2 — Test

Write the tests of task [TASK_ID], and nothing that makes them pass.

## Inputs

- `PLAN.md` with the approved requirements, and the task in `TASKS.md`.
- Tests in `PROJECT.md`: the conventions, and the environments that the tests need.
- The existing tests and the code around the task.
- [The check](../scripts/check.sh), which runs all quality gates.
- [The test report](../scripts/test-report.sh), which prints the result of each test. The loop
  judges the red of the task by it.

## Outputs

- A commit with the failing tests, and with the declarations that they need, if any. Its
  trailer is `Production-Line: <feature>/[TASK_ID] test`.
- The box in `TASKS.md` stays open.

## Procedure

Use [test-driven-development](../skills/test-driven-development/SKILL.md): Before you start,
and Red. Leave Green to stage 3.

## Limits

- Do not change production code. The only exception is the empty declaration that the skill
  describes, and only if `PLAN.md` names it.

## Stop if

- The skill tells you to stop: a check fails that has nothing to do with this task, or no
  meaningful failing test is possible.
- A new test passes, and `Red exceptions` of the task does not name it. Only the person can add
  it there.
- A test needs a declaration that `PLAN.md` does not name.

## Report

- Task ID and the acceptance criteria that the tests cover.
- Tests created, and declarations added to production code, if any.
- The expected failure and the actual failure, and the result of each new test in the report.
- Remaining gaps in coverage.
