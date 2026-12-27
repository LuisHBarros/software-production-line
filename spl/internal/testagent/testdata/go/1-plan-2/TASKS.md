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
  - `AddTip(1000, 0)` is 1000.

  Verification:
  - A unit test with an exact tip and one that is rounded.
