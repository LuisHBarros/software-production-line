# Format a duration

- Status: PROPOSED

## Problem

The package reads durations, but cannot write them.

## Requirements

- Write a number of seconds as a duration.

## Acceptance Criteria

- AC-01: `format` returns the shortest text that `parse` reads as the same seconds, and `0s`
  for zero.
- AC-02: `parse` throws an error if any part of the text is not a duration.

## Business Invariants

- `parse(format(seconds))` is `seconds`.

## Existing Architecture

One module without input or output. `parse` reads a text.

## Proposed Design

`format(seconds: number): string` in `src/duration.ts`, with the same units as `parse`.

## Alternatives Considered

Always all three units: simpler, but `0h0m5s` is hard to read.

## Affected Components

`src/duration.ts` and its tests.

## API and Data Contracts

`format` is new. `parse` keeps its signature.

## Failure Scenarios

- `parse('5 minutes')` throws instead of returning a wrong number.
- More than a day stays in hours: 90000 is `25h`.

## Test Strategy

Unit tests with exact texts.

## Risks

A caller may count on `parse` returning 0 for any text. None is known.

## Migration and Rollback

Not needed: nothing is stored.

## Out of Scope

Days, fractions and negative durations.

## Definition of Done

Every criterion has a passing test and the quality gates pass.
