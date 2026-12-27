# Tips

- Status: PROPOSED

## Problem

A tip has to be calculated by hand before the bill is split.

## Requirements

- Add a tip in percent to a total.

## Acceptance Criteria

- AC-01: `AddTip` adds the percentage to the total. Half a cent or more is rounded up.
- AC-02: The parts of `Split` add up to the total.

## Business Invariants

- No cent is lost or invented.

## Existing Architecture

One package without input or output. `Split` divides a total between people.

## Proposed Design

`AddTip(total, percent int) int` in `bill.go`, with whole numbers only.

## Alternatives Considered

Floats: shorter, but they round some amounts wrongly.

## Affected Components

`bill.go` and its tests.

## API and Data Contracts

`AddTip` is new. `Split` keeps its signature.

## Failure Scenarios

- 15% of 1010 is 151.5 cents: the tip is 152.
- A tip of 0% changes nothing.

## Test Strategy

Unit tests with exact amounts, also between two cents.

## Risks

None known.

## Migration and Rollback

Not needed: nothing is stored.

## Out of Scope

Currencies, and negative amounts.

## Definition of Done

Every criterion has a passing test and the quality gates pass.
