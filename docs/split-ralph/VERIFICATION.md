# Verification — split-ralph

- Reviewed commit: 7c5010ea08b87df07b1dd09421166922de66ebb1
- Verified commit: 83d9004866c5f32d1c493c83c320ca465d608942
- Executed: `.production-line/check.sh` on the verified commit, exit code 0.
  `scripts/artifacts.sh docs/split-ralph`, exit code 0 before this file was rewritten.
  `tests/run.sh loop_files_test.sh` in a temporary worktree at `341a269`, 17 of 18 passed.
  The move of R-002 in that worktree at `7c5010e`. Probes of the checker on small made-up chains.
- Inspection only: `end` and its callers for R-003. This session also planned and wrote FIX-003,
  so the verification of R-002 is not independent.

## R-002 — The gate accepts a shared variable that is declared too high in the chain

Status: PARTIALLY_RESOLVED

Evidence:
- Original failure, run at `7c5010e`: with `commits` declared in `verdict.sh`, ShellCheck ends
  with 0 and `session.sh` loaded alone ends with `commits: unbound variable`.
- The five forms of the last verification are reported, and its two wrong reports are gone
  (tests/loop_files_test.sh, part of the passing gate). On the code of the fix, each of 37
  declarations moved one file up in a copy was reported, run before the commit of `83d9004`.
- The expected behavior says every declaration. The checker says nothing for these, with the
  variable declared one file above the reader:
  - `if let v` and `while let v`
  - `[[ ( v -gt 0 ) ]]`
  - a bare name on the left of a comparison, on a line of `[[ … ]]` after its first
  - `${s:${n}:v}`
  - a declaration with `export` or `readonly`
- It reports these, which are not defects: the text `"x; let v"` in a string, which FIX-003
  introduced, and `${a[0]:-v}`, which the checker before FIX-003 reports too.
- A search of the loop for `export`, `readonly`, `typeset`, `if let`, `[[ (` and a nested offset
  found only `${way:${#part}}` in `scripts/loop/checks.sh:100`, which has no bare name after the
  inner braces. The wrapped comparison was not searched for.

Regression test:
- Yes. At `341a269` the new test fails with `expected: exit code 1, not 0`, and it passes with
  the fix. It stops at its first case, and it covers none of the forms above.

Remaining risks:
- The checker reads text, so probes can be expected to find further forms. A requirement for
  every declaration may not be reachable this way.
- The checker is not under `Gate paths` in `PROJECT.md`.

## R-003 — `end` does not say that it can read a local variable of its caller

Status: RESOLVED

Evidence:
- Inspection: the comment above `end` in `scripts/loop/end.sh` names `judge_red`, `check_fix` and
  `judge_red_below`. Each declares a local `tests` (verdict.sh:20 and :193, recovery.sh:56) and
  calls `read_earlier_test_paths` (verdict.sh:25 and :194, recovery.sh:79).
- `b089288` changes only that comment and the box of FIX-002.

Regression test:
- None, as the finding says.

Remaining risks:
- None.

## New defects

None in the behavior of the loop: the changes to `scripts/` since the review are comments. The
wrong report of `"x; let v"` is listed under R-002, and the live tree does not trigger it.

## Recommendation

REQUEST_CHANGES — R-002 is only partially resolved. R-003 is resolved.

R-001 leads to a learning and has no section. `0a86c62` corrects the line that it names.
