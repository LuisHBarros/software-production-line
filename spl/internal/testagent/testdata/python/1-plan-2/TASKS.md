# Tasks — unique-slugs

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

## Implementation

- [ ] T01 — Find a free slug

  Requirements: AC-01
  Depends on: none
  Risk: Low

  Expected behavior:
  - `news` stays `news` if it is free, and becomes `news-3` if `news` and `news-2` are taken.
  - `news` stays `news` if nothing is taken.

  Verification:
  - A unit test for each of the two cases.
