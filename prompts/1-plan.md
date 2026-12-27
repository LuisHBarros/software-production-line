Feature directory: [FEATURE_DIR]

# Stage 1 — Plan

Write a technical plan for the approved requirements, and split it into tasks.

## Inputs

- The requirements that the person approved: `REQUIREMENTS.md` in the feature directory if it is
  there, and otherwise from this session or as a text.
- The code, its architecture and conventions, and the tests around the change.
- Change together, a section of `PROJECT.md`.

## Outputs

- `PLAN.md`, with the structure of [the plan template](../templates/PLAN.md) and
  `- Status: PROPOSED`.
- `TASKS.md`, with the structure of [the task template](../templates/TASKS.md).

## Procedure

1. Inspect the existing code. Identify components to reuse, and the contracts and dependencies
   that the change affects.
2. Plan every item under Change together that applies.
3. Prefer the simplest design that fits the existing architecture and the approved
   requirements. Consider alternatives only when they involve a meaningful trade-off.
4. Give each acceptance criterion a stable ID. Keep those of `REQUIREMENTS.md`.
5. Name every new dependency, and under API and Data Contracts every new function or type that
   the tests will call.
6. Break the implementation into small tasks that can be verified independently. Each one names
   its acceptance criteria, dependencies, risk and verification.
7. List under `May change` the `Gate paths` that a task has to change, and only those. By
   approving the plan, the person allows it.
8. List under `Red exceptions` the ID of each test that may pass before the implementation, for
   example one that guards existing behavior, and of each existing test that the task renames,
   removes or skips. Otherwise write `none`. By approving the plan, the person allows them.
9. Run [the artifact check](../scripts/artifacts.sh) with the feature directory, and correct
   what it reports about your files.

A plan that was sent back or is `REJECTED` has the reason in the message of the last commit of
`PLAN.md` or `TASKS.md`. Plan again in the same files, and keep the IDs that still mean the same.

## Limits

- Do not write production code.
- Do not write tests yet.
- Do not change `REQUIREMENTS.md`.

## Stop if

- The requirements are not approved: there is a `REQUIREMENTS.md` that is not `APPROVED`, or there
  is none and the person has not approved them.
- `PLAN.md` and `TASKS.md` are written: wait for the approval of the plan.
