# Requirements — @FEATURE@

- Status: PROPOSED

<!-- Only a person changes the status to APPROVED or REJECTED. -->

## Request

<!-- In the words of the person, with "> " before each line, so that nothing in it counts as a
     heading, a status or a criterion of this file. No stage changes it. -->

@REQUEST@

## Problem

Two pages with the same title get the same URL today.

## Requirements

- Find a slug that no other page has.

## Assumptions

None.

## Acceptance Criteria

- AC-01: A free slug stays as it is. A taken one gets the first free number, starting with 2.
- AC-02: A slug has no dash at its start or end.

## Business Invariants

- The same title always gives the same slug.

## Failure Scenarios

- `news` and `news-2` are taken: the result is `news-3`.
- Nothing is taken: the slug stays as it is.

## Constraints

None.

## Questions

None.
