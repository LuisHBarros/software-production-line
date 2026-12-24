# Engineering Learnings

## L-001 — Unchecked errors

- Category: Error handling
- Status: ENFORCED
- Occurrences: 3
- Severity: Medium
- Prevention: lint rule
- Mechanism: errcheck
- First observed: 2025-02-11
- Last observed: 2025-04-03
- Enforcement commit: 7b1e9d3f5a2c4e6088d0f1b3a5c7e9d2f4b6a8c0

### Evidence

- accounts/R-001
- statements/R-003
- cards/R-005

### Root cause

Nothing reported an error of an I/O call that the caller ignored.

### Action

Enable errcheck in golangci-lint.

### Verification

- An ignored error of `file.Close` was reported, and the lint failed.
- The existing code passes.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: errors that are assigned to `_` on purpose are not reported

## Without a learning

- cards/R-002: a wrong label, seen once and without consequences
