Feature directory: [FEATURE_DIR]

# Stage 3 — Build

Implement task [TASK_ID], whose tests are already committed.

## Inputs

- `PLAN.md` with the acceptance criteria, and the task in `TASKS.md`.
- The tests that stage 2 committed for the task.
- The existing implementation, and the architecture and conventions of the project.
- [The check](../scripts/check.sh), which runs all quality gates.

## Outputs

- A commit with the implementation and the ticked box in `TASKS.md`. Its trailer is
  `Production-Line: <feature>/[TASK_ID] build`.

## Procedure

Use [test-driven-development](../skills/test-driven-development/SKILL.md): Before you start,
and Green. Red is done.

## Limits

- Do not change a file under `Test paths` in `PROJECT.md`. With `none`, that means the tests
  inside the source files.

## Stop if

- The implementation requires a change to the approved design. Explain why.
- The skill tells you to stop: a check fails that has nothing to do with this task, or a test is
  wrong.
- The tests of the task already pass before you change anything, unless an earlier session was
  interrupted: a commit with the trailer of this stage already has the implementation. Then finish
  what is missing, for example the box.

## Report

- Changed files.
- Verification results.
- Remaining risks.
