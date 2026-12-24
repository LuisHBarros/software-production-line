---
name: code-review
description: Review a branch or a range of commits against its requirements and find concrete defects, with evidence, severity and a recommendation. Use it before a merge, for a pull request or a diff, or to check if a change does what was asked and what it breaks. It reports and changes nothing.
---

# Code review

Does the change do what was asked, and what does it break? Report defects that you can support
with evidence. Change nothing.

## 1. Scope

- Resolve the base and the reviewed revision to full commit SHAs. Record their merge base and
  inspect `git diff <base-sha>...<reviewed-sha>`.
- Read the related code, callers, tests and contracts at the reviewed revision, not only the
  lines of the diff.
- Exclude uncommitted changes, and disclose any that affect the review.
- Never guess a requirement or invent a commit. If the evidence for a reliable review is
  missing, the recommendation is `BLOCK`.

## 2. Requirements

- Map each acceptance criterion to its implementation and its test. Use the ID of the
  criterion, or quote the requirement if it has none.
- Challenge the plan against the original request: missing behavior and invalid assumptions.

## 3. Behavior

- Trace the relevant success and failure paths.
- Check authorization, data integrity, concurrency, recovery, compatibility of APIs and
  databases, performance and operational readiness.

## 4. Tests and gates

- Ask of each test whether it would catch a broken implementation.
- List every changed file under `Gate paths` in `PROJECT.md`, and every test that was removed,
  skipped or weakened, under Scope and limitations of the report. Write "none" if there are
  none. A change that no approved task allows under `May change` is a finding.
- Keep apart the checks that you ran, the code that you only inspected, and results from CI.
  Report behavior that nobody verified as unverified.

## 5. Findings

- Prioritize what the branch introduces or exposes.
- Separate confirmed defects from problems that existed before, uncertain risks and optional
  improvements. Those go under Risks and optional improvements.
- Skip style preferences that automation covers.
- Group symptoms with the same root cause into one finding.
- Give each finding an ID that is stable in this feature, starting at `R-001`. The same problem
  keeps the ID of an earlier review. Never recycle an ID.

| Severity | Meaning |
| --- | --- |
| `P0` | Critical harm, such as data loss or unauthorized access |
| `P1` | Major incorrect behavior, or a broken core workflow |
| `P2` | Localized defect with limited impact |
| `P3` | Minor confirmed defect |

## 6. Report

Without another format, use [the review template](../../templates/REVIEW.md). Repeat its
finding block for each finding, highest severity first. If none is confirmed, write "No
confirmed findings" and leave out the sample block.

The recommendation is for the reviewed commit only:

- `BLOCK`: there is a defect with `P0`, or missing evidence prevents a reliable review. For
  design findings the skill architecture-review says when they count.
- `REQUEST_CHANGES`: other corrections are required, or a criterion is not met.
- `APPROVE`: all required criteria are supported by evidence, and no required correction
  remains.
