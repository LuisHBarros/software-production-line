## R-001 — Missing transaction atomicity

Status: RESOLVED

Evidence:
- Both operations use the same transaction.
- Regression test covers rollback.
- Existing behavior is preserved.

Remaining risks:
- Concurrent transfer behavior requires
  separate verification.