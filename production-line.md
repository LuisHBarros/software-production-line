# Software Production Line

## Purpose

Provide a repeatable, evidence-driven software
development workflow for AI coding agents.

## Execution rules

- Execute only the requested stage.
- Read only the context required for that stage.
- Respect human approval boundaries.
- Preserve existing project conventions.
- Do not silently expand scope.
- Never fabricate verification results.
- Stop when mandatory inputs are missing.
- Report conflicting instructions.
- Record decisions in the appropriate artifacts.

## Artifacts

Each feature has a directory, `docs/<feature>/`, with its
PLAN.md, TASKS.md, REVIEW.md and VERIFICATION.md.
`docs/LEARNINGS.md` is shared by all features.
Paths in the stages are relative to the root of the
project, except those that start with `../`, which are
relative to the file of the stage.

Review reads commits only: commit tests and build first.

## Stages

0. Requirements
1. Plan
2. Test
3. Build
4. Review
5. Fix Planning
6. Fix Execution
7. Independent Verification
8. Learn
9. Apply Learnings

```mermaid
flowchart TD
    R[Requirements] --> A[Plan]
    A --> P{Human Approval}
    P --> B[Test]
    B --> C[Build]
    C --> D[Check]
    D --> E[Review]
    E --> F[Human Triage]
    F --> X[Fix Planning]
    X --> G[Fix Execution]
    G --> H[Verification]
    H --> I{Approved?}
    I -->|No| G
    I -->|Yes| J[Learn]
    J --> K[Learning Proposals]
    K --> L{Human Approval}
    L -->|Approved| M[Apply Learnings]
    L -->|Deferred| N[LEARNINGS.md]
    M --> O[Validate Prevention]
    O --> N
    N --> R
    M -.-> B
    M -.-> D
    M -.-> E
```
