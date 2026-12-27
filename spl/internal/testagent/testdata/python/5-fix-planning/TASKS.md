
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
