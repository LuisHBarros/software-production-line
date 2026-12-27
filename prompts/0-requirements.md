Feature request: [description]

# Stage 0 — Requirements

Turn the feature request into requirements that a person can approve.

## Inputs

- The feature request in the first line. If that names a `REQUIREMENTS.md`, the request is there
  under Request.
- The project as it is today, only to understand the request.

## Outputs

- An answer in the chat, not a file: the results of the procedure, and your questions. Stage 1
  writes it into `PLAN.md`, in the same session.
- In direct-write mode, write the results into `REQUIREMENTS.md` in the feature directory instead,
  and nothing else. It has the structure of [the requirements template](../templates/REQUIREMENTS.md)
  and `- Status: PROPOSED`. Each acceptance criterion starts with its ID, like `- AC-01: `. If
  the file is new, copy the request into it. Repeat the questions in your answer.

## Procedure

1. Identify the user problem and the expected outcome.
2. Extract the explicit requirements.
3. Identify implicit assumptions.
4. Define observable acceptance criteria.
5. Identify business invariants.
6. Identify failure scenarios and edge cases.
7. Identify the security, concurrency, performance and data integrity constraints that apply.
8. In direct-write mode, run [the artifact check](../scripts/artifacts.sh) with the feature
   directory, and correct what it reports about `REQUIREMENTS.md`.

A `REQUIREMENTS.md` that was sent back or is `REJECTED` has the reason in the message of its last
commit. Correct the results and keep the IDs that still mean the same.

Ask only about ambiguities that materially change behavior, scope or architecture.

## Limits

- Do not write code.
- Do not choose an implementation or propose a technical solution yet.
- Never change the request in `REQUIREMENTS.md`. It has the words of the person.

## Stop if

- There is no feature request.
- In direct-write mode, nothing names the feature directory.
- The answer is complete: wait for the approval of the requirements.
