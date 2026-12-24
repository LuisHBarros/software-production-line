Feature directory: [FEATURE_DIR]

# Stage 8 — Learn

Propose engineering learnings from the feature.

## Inputs

- `REVIEW.md` of the feature, with `TASKS.md` and `VERIFICATION.md` if they exist. The review of
  a component leaves only a `REVIEW.md`, and that is enough.
- Findings with `Decision: APPROVED` and `Leads to: learning` have no fix task and no
  verification. The approval is all they need.
- `LEARNINGS.md`, and the earlier reviews: each `REVIEW.md` under `Features`.
- Prevention mechanisms in `PROJECT.md`, and the rules, scripts and instructions listed there.

## Outputs

- `LEARNINGS.md`, with the structure of [the learnings template](../templates/LEARNINGS.md).
  New learnings start as `PROPOSED`. Every confirmed finding of the feature is in it afterwards,
  as evidence or under `## Without a learning`.

## Procedure

1. Use [engineering-learn](../skills/engineering-learn/SKILL.md).
2. Run [the artifact check](../scripts/artifacts.sh) with the feature directory, and correct
   what it reports about `LEARNINGS.md`.

## Limits

- Modify only `LEARNINGS.md`: no code, rule, test or instruction.

## Stop if

- No finding was confirmed by a person or by the verification.
- `LEARNINGS.md` is written: wait for the decision on each one.
