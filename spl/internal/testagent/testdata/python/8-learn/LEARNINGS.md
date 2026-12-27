# Engineering Learnings

## L-001 — Signs at the end of a title

- Category: Input at the edges
- Status: PROPOSED
- Occurrences: 1
- Severity: Medium
- Prevention: test
- Mechanism: a test makes slugs of titles that start and end with each sign
- First observed: 2026-12-27
- Last observed: 2026-12-27
- Enforcement commit: none

### Evidence

- @FEATURE@/R-001

### Root cause

The tests had only titles that start and end with a letter.

### Action

Test `slugify` with every ASCII sign before and after a word, and expect the word alone.

### Verification

- Not implemented.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: none observed
