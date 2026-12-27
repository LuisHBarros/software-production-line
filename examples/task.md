- [ ] T03 — Reject duplicate transfers

  Requirements: AC-03, AC-05
  Depends on: T01, T02
  Risk: High
  Route: claude, opus, high
  May change: none
  Red exceptions:
  - TestTransfer/different_keys_are_different_transfers

  Expected behavior:
  - Repeated requests return the original result.
  - Account balances change only once.

  Verification:
  - Sequential duplicate requests.
  - Concurrent duplicate requests.
  - Integration test with PostgreSQL.
