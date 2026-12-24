Feature request: [description]

# Stage 0 — Requirements

Turn the feature request into requirements that a person can approve.

## Inputs

- The feature request in the first line.
- The project as it is today, only to understand the request.

## Outputs

An answer in the chat, not a file: the results of the procedure, and your questions. Stage 1
writes it into `PLAN.md`, in the same session.

## Procedure

1. Identify the user problem and the expected outcome.
2. Extract the explicit requirements.
3. Identify implicit assumptions.
4. Define observable acceptance criteria.
5. Identify business invariants.
6. Identify failure scenarios and edge cases.
7. Identify the security, concurrency, performance and data integrity constraints that apply.

Ask only about ambiguities that materially change behavior, scope or architecture.

## Limits

- Do not write code.
- Do not choose an implementation or propose a technical solution yet.

## Stop if

- There is no feature request.
- The answer is complete: wait for the approval of the requirements.
