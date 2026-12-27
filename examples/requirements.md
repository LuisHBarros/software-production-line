# Requirements — transfers

- Status: PROPOSED

## Request

> Clients can transfer money between two accounts.
>
> The app on the phone retries after a timeout, and that must not move the money twice.

## Problem

A client that retries after a timeout can move the money twice.

## Requirements

- Transfer an amount between two accounts.
- A retry with the same key does not transfer again.

## Assumptions

- Both accounts have the same currency.
- The client makes the key, and sends the same one when it retries.

## Acceptance Criteria

- AC-01: A transfer debits one account and credits the other.
- AC-02: A transfer over the balance answers 422 and changes nothing.
- AC-03: A repeated request returns the original result.
- AC-04: A request without a key answers 400.
- AC-05: Concurrent requests with one key change the balances once.

## Business Invariants

- The sum of all balances does not change.
- No balance is negative.

## Failure Scenarios

- The credit fails after the debit.
- Two requests with one key arrive at the same time.

## Constraints

- Two transfers between the same accounts can run at the same time.

## Questions

- Can one account be both sides of a transfer? Assumed: no, it answers 422.
