- [ ] T03 — Reject duplicate transfers

  Requirements: AC-03, AC-05
  Depends on: T01, T02
  Risk: High

  Expected behavior:
  - Repeated requests return the original result.
  - Account balances change only once.

  Verification:
  - Sequential duplicate requests.
  - Concurrent duplicate requests.
  - Integration test with PostgreSQL.
