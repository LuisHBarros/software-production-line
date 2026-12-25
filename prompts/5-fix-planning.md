Feature directory: [FEATURE_DIR]

# Stage 5 — Fix planning

Turn the approved findings of the review into fix tasks.

## Inputs

- The findings in `REVIEW.md` with `Decision: APPROVED`, and no others. Those that also have
  `Leads to: learning` get no fix task: stage 8 takes them.
- `VERIFICATION.md`, if it exists.
- `PLAN.md` with the original requirements, and `TASKS.md`.
- The current implementation.

## Outputs

- `TASKS.md` with the new tasks at the end, in the fix task format of
  [the task template](../templates/TASKS.md) with every field. Existing tasks do not change.

## Procedure

1. Take each approved finding that has no fix task yet, and each one whose latest fix is done but
   `UNRESOLVED` or `PARTIALLY_RESOLVED` in `VERIFICATION.md`. That one gets a new task. Use
   [systematic-debugging](../skills/systematic-debugging/SKILL.md) up to the definition of the
   smallest fix. Change nothing while you investigate.
2. Classify the complexity and the risk of the fix.
3. Group findings that share the same root cause into one task.
4. Order the tasks by severity and dependencies.
5. Define a regression test that shows the defect before the fix. If a test is inappropriate,
   write `Regression test: none — <reason>` and put another way to verify the fix under
   Acceptance criteria.
6. List under `May change` the `Gate paths` that the fix has to change, or `none`. Name
   every new dependency under Proposed correction.
7. List under `Red exceptions` the ID of each test that may pass before the fix, for example one
   that guards existing behavior, and of each existing test that the task renames, removes or
   skips. Otherwise write `none`. The person approves them with the task.
8. Run [the artifact check](../scripts/artifacts.sh) with the feature directory, and correct
   what it reports about the new tasks.

## Limits

- Do not modify production code or tests.
- Do not implement a fix yet.

## Stop if

- No approved finding leads to a fix.
- A finding is invalid, ambiguous, outdated or conflicts with the approved plan. Flag it for
  the person instead of creating its task, and go on with the others.
- The root cause is in the architecture or the requirements. Recommend a change of `PLAN.md`
  before any implementation, and create no task for that finding.
- The tasks are written: wait for their approval. Point out every `May change`, every
  `Red exceptions` that is not `none`, and every new dependency. The person approves the tasks
  by committing `TASKS.md`.
