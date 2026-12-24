## R-001 — Missing transaction atomicity

- Severity: P1
- Confidence: High
- File: internal/service/transfer.go:87
- Decision: APPROVED

### Problem
Debit and credit execute outside a transaction.

### Impact
A failed credit may leave inconsistent balances.

### Reproduction
Simulate a database failure after debit.

### Expected behavior
Both operations succeed or both are rolled back.