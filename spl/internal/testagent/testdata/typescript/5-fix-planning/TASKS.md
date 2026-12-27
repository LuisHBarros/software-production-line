
## Review fixes

- [ ] FIX-001 — Refuse text that is not a duration

  Finding: R-001
  Severity: P1
  Risk: Low
  Complexity: Low
  Affected files: src/duration.ts, test/duration.test.ts

  Root cause:
  `matchAll` only visits the parts that match and skips everything else.

  Expected behavior:
  `parse` throws an error that quotes the text.

  Proposed correction:
  Compare the whole text with the pattern before adding the parts.

  Acceptance criteria:
  - AC-02

  Regression test:
  `5 minutes`, `1h 30` and the empty text throw an error.
