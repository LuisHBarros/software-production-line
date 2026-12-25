# Verification — split-ralph

- Reviewed commit: 7c5010ea08b87df07b1dd09421166922de66ebb1
- Verified commit: 98e7e296575584647b854f35962904425ba8acdc
- Executed on the verified commit: every part of `.production-line/check.sh`, side by side instead of
  through the script: `bash -n` and ShellCheck on all scripts, and `tests/run.sh`. Each exit code 0.
  Probes of the checker on small made-up chains. `scripts/artifacts.sh docs/split-ralph`, exit code 0
  before this file was rewritten.
- Executed at `85a195c`, which differs only in `PLAN.md` and this file: `tests/run.sh loop_files_test.sh`
  in temporary worktrees at `6e8695c` (16 of 17 passed) and `341a269` (17 of 18 passed), the move of R-002
  in one at `7c5010e`, and each declaration of the live loop moved one file up in a copy.
- Inspection only: `end` and its callers for R-003, and the search of the live loop for forms that the
  checker misses.

R-002 is measured against What checks the rule in `PLAN.md`, as `85a195c` and `98e7e29` narrowed it. The
finding itself still asks for every declaration. This session did not write the fixes, but it proposed
the text of `98e7e29`, which the person approved.

## R-002 — The gate accepts a shared variable that is declared too high in the chain

Status: RESOLVED

Evidence:
- Original failure, run at `7c5010e`: with `commits` declared in `verdict.sh`, ShellCheck ends with 0,
  and `session.sh` loaded alone ends with `commits: unbound variable`.
- All 37 declarations below `ralph.sh`, each moved one file up in a copy, are reported with the variable
  and both files. The live loop is accepted.
- The comment in `scripts/ralph.sh` names both checks.
- The probes of the declarations, reads and locals that the plan lists gave the right result, except for
  the cases that it names as not covered. Each of those is missed, as the plan says: `${1:v}`, `${@:v}`,
  `${s:${n}:v}`, `${a[b[0] + v]}`, a name on a later line than its `((`, and `[[ ( v -gt 0 ) ]]`.
- The live loop has none of these reads.

Regression test:
- Yes, for both fixes. At `6e8695c` it fails with `expected: the check check-loop-variables.sh`, and at
  `341a269` with `expected: exit code 1, not 0`. Both pass now.
- The second test stops at its first case. Run one by one against the checker before FIX-003, eight of
  its nine cases give the wrong result. The ninth, a default such as `${s:-v}`, was right before too.

Remaining risks:
- The checker reads text, so a new read in a form that it does not know passes the gate. The plan leaves
  that to the review of a change to the loop.
- The comments in `scripts/ralph.sh` and at the top of the checker do not say that it knows only some
  forms. Only the plan does.
- The checker is not under `Gate paths` in `PROJECT.md`.

## R-003 — `end` does not say that it can read a local variable of its caller

Status: RESOLVED

Evidence:
- Inspection: the comment above `end` in `scripts/loop/end.sh` names `judge_red`, `check_fix` and
  `judge_red_below`. These three, and no other function of the loop, declare a local `tests`
  (verdict.sh:20 and :193, recovery.sh:56), and each calls `read_earlier_test_paths`.
- That function sets `tests` only in its last line, after its own calls of `fail`. So the array is
  empty if the failure came before that, as the comment says.
- `b089288` changes only that comment and the box of FIX-002.

Regression test:
- None, as the finding says.

Remaining risks:
- None.

## New defects

None. Since the review, the changes to `scripts/` are only comments, and those to `tests/` only add
lines.

## Recommendation

APPROVE — R-002 and R-003 are resolved, and the fixes introduced no defect that has to be corrected.

R-001 leads to a learning and has no section. `0a86c62` corrects the line that it names.
