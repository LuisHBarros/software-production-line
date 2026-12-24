# Verification — project-agnostic

- Reviewed commit: fdc2b6a9fe724cde0fafa144039f3a9ff98d399e
- Verified commit: fe234f64f033a66b18fe4a5d70ca46cf12ebfe94
- Executed: `.production-line/check.sh`, exit code 0, 401 tests; about 100 scenarios of several
  runs each in throwaway repositories. An independent session wrote them and used them on two
  earlier commits, 8a80f0c and c25e750, where it found problems. They were corrected, and the author
  of the corrections ran the scenarios again on the verified commit. No independent session has
  looked at the last correction
- Inspection only: the texts. Not checked: real agents, Bash 4.4, macOS and a loss of power

## R-001 — Starting the loop again hides some failures

Status: RESOLVED

Evidence:
- The four reported cases and the kill give the same failure in every later run, until a person
  commits on top or removes the problem (`tests/loop_resume_test.sh`).
- The same holds after a failed stage 2, a changed or renamed branch, a rebase, a new message, a
  reset of a part, and commits of another feature on top.
- After a session that failed or took too long and left nothing behind, a person can push, rebase,
  reset, and change files or the Git configuration.

Regression test:
- 28 tests fail without the fixes. The others describe what must go on working.

Remaining risks, where a later run can still end in `DONE`:
- A failure names only the first problem. A commit on top accepts all of them.
- The state is lost with `git worktree remove`, or if a session deletes it and the loop is killed.
- If the loop is killed after the session changed the branch, the next run there only warns.
- A person takes the commits to a new branch, for example with `git cherry-pick`.
- A rebase that changes the lines around a change, a new message for a merge or an empty commit, and
  commits of another feature without a trailer count as the work of a person.

After a kill the loop is too strict instead: commits of a person, and their changes to files or the
Git configuration, count as the work of the session until the next run has looked at it.

## New defects

None known. `list` sometimes stopped the loop with "git … failed", because Bash did not find the
process to wait for. This is older than the fixes, and corrected with them.

## Recommendation

APPROVE — R-001 is corrected. AC-03, AC-07 and AC-17 still need a person with real sessions.
