Feature directory: [FEATURE_DIR]

# Stage 8 — Learn

Propose engineering learnings from the feature.

## Inputs

- `REVIEW.md`, `TASKS.md` and `VERIFICATION.md` of the feature.
- `LEARNINGS.md`, and the earlier reviews: each `REVIEW.md` under `Features`.
- Prevention mechanisms in `PROJECT.md`, and the rules, scripts and instructions listed there.

## Outputs

- `LEARNINGS.md`, with the structure of [the learnings template](../templates/LEARNINGS.md).
  New learnings start as `PROPOSED`.

## Procedure

For each finding confirmed by a person or by the verification:

1. Identify why the mistake was made and why no check caught it.
2. Look for the same root cause in earlier reviews and learnings.
3. If a learning already covers it, add the evidence and update its occurrences. If that
   learning is `ENFORCED`, report why its prevention failed.
4. Otherwise propose a new learning with the next free ID, and cite the finding. Do not turn a
   one-off mistake into a rule unless its severity justifies it, and do not propose what a rule
   already enforces.
5. Choose the strongest prevention that is practical: lint rule, script, test, then written
   instruction.

## Limits

- Modify only `LEARNINGS.md`.
- Do not implement a prevention yet.

## Stop if

- No finding was confirmed by a person or by the verification.
- The learnings are written: wait for the decision on each one.
