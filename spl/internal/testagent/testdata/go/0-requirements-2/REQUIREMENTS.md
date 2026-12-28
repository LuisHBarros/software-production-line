# Requirements — @FEATURE@

- Status: PROPOSED

<!-- Only a person changes the status to APPROVED or REJECTED. -->

## Request

<!-- In the words of the person, with "> " before each line, so that nothing in it counts as a
     heading, a status or a criterion of this file. No stage changes it. -->

@REQUEST@

## Problem

The bill has to be split with a tip, which people work out by hand today.

## Requirements

- Add a tip in percent to a total.

## Assumptions

None.

## Acceptance Criteria

- AC-01: The percentage is added to the total. Half a cent or more is rounded up.
- AC-02: The parts of a split add up to the total.

## Business Invariants

- No cent is lost or invented.

## Failure Scenarios

- 15% of 1010 is 151.5 cents: the tip is 152.
- A tip of 0% changes nothing.

## Constraints

None.

## Questions

None.
