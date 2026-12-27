# Tasks — format-duration

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

## Implementation

- [ ] T01 — Write a duration

  Requirements: AC-01
  Depends on: none
  Risk: Low

  Expected behavior:
  - 5405 seconds is `1h30m5s`, 3600 is `1h` and 0 is `0s`.
  - 90000 seconds is `25h`.

  Verification:
  - A unit test with these three values.
