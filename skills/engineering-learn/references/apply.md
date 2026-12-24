# Applying a learning

Implement only learnings that a person has approved. A learning that is already `ENFORCED` needs
nothing: report that and go on with the next one.

Before the first one, read the prevention mechanisms and the instructions of the project, its
quality gates and the configuration of the tools concerned. Then run all checks. Stop if they
fail: afterwards nobody could tell what your change caused.

## For each learning

1. Confirm the original problem and the evidence that the learning cites.
2. Look for an existing rule that covers it. Extend that one, do not duplicate it.
3. Implement the smallest effective prevention. Use the first kind that can catch the mistake:
   a lint rule, a script, a test, a written instruction. Prevention mechanisms in `PROJECT.md`
   says where each kind is, and what to do after a change, for example clear a cache.
4. Verify that it detects a representative example of the original mistake. Add the example, see
   the prevention fail on it, and take it out again unless it is a test case of the rule.
5. Verify that valid implementations still pass. If the rule reports many existing violations,
   report them and propose a migration strategy. Do not suppress them silently.
6. Run all checks of the project.
7. Document the prevention where the project documents its rules. Keep instructions concise.
8. Commit it, separately from every other improvement.
9. Update the learning to what you really implemented: `Prevention`, `Mechanism`,
   `Enforcement commit` with the SHA from step 8, Action, Verification and Effectiveness.
   Commit that too.

Set `ENFORCED` only after you have seen the mechanism catch the mistake in step 4, and write
what you saw under Verification. A written instruction that nothing checks catches nothing by
itself: record it, keep the status as it is and say so in your report.

## Limits

- Do not weaken an existing quality gate.
- Do not add a broad exception, neither to the new rule nor to an old one.
