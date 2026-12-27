# Production line

These rules hold for every stage, and for a skill while a stage uses it. The text of a stage
adds only what is specific to it.

## Rules

- Do only the stage that you were asked for, then stop.
- Read only what the stage needs.
- Stop if a required input is missing, ambiguous or not approved. Say what is missing and how
  to go on.
- Where a stage waits for approval, stop. Do not decide for the person.
- Follow the conventions of the project. If instructions contradict each other, report it and
  do not choose one silently.
- Do not extend the scope silently. Report other problems that you find, and leave them alone.
- Never invent a result. For each one, say if you ran the check, only read the code, or took it
  from CI.
- Record decisions in the file they belong to, not only in your answer.

## Paths

A Markdown link points to a file of this framework, relative to the file that has the link. A
path in `code` is relative to the root of the project you work on. `REQUIREMENTS.md`, `PLAN.md`,
`TASKS.md`, `REVIEW.md` and `VERIFICATION.md` are in the feature directory.

## The project

`PROJECT.md` describes the project: its settings, commands, conventions and boundaries. It is
in `$PRODUCTION_LINE_DIR` if that is set, else in `.production-line/`, else in `docs/`. Read
the parts that the stage needs, and the instructions of the project that it lists under Agent
instructions. If there is no `PROJECT.md`, stop: the skill project-discovery writes it.

## Files and statuses

State passes from one session to the next only through files and commits. Each feature has a
directory under `Features`, a setting in `PROJECT.md`. All features share the `LEARNINGS.md`
in the setting `Learnings`. Write only the files that a stage has under Outputs, and keep the
IDs in them: `AC-01`, `T01`, `FIX-001`, `R-001`, `L-001`. Never use an ID again for something
else.

| File | You write | Only a person writes |
| --- | --- | --- |
| `PROJECT.md` | `PROPOSED` | `APPROVED` |
| `REQUIREMENTS.md`, `PLAN.md` | `PROPOSED` | `APPROVED`, `REJECTED` |
| `REVIEW.md`, each finding | `PENDING` | `APPROVED`, `REJECTED`, `DEFERRED` |
| `LEARNINGS.md`, each learning | `PROPOSED`, and `ENFORCED` in stage 9 | `APPROVED`, `REJECTED`, `DEFERRED` |

- Before you work from them, `PROJECT.md` must be `APPROVED`, and from stage 2 on `PLAN.md` too.
  Only a component that was reviewed by itself has no plan. Stage 8 needs none for it.
- A feature can have a `REQUIREMENTS.md`. Then it must be `APPROVED` before stage 1.
- After `REJECTED`, the requirements go back to stage 0 and a plan to stage 1.
- `TASKS.md` has no status. The person approves its tasks with the plan, and fix tasks by
  committing them. What is not committed is not approved.
- Never overwrite the decision of a person. Only stage 0 changes a `REQUIREMENTS.md`, only stage 1
  a `PLAN.md` and only project-discovery a `PROJECT.md` that a person decided on, and sets its
  status back to `PROPOSED`. Any other stage stops and reports what has to change.

## Changing code and tests

This is for stages 2, 3, 6 and 9.

- Keep the change to what the task needs, without unrelated refactoring.
- Preserve existing public contracts and unrelated behavior.
- Do not add a dependency that the approved plan, task or learning does not name.
- Do not weaken, remove, skip or bypass a test or a quality gate.
- Do not change a file under `Gate paths` in `PROJECT.md`, unless `May change` in the approved
  task names it. Stage 9 may add the prevention that was approved.
- Do not suppress an error, a warning or a tool to make a check pass.
- A check that cannot run has failed. Say what it needs.
- In `TASKS.md` change only the box of your task, from `- [ ]` to `- [x]`, and only after all
  required checks pass.

## Commits

- Commit in stages 2, 3, 6 and 9 only. In the others, leave the files for the person, who
  commits them with the decision.
- Follow the Git conventions in `PROJECT.md`. Commit every file that the task needs and nothing
  else, and leave no uncommitted or new files behind.
- Stay on the current branch. Never push, merge, rewrite history, or change the Git
  configuration or hooks.
- If a hook refuses a commit, stop and report it. Never skip the hook.
- In stages 2, 3 and 6 the last paragraph of every commit message is the trailer that the stage
  names. `<feature>` in it is the last part of the feature directory. The next run of the loop
  uses it to go on after an interruption.

## Stages

0. Requirements
1. Plan
2. Test
3. Build
4. Review
5. Fix planning
6. Fix execution
7. Verification
8. Learn
9. Apply learnings
