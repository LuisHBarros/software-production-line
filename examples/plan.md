# Transfers between accounts

- Status: PROPOSED

## Problem

A client that retries after a timeout can move the money twice.

## Requirements

- Transfer an amount between two accounts.
- A retry with the same key does not transfer again.

## Acceptance Criteria

- AC-01: A transfer debits one account and credits the other.
- AC-02: A transfer over the balance answers 422 and changes nothing.
- AC-03: A repeated request returns the original result.
- AC-04: A request without a key answers 400.
- AC-05: Concurrent requests with one key change the balances once.

## Business Invariants

- The sum of all balances does not change.
- No balance is negative.

## Existing Architecture

Handler, service and repository layers. The service owns the transaction.

## Proposed Design

A `transfers` table with a unique key per client. The transfer and both
balance changes are written in one transaction.

## Alternatives Considered

An in-memory cache of keys: simpler, but a restart loses it (AC-03).

## Affected Components

Transfer handler, service and repository.

## API and Data Contracts

`POST /transfers` with a required `Idempotency-Key` header. New table `transfers`.

## Failure Scenarios

- The credit fails after the debit: both roll back.
- Two requests with one key: the second waits, then returns the first result.

## Test Strategy

Integration tests on PostgreSQL. AC-05 sends the requests in parallel.

## Risks

Deadlock between opposite transfers. Lock the accounts in id order.

## Migration and Rollback

The up migration adds the table and the down migration drops it.

## Out of Scope

Scheduled transfers and currencies.

## Definition of Done

Every criterion has a passing test and the quality gates pass.
