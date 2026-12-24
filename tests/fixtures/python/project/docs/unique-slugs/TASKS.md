# Tasks — unique-slugs

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

## Implementation

- [ ] T01 — Find a free slug

  Requirements: AC-01
  Depends on: none
  Risk: Low

  Expected behavior:
  - `news` stays `news` if it is free, and becomes `news-3` if `news` and `news-2` are taken.

  Verification:
  - A unit test for each of the two cases.

## Review fixes

- [ ] FIX-001 — Remove dashes at the start and end

  Finding: R-001
  Severity: P2
  Risk: Low
  Complexity: Low
  Affected files: slugs/__init__.py, tests/test_slugs.py

  Root cause:
  Signs before the first word and after the last one are replaced like those between words.

  Expected behavior:
  A slug starts and ends with a letter or a digit.

  Proposed correction:
  Strip the dashes from the result.

  Acceptance criteria:
  - AC-02

  Regression test:
  The slug of `"What now?"`, with the quotes, is `what-now`.
