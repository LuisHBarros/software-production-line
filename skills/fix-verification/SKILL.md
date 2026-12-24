---
name: fix-verification
description: Verify independently that reported defects are really fixed, with evidence for each one. Use it after fixes for review findings or bug reports, before a merge or before a defect is closed, or if somebody asks whether a fix holds. It reports and does not correct anything.
---

# Fix verification

Passing tests, ticked boxes and commit messages do not prove that a defect is gone. Look for
the evidence yourself, preferably in a session that did not write the fix. Change nothing.

## For each defect

1. **Confirm the original failure.** Read the report and the code at the revision where it was
   found, and confirm the failure scenario there.
2. **Inspect the correction.** Find the commits that belong to it and read them completely.
3. **Verify the root cause.** The correction must remove the cause, not only the symptom that
   was reported. Try the same cause with another input and through other callers.
4. **Evaluate the regression test.** It must fail without the correction and for the reported
   reason. See that on the commit that has the test but not the fix, in a temporary worktree
   outside the project, so that the checkout stays as it is. Remove the worktree afterwards.
5. **Identify unintended changes** of behavior in the same commits, for example in contracts,
   error cases or other callers.
6. **Check for new defects** that the correction introduces.
7. **Verify the acceptance criteria** of the defect and those of the requirement it affects.

Say for each piece of evidence if you ran a check, with its result, or only inspected the code.

## Classification

| Status | When |
| --- | --- |
| `RESOLVED` | The root cause is gone and the evidence shows it |
| `PARTIALLY_RESOLVED` | The reported case works, but the cause remains elsewhere or a criterion is not met |
| `UNRESOLVED` | The failure still occurs, or there is no correction |
| `INVALID` | The reported problem never was a defect. Show why |
| `BLOCKED` | It cannot be verified. Name what is missing |

Every classification needs concrete evidence: a file and line, a test, or a command with its
result. If in doubt between two, take the one that claims less.

## Recommendation

- `APPROVE`: every defect is `RESOLVED` or `INVALID`, and the fixes introduced no defect that
  has to be corrected.
- `REQUEST_CHANGES`: anything else. Name what is still open.

Without another format, use [the verification template](../../templates/VERIFICATION.md).
