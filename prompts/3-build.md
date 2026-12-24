Feature directory: [FEATURE_DIR]

# Stage 3 — Build

Implement task [TASK_ID], whose tests are already committed.

## Inputs

- `PLAN.md` with the acceptance criteria, and the task in `TASKS.md`.
- The tests that stage 2 committed for the task.
- The existing implementation, and the architecture and conventions of the project.
- [The check](../scripts/check.sh), which runs all quality gates.

## Outputs

- A commit with the implementation and the ticked box in `TASKS.md`, if Git tracks that file.
  Its trailer is `Production-Line: <feature>/[TASK_ID] build`.

## Procedure

1. Make the tests of the task pass, with the existing architectural patterns.
2. Run the check from the root of the project.

## Limits

- Do not modify tests, not even to correct them.

## Stop if

- The implementation requires a change to the approved design. Explain why.
- A test of the task is wrong, or passes before you change anything.

## Report

- Changed files.
- Verification results.
- Remaining risks.
