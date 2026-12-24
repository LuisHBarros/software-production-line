---
name: systematic-debugging
description: Find the root cause of a defect before changing code. Reproduce it, isolate it, prove the cause, define the smallest fix and show the evidence. Use it for a bug report, a failing or flaky test, a review finding, an error in production, or a fix that did not hold, also when only the diagnosis or a plan for the fix is wanted.
---

# Systematic debugging

Do not change code to see if it helps. Find the cause first, then correct that. If you were
asked only for a diagnosis or a plan, stop after step 4 and leave the code as it is.

## 1. Reproduce

- Write down the expected result, the actual result, the input and the revision.
- Confirm that the defect exists in the current code, with the smallest command or test that
  shows it. If you cannot run it, trace the path through the code and say that you only read it.
- If it fails only sometimes, repeat it and count. Look for what differs between the runs:
  time, order, concurrency, shared state, environment.
- If the defect does not occur, say so and stop. Do not fix what you have not confirmed.

## 2. Isolate

- Make the input and the path shorter until every remaining part is needed for the failure.
- Compare with a similar case that works. If this one worked before, read the history of the
  code.
- Change one thing at a time, and take out every probe afterwards.

## 3. Root cause

- State the cause in one sentence, with the file and line and the condition that triggers it.
  The place where the error appears is often not the place where it starts.
- Prove it: derive from the cause a result that you have not seen yet, and check it. If it does
  not hold, go back to step 2 instead of adding a second fix on top.
- The cause must explain every symptom. What it does not explain is another defect.
- Identify the affected components, the callers and the dependencies, and other places with the
  same cause.

## 4. Smallest fix

- Define the smallest safe correction at the cause. A retry, a delay, a swallowed error or a
  special case for one input hides the symptom.
- Go through the callers and the data that the correction touches, and name potential side
  effects.
- Define a regression test that shows the defect before the fix and would catch it if it came
  back. If a test is inappropriate, explain why and name another way to verify the fix.
- If the cause is in the architecture or the requirements, stop and report that. Do not work
  around it.

## 5. Evidence

- The regression test failed before the fix for the expected reason, and passes after it.
- The failure of step 1 no longer occurs.
- All checks of the project pass.
- Report the cause, what you ran and what you only read, and what remains uncertain.
