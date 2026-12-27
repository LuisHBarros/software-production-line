# Tasks — <feature>

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ".
     "Route: <tool>, <model>, <effort>" below Risk is optional. Write it only if the person names a
     tool for this task: it comes before every rule of RUN.md. -->

## Implementation

- [ ] T01 — <title>

  Requirements: <AC-01>
  Depends on: <none / T00>
  Risk: <High / Medium / Low>
  May change: <paths, or none>
  Red exceptions: <test IDs, or none>

  Expected behavior:
  - <observable result>

  Verification:
  - <test, and the environments it needs>

## Review fixes

- [ ] FIX-001 — <title>

  Finding: <R-001>
  Severity: <P0 / P1 / P2 / P3>
  Risk: <High / Medium / Low>
  Complexity: <High / Medium / Low>
  Affected files: <paths>
  May change: <paths, or none>
  Red exceptions: <test IDs, or none>

  Root cause:
  <cause>

  Expected behavior:
  <required outcome>

  Proposed correction:
  <smallest safe change>

  Acceptance criteria:
  - <criterion>

  Regression test:
  <scenario and assertion, or: none — <reason>>
