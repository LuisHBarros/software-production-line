# Engineering Learnings

## L-001 — Unchecked errors

- Category: Error handling
- Status: ENFORCED
- Occurrences: 3
- Severity: Medium
- Prevention: Static analysis
- Mechanism: errcheck

### Evidence

- feature-001/R-001
- feature-002/R-003
- feature-003/R-005

### Root cause

Implementation frequently ignores returned
errors from I/O operations.

### Action

Enable errcheck in golangci-lint.

### Verification

- Existing codebase passes lint.
- Representative unchecked errors are detected.
- Quality gate executes the linter.