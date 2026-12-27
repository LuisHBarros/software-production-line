# Engineering Learnings

## L-001 — Text that is skipped without an error

- Category: Input validation
- Status: PROPOSED
- Occurrences: 1
- Severity: Medium
- Prevention: test
- Mechanism: a test gives each function that reads text something else around a valid text
- First observed: 2026-12-27
- Last observed: 2026-12-27
- Enforcement commit: none

### Evidence

- @FEATURE@/R-001

### Root cause

`matchAll` skips what does not match, and no test had such a text.

### Action

Test `parse` with a sign before, between and after the parts of a valid text, and expect an error.

### Verification

- Not implemented.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: none observed
