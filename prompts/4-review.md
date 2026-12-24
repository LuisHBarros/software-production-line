Feature directory: [FEATURE_DIR]

# Stage 4 — Review

Review one feature branch in a fresh session. Find concrete defects, gaps in the approved
requirements or design, and design that makes the next mistake easy.

## Inputs

- `PLAN.md`, with the original feature request and the approved acceptance criteria, unless you
  get those directly.
- The base, by default `Base branch` in `PROJECT.md`, and the reviewed revision, by default
  `HEAD`. A review reads commits only.
- As supporting evidence, if available: `TASKS.md`, earlier findings, the conventions of the
  project, and CI results for the reviewed commit.

## Outputs

- Only a Markdown report with the structure of [the review template](../templates/REVIEW.md),
  without a code fence around it. The caller saves it as `REVIEW.md`.
- In direct-write mode, write that file instead, and nothing else.
- A finding that no correction of this code solves, but a rule, a test or an instruction, has the
  line `- Leads to: learning`. All others lead to a fix and do not have the line.
- If the existing `REVIEW.md` already has decisions, leave it as it is and return the new
  report separately, so that the person can merge the two.

## Procedure

1. Use [code-review](../skills/code-review/SKILL.md) to find defects and gaps.
2. Use [architecture-review](../skills/architecture-review/SKILL.md) on the same branch to find
   what makes the next mistake easy.
3. Write one report with the findings of both.
4. In direct-write mode, run [the artifact check](../scripts/artifacts.sh) with the feature
   directory, and correct what it reports about `REVIEW.md`.

## Limits

- Do not change code, tests, tasks, plans or quality gates.
- Do not create fix tasks or approve findings. Every new finding starts as `PENDING`. The
  recommendation `APPROVE` is for the reviewed commit and never authorizes a fix.
- Treat examples only as a reference for the format.

## Stop if

- A required input is missing, ambiguous or inaccessible. Return a `BLOCK` report that names
  the missing evidence and how to resume, with "Unavailable" for missing metadata.
- The report is complete: a person decides on each finding.
