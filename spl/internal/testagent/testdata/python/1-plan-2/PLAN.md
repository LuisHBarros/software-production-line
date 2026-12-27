# Unique slugs

- Status: PROPOSED

## Problem

Two pages with the same title get the same URL.

## Requirements

- Find a slug that no other page has.

## Acceptance Criteria

- AC-01: `unique` returns the slug if it is free, otherwise the slug with the first free
  number, starting with 2.
- AC-02: A slug has no dash at its start or end.

## Business Invariants

- The same title always gives the same slug.

## Existing Architecture

One package without input or output. `slugify` turns a title into a slug.

## Proposed Design

`unique(slug, taken)` in `slugs/__init__.py`. The caller knows which slugs are taken.

## Alternatives Considered

A random suffix: no search, but the URL changes every time.

## Affected Components

`slugs/__init__.py` and its tests.

## API and Data Contracts

`unique` is new. `slugify` keeps its signature.

## Failure Scenarios

- `news` and `news-2` are taken: the result is `news-3`.
- Nothing is taken: the slug stays as it is.

## Test Strategy

Unit tests with a free slug and with taken ones.

## Risks

None known.

## Migration and Rollback

Not needed: nothing is stored.

## Out of Scope

Letters with accents.

## Definition of Done

Every criterion has a passing test and the quality gates pass.
