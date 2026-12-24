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

## R-002 — Amounts and account numbers have the same type

- Severity: P3
- Confidence: High
- File: internal/service/transfer.go:31
- Decision: APPROVED
- Leads to: learning

### Problem
Both are plain integers, so a call with the two swapped compiles.

### Impact
The next caller can move the wrong amount without any check noticing.

### Reproduction
Swap the arguments of `Debit(account, amount)`. The build and all tests pass.

### Expected behavior
A rule or a type of its own makes the build fail.
