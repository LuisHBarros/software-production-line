Feature directory: [FEATURE_DIR]

# Stage 6 — Fix execution

Implement only the approved fix task [TASK_ID].

## Inputs

- The task in `TASKS.md`, its finding in `REVIEW.md`, and `PLAN.md`.
- The affected code, its callers and dependencies.
- Tests in `PROJECT.md`: the conventions, and the environments that the tests need.
- [The check](../scripts/check.sh), which runs all quality gates.
- [The test report](../scripts/test-report.sh), which prints the result of each test. The loop
  judges the red of the regression test by it.

## Outputs

- First, a commit with the regression test only. Its trailer is
  `Production-Line: <feature>/[TASK_ID] test`.
- Then a separate commit with the fix and the ticked box in `TASKS.md`, and without changes to
  tests. Its trailer is `Production-Line: <feature>/[TASK_ID] fix`.
- If the task says `Regression test: none — <reason>`, only the commit with the fix.

## Procedure

1. Use [systematic-debugging](../skills/systematic-debugging/SKILL.md) to confirm that the
   defect exists and to understand its root cause.
2. Use [test-driven-development](../skills/test-driven-development/SKILL.md): Before you start,
   then Red for the regression test. There are two exceptions:
   - An earlier session was interrupted: the box is open, and since it was last opened there is a
     commit with the trailer of the regression test that was not reverted. Skip Red. Confirm
     that the test fails for the expected reason, unless a `fix` commit after it already has a
     part of the fix. Go on from there.
   - The task has no regression test. Skip Red, and step 1 of Green.
3. Use Green of the same skill for the smallest safe correction.
4. Finish with the evidence that systematic-debugging asks for. If the task has no regression
   test, do the other verification that it names.

## Limits

- Do not fix other findings.
- Do not change a test after the commit with the regression test.

## Stop if

- The finding of the task is not `APPROVED`.
- The skills tell you to stop: a check fails that has nothing to do with this task, or the
  defect does not occur.
- The task asks for a regression test, but it is inappropriate or cannot fail before the fix.
  Explain why and propose another way to verify the fix.
- A new test passes before the fix, and `Red exceptions` of the task does not name it. Only the
  person can add it there.
- The fix requires architectural changes, conflicts with `PLAN.md` or reveals a larger problem.

## Report

- Finding ID and root cause.
- Changes made.
- Results of the regression test, before and after the fix.
- Results of the quality gates.
- Remaining risks.
