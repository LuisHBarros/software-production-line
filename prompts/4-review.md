Feature directory: [FEATURE_DIR]

# Stage 4 — Review

Review one feature branch in a fresh session. Find concrete defects, and gaps in the approved
requirements or design.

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
- If the existing `REVIEW.md` already has decisions, leave it as it is and return the new
  report separately, so that the person can merge the two.

## Procedure

1. Resolve both revisions to full commit SHAs. Record their merge base and inspect
   `git diff <base-sha>...<reviewed-sha>`. Read related code, callers, tests and contracts at
   the reviewed revision. Exclude uncommitted changes and disclose any that affect the review.
   Never guess a requirement or invent a commit.
2. Map each acceptance criterion to implementation and test evidence. Challenge the plan
   against the original request, including missing behavior and invalid assumptions.
3. Trace relevant success and failure paths. Check authorization, data integrity, concurrency,
   recovery, API and database compatibility, performance, complexity and operational readiness.
4. Ask whether the tests would catch a broken implementation. Report unverified behavior.
5. Prioritize changes introduced or exposed by the branch. Separate existing issues, uncertain
   risks and optional improvements from confirmed defects. Skip style that automation covers.
6. Group duplicate symptoms by root cause. Give each finding a stable ID from `R-001` on. Keep
   the earlier ID of the same issue.
7. Write the findings with the highest severity first. If there are none, write "No confirmed
   findings" without the sample block.

- `P0`: critical harm such as data loss or unauthorized access.
- `P1`: major incorrect behavior or a broken core workflow.
- `P2`: localized defect with limited impact.
- `P3`: minor confirmed defect.
- `BLOCK` for a `P0` or missing evidence that prevents a reliable review.
- `REQUEST_CHANGES` for other required corrections or unmet criteria.
- `APPROVE` when all required criteria are supported and no required corrections remain.

## Limits

- Do not change code, tests, tasks, plans or quality gates.
- Do not create fix tasks or approve findings. Every new finding starts as `PENDING`. The
  recommendation `APPROVE` is for the reviewed commit and never authorizes a fix.
- Treat examples only as a reference for the format.

## Stop if

- A required input is missing, ambiguous or inaccessible. Return a `BLOCK` report that names
  the missing evidence and how to resume, with "Unavailable" for missing metadata.
- The report is complete: a person decides on each finding.
