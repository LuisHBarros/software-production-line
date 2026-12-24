## Review fixes

- [ ] FIX-001 — Ensure atomic transfers

  Finding: R-001
  Severity: P1
  Risk: High
  Complexity: Medium
  May change: none

  Root cause:
  Independent database operations.

  Acceptance criteria:
  - Failed credit rolls back debit.
  - Successful transfers preserve total balance.
  - Existing tests remain green.

  Regression test:
  Simulate failure during credit.