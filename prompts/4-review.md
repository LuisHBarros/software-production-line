Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

# Independent review

Review one feature branch in a fresh session. Identify concrete defects and gaps in the approved requirements or design. Stop after handing the report to the human reviewer.

## Inputs

- Feature directory containing PLAN.md (see the first line).
- Original feature request and approved acceptance criteria, supplied directly or recorded in the plan. Use existing criterion IDs or quote the relevant requirement.
- Base ref (default: master) and reviewed ref (default: HEAD).
- When available, use project conventions (CLAUDE.md, .claude/rules/), TASKS.md, prior findings and CI results for the reviewed commit as supporting evidence.

Resolve both refs to full commit SHAs. Record their merge base and inspect git diff <base-sha>...<reviewed-sha>. Read related code, callers, tests and contracts at the reviewed revision. Exclude uncommitted changes and disclose any that affect the review.

If a required input is missing, ambiguous or inaccessible, return a BLOCK report identifying the missing evidence and how to resume. Never guess a requirement or invent a commit.

## Review procedure

Map each acceptance criterion to implementation and test evidence. Challenge the plan against the original request, including missing behavior and invalid assumptions.

Trace relevant success and failure paths. Check authorization, data integrity, concurrency, recovery, API and database compatibility, performance, complexity and operational readiness.

Ask whether the tests would catch a broken implementation. Distinguish checks you ran from code you inspected and external CI results. Report unverified behavior explicitly.

Prioritize changes introduced or exposed by the branch. Separate pre-existing issues, uncertain risks and optional improvements from confirmed defects. Skip style preferences covered by automation.

Group duplicate symptoms by root cause. Give each distinct finding a stable feature-local ID starting at R-001. Preserve prior IDs for the same issue and never recycle IDs.

## Output contract

Return only a Markdown report with the structure of ../templates/REVIEW.md, without an outer code fence. The caller saves it as REVIEW.md in the feature directory. In direct-write mode, write only that report. Never overwrite existing human decisions. If a report already contains triage, return the new draft separately for reconciliation.

Do not edit code, tests, tasks, plans or quality gates. Do not commit, create fix tasks or approve findings. Treat examples as formatting references only.

Repeat the finding block as needed, highest severity first. If none are confirmed, write "No confirmed findings" and omit the sample block. Use "Unavailable" for missing metadata in a blocked report.

## Decision rules

- P0: critical harm such as data loss or unauthorized access.
- P1: major incorrect behavior or a broken core workflow.
- P2: localized defect with limited impact.
- P3: minor confirmed defect.
- BLOCK for a P0 or missing evidence that prevents a reliable review.
- REQUEST_CHANGES for other required corrections or unmet criteria.
- APPROVE when all required criteria are supported and no required corrections remain.

The recommendation applies to the reviewed commit only. Every new finding starts as PENDING. Only a human may set APPROVED, REJECTED or DEFERRED. Fix Planning consumes only explicitly APPROVED findings. A report-level APPROVE never authorizes a fix.
