# Requirements — @FEATURE@

- Status: PROPOSED

<!-- Only a person changes the status to APPROVED or REJECTED. -->

## Request

<!-- In the words of the person, with "> " before each line, so that nothing in it counts as a
     heading, a status or a criterion of this file. No stage changes it. -->

@REQUEST@

## Problem

The package reads durations, but cannot write them.

## Requirements

- Write a number of seconds as a duration.

## Assumptions

None.

## Acceptance Criteria

- AC-01: The result is the shortest text that is read as the same seconds, and `0s` for zero.
- AC-02: Reading fails if any part of the text is not a duration.

## Business Invariants

- Writing seconds and reading them again gives the same seconds.

## Failure Scenarios

- `5 minutes` is refused, and not read as a wrong number.
- More than a day stays in hours: 90000 is `25h`.

## Constraints

None.

## Questions

None.
