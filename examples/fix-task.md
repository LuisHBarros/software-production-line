## Review fixes

- [ ] FIX-001 — Debit and credit in one transaction

  Finding: R-001
  Severity: P1
  Risk: High
  Complexity: Medium
  Affected files: internal/service/transfer.go, internal/repository/account.go
  May change: none
  Red exceptions: none

  Root cause:
  The service opens a transaction for each balance.

  Expected behavior:
  Both balances change or neither does.

  Proposed correction:
  Open one transaction in the service and pass it to both calls.

  Acceptance criteria:
  - A failed credit rolls back the debit.
  - A successful transfer preserves the total balance.

  Regression test:
  The credit returns an error, and both balances are the same as before.
