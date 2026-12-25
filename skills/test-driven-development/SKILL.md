---
name: test-driven-development
description: Write a test that fails for the right reason, then the smallest change that makes it pass, with a commit after each. Use it to implement a task, a new behavior or a bug fix, and also for one half alone, only the tests or only the code for tests that already exist.
---

# Test-driven development

A test that never failed proves nothing. Work in two halves, Red and Green, with a separate
commit after each. If you were asked for one half, do that one and stop.

## Before you start

1. Read the task, its acceptance criteria and the conventions for tests. If the project has a
   `PROJECT.md`, they are in its section Tests, with the environments that the tests need.
2. Inspect the existing tests and the code that they call: patterns, helpers, and how they run.
3. Run all checks of the project before you change anything. Stop if one fails that has nothing
   to do with this task. If the tests of the task are already committed, only they may fail.

## Red

1. Write tests that verify, where it applies to the task:
   - the observable expected behavior and each acceptance criterion
   - failure scenarios
   - business invariants
   - boundary conditions
   - concurrency and security constraints
2. Test behavior, not implementation details. A refactoring that keeps the behavior must not
   break the test.
3. Avoid unnecessary mocks. Use the real code wherever the test can control it.
4. Do not change production code, with one exception. If a test of new behavior cannot compile
   or import without a function or type, add only the declaration that the approved plan names,
   with a body that fails when it is called. It has no behavior, not even a part of it, and you
   mention it in your report. For the regression test of a defect there is no exception,
   because the code already exists.
5. Run the new tests in every environment that the project requires for them. A test that is
   skipped in one environment has not run there.
6. Read each failure. The test must fail because the required behavior is missing or incorrect.
   A compilation or import error, a broken environment, a timeout or an unrelated failure is
   not valid evidence. Neither is a test that passes: find out why.
7. If `PROJECT.md` has a `Test report`, make it now, with the script that the stage links to.
   Every new test must be `failed`, no test may be `error`, and no earlier test may be missing or
   become `skipped`. Correct your tests if they are the reason. If a new test still passes and
   the task does not name it under `Red exceptions`, stop: only a person adds an exception.
8. If you cannot produce a meaningful failing test, stop and explain why.
9. Commit the tests separately.

## Green

1. Run the tests of the task and see them fail, unless you have just done so.
2. Make the smallest change that makes them pass. Follow the existing architecture and
   patterns.
3. Do not change the tests. If one is wrong, stop and explain why.
4. Run the tests of the task again, in every environment that they need, then all checks of
   the project.
5. Read the final diff and take out unintended changes.
6. Commit the implementation separately.
