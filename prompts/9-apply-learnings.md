Learnings: [LEARNING_IDS]

# Stage 9 — Apply learnings

Implement the prevention of the learnings in the first line, and of no others.

## Inputs

- The learnings in `LEARNINGS.md`, with `Status: APPROVED`.
- Prevention mechanisms in `PROJECT.md`, the instructions of the project, its quality gates and
  the configuration of the tools concerned.
- [The check](../scripts/check.sh), which runs all quality gates.

## Outputs

- A separate commit for each independent improvement.
- `LEARNINGS.md`, updated to what was really implemented and verified, and committed.

## Procedure

1. Follow [applying a learning](../skills/engineering-learn/references/apply.md).
2. Before you commit `LEARNINGS.md`, run [the artifact check](../scripts/artifacts.sh) without
   arguments, and correct what it reports about that file.

## Limits

- Do not change production code that the learning does not concern.

## Stop if

- The current branch is the `Base branch` or a protected one: this stage commits.
- A learning is not `APPROVED`. Go on with the others.
- The checks fail before you change anything, or a new rule reports many existing violations.

## Report

- Implemented learnings.
- Modified files.
- Validation evidence.
- Results of the quality gates.
- Remaining limitations.
