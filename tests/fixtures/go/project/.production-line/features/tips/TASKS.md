# Tasks — tips

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

## Implementation

- [ ] T01 — Add a tip to a total

  Requirements: AC-01
  Depends on: none
  Risk: Low

  Expected behavior:
  - `AddTip(1000, 10)` is 1100, and `AddTip(1010, 15)` is 1162.

  Verification:
  - A unit test with an exact tip and one that is rounded.

## Review fixes

- [ ] FIX-001 — Split the remainder too

  Finding: R-001
  Severity: P1
  Risk: Low
  Complexity: Low
  Affected files: bill.go, bill_test.go

  Root cause:
  The division drops the remainder, and nothing gives it to anybody.

  Expected behavior:
  The parts add up to the total and differ by at most one cent.

  Proposed correction:
  Give one more cent to the first people, as many as the remainder.

  Acceptance criteria:
  - AC-02

  Regression test:
  `Split(1000, 3)` is 334, 333, 333.
