
## Review fixes

- [ ] FIX-001 — Split the remainder too

  Finding: R-001
  Severity: P1
  Risk: Low
  Complexity: Low
  Affected files: bill.go, bill_test.go

  Root cause:
  The division drops the remainder, and nothing gives it to anybody.

  Expected behavior:
  The parts add up to the total and differ by at most one cent.

  Proposed correction:
  Give one more cent to the first people, as many as the remainder.

  Acceptance criteria:
  - AC-02

  Regression test:
  `Split(1000, 3)` is 334, 333, 333.
