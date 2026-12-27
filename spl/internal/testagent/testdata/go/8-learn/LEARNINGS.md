# Engineering Learnings

## L-001 — Amounts whose parts do not add up

- Category: Correctness of amounts
- Status: PROPOSED
- Occurrences: 1
- Severity: Medium
- Prevention: test
- Mechanism: a test compares the sum of the parts with the total for many totals
- First observed: 2026-12-27
- Last observed: 2026-12-27
- Enforcement commit: none

### Evidence

- @FEATURE@/R-001

### Root cause

No test had a total that is not a multiple of the number of people.

### Action

Test `Split` with every total from 0 to 100 and up to 7 people, and compare the sum of the parts with the total.

### Verification

- Not implemented.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: none observed
