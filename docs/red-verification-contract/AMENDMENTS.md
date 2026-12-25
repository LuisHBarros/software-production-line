# Proposed amendments — red-verification-contract

The person accepted A and B. A is written into `PLAN.md`. B is for the person to apply.

## A. `PLAN.md`: rule 2 of the verdict (R-001)

Today:

> 2. At least one test that is new, or that passed before, is `failed`.

Proposed:

> 2. At least one test is `failed` that is new, or that passed before and also fails on the commit
>    before the task with only the task's changes under `Test paths` applied. With `Test paths: none`
>    only a new test counts.

With it:

- AC-01 and AC-03 stay as they are.
- The loop builds that commit from the two commits it already compares, without a branch, and runs
  one more report only if no new test failed.
- A changed existing test still counts, because it fails with the test changes alone.
- An unchanged test that the commit breaks in the code does not count.
- Limit: a changed existing test that needs a new declaration is an `error` with the test changes
  alone. Such a task needs a new test too.
- `Test paths: none` becomes stricter: a changed test alone no longer makes red valid.

Alternatives: require a new test (simpler, but refuses every task that only changes a test), or a
file for each test in the report (every project changes its report script, and a comment in the
file of an unchanged test is enough to pass).

## B. `PROJECT.md`: gate paths (R-006)

Today:

    - Gate paths: .production-line/check.sh, .shellcheckrc, tests/run.sh

Proposed:

    - Gate paths: .production-line/check.sh, .shellcheckrc, tests/run.sh, tests/report.sh, tests/helpers.sh

`tests/report.sh` is a gate already through `Test report`. Listing it only makes that visible.
Later tasks that change `tests/helpers.sh` have to name it under `May change`.

Limit: this protects the helper, not the results. A test file runs in the same shell and can redefine
`run_tests` or write rows itself. That was reproduced with the helper gated. No gate path closes it
while sessions write the test files. The review of the tests has to catch it.
