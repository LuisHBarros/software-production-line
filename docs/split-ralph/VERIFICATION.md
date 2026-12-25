# Verification — split-ralph

- Reviewed commit: 7c5010ea08b87df07b1dd09421166922de66ebb1
- Verified commit: 0a86c620d203f3332772a13629e59bf9ee0ef2f9
- Executed: `.production-line/check.sh` on the verified commit, exit code 0.
  `scripts/artifacts.sh docs/split-ralph`, exit code 0 before this file was written.
  `tests/run.sh loop_files_test.sh` in a temporary worktree at `6e8695c`, 16 of 17 passed.
  The move of R-002 in that worktree at `7c5010e`. Probes of the checker on small made-up chains.
- Inspection only: the diff from `7c5010e` to the verified commit, and `end` for R-003. The
  verifying session also wrote FIX-001, so this is not fully independent for R-002.

## R-002 — The gate accepts a shared variable that is declared too high in the chain

Status: PARTIALLY_RESOLVED

Evidence:
- Original failure, run at `7c5010e`: with `commits` declared in `verdict.sh`, ShellCheck ends
  with 0 and `session.sh` loaded alone ends with `commits: unbound variable`.
- `.production-line/check-loop-variables.sh` reports the moves of `commits` and `ending`
  (tests/loop_files_test.sh, part of the passing gate). Before `0a86c62`, which changes only
  `docs/LEARNINGS.md`, the same session moved each of 37 declarations one file up in a copy,
  and the checker reported all 37.
- The expected behavior says every declaration. Probes show that the checker says nothing for
  these, with the variable declared one file above the reader:
  - `[[ v -gt 0 ]]`, a bare name on the left of an arithmetic comparison
  - `${s:v}`, a bare name as the offset of a scalar
  - `let v+1`
  - the second declaration on a line, as in `w= v=`
  - a declaration without `=`, as in `declare -a v`
- It reports these, which are not defects: a `declare` local in a function, and a `local`
  statement that goes on to a second line. The task asks for no diagnostics for independent locals.
- No current declaration or read of the loop was found to depend on a missed form. This is
  supported by the 37 reported moves, not by an inspection of every line.

Regression test:
- Yes. At `6e8695c` it fails with `expected: the check check-loop-variables.sh`. It passes with
  the fix. It covers none of the forms above.

Remaining risks:
- The checker reads text, so a new way of writing a read or a declaration can pass unnoticed.
- The checker is not under `Gate paths` in `PROJECT.md`.

## R-003 — `end` does not say that it can read a local variable of its caller

Status: UNRESOLVED

Evidence:
- FIX-002 is open in `TASKS.md`, and no commit after `7c5010e` changes `scripts/loop/end.sh`.
  The comment above `end` still says nothing about `tests`.

Regression test:
- None, as the finding says.

Remaining risks:
- As in the finding.

## New defects

None in the behavior of the loop: the only change to `scripts/` is a comment. The wrong reports
of the new checker are listed under R-002.

## Recommendation

REQUEST_CHANGES — R-003 has no fix yet (FIX-002), and R-002 is only partially resolved.

R-001 leads to a learning and has no section. `0a86c62` corrects the line that it names.
