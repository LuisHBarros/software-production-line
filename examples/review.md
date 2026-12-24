# Review — transfers

- Base: main, 4f0c1d7a9b2e8c5d6a3f1e0b7c9d8a2f4e6b1c30
- Merge base: 4f0c1d7a9b2e8c5d6a3f1e0b7c9d8a2f4e6b1c30
- Reviewed commit: 9a7e3b1c5d2f8046e1b9c7a3d5f20864b8e6c1d2
- Scope and limitations: the whole branch. No gate path was changed and no test weakened.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | internal/service/transfer_test.go:21 |
| AC-02 | UNMET | R-001 |
| AC-03 | MET | internal/service/transfer_test.go:58 |
| AC-04 | MET | internal/handler/transfer_test.go:17 |
| AC-05 | UNVERIFIED | The database for this test was not available |

## Verification evidence

- Executed: `make check`, passed without the tests that need PostgreSQL
- CI: unavailable
- Inspection only: concurrent requests with one key

## Findings

### R-001 — A failed credit keeps the debit

- Severity: P1
- Confidence: High
- File: internal/service/transfer.go:87
- Requirement: AC-02
- Decision: APPROVED

**Problem** — Debit and credit run in two transactions.
**Impact** — The customer loses the amount until somebody corrects the balance by hand.
**Reproduction** — Let the credit return an error. The debit is still in the database.
**Expected behavior** — Both balances change or neither does.
**Regression test** — The credit fails, and both balances are the same as before.

### R-002 — An amount can be passed as an account number

- Severity: P3
- Confidence: High
- File: internal/service/transfer.go:31
- Requirement: contract of `Debit`
- Decision: APPROVED
- Leads to: learning

**Problem** — An API that is easy to use wrongly: both parameters are plain integers.
**Impact** — The next caller can move a wrong amount, and no check notices it.
**Reproduction** — Swap the arguments of `Debit(account, amount)`. The build and all tests pass.
**Expected behavior** — A check rejects such a call.
**Regression test** — A lint rule reports a public function that takes both as plain integers.

## Risks and optional improvements

- The log has no ID of the transfer, which makes support harder.

## Recommendation

REQUEST_CHANGES — AC-02 is not met. Correct R-001 and run the tests with PostgreSQL.
