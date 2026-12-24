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

For each learning:

1. Confirm the original problem and evidence, and run the checks.
2. Implement the smallest effective prevention with the first mechanism in `PROJECT.md` that
   can catch it. Do not duplicate rules or add broad exceptions. Keep instructions concise.
3. Verify that it detects a representative example of the original mistake, and that valid
   implementations still pass.
4. Run the check from the root of the project.
5. Document the prevention. Write `ENFORCED` only after it has been validated.

## Limits

- Do not change production code that the learning does not concern.

## Stop if

- A learning is not `APPROVED`. Go on with the others.
- A new rule reports many existing violations. Report them and propose a migration strategy
  instead of suppressing them silently.

## Report

- Implemented learnings.
- Modified files.
- Validation evidence.
- Results of the quality gates.
- Remaining limitations.
