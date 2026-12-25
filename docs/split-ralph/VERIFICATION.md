# Verification — split-ralph

- Reviewed commit: 7c5010ea08b87df07b1dd09421166922de66ebb1
- Verified commit: 85a195cf7f2056df67963e636e52571bbe1ee8e9
- Executed: every part of `.production-line/check.sh` on the verified commit, side by side instead of
  through the script: `bash -n` and ShellCheck on all 54 scripts, and `tests/run.sh`. Each exit code 0.
  `tests/run.sh loop_files_test.sh` in temporary worktrees at `6e8695c` (16 of 17 passed) and `341a269`
  (17 of 18 passed). The move of R-002 in one at `7c5010e`. In copies, each declaration of the live loop
  moved one file up. Probes of the checker on small made-up chains.
- Inspection only: `end` and its callers for R-003, and the search of the live loop for forms that the
  checker misses.

R-002 is measured against `PLAN.md` as `85a195c` changed it, after the last verification. The plan now
lists the forms that the checker covers. The finding itself still asks for every declaration.

## R-002 — The gate accepts a shared variable that is declared too high in the chain

Status: PARTIALLY_RESOLVED

Evidence:
- Original failure, run at `7c5010e`: with `commits` declared in `verdict.sh`, ShellCheck ends with 0,
  and `session.sh` loaded alone ends with `commits: unbound variable`.
- The reported case is fixed. All 37 declarations below `ralph.sh`, each moved one file up in a copy,
  are reported with the variable and both files. The live loop is accepted.
- The comment in `scripts/ralph.sh` names both checks.
- What stays open: the checker says nothing for these reads of `v`, though the list under "What checks
  the rule" in `PLAN.md` includes them as written:
  - the offset and length of a slice: `${1:v}`, `${@:v}`, `${s:${n}:v}`, `${a[@]:${n}:v}`
  - bare names in `(( ))`: one on a later line than the `((`
  - beside `-gt` and the like, on the line of the `[[`: `[[ ( v -gt 0 ) ]]`
- The live loop has none of these reads. Its slices of `$@` and with inner braces use no bare name.
- The other forms of the list were reported in the probes. Forms that the plan leaves out behave as it
  says: `if let v`, `export v`, `readonly v=1` and a comparison on a later line are missed, and
  `"x; let v"` and `${a[0]:-v}` are reported wrongly.

Regression test:
- Yes, for both fixes. At `6e8695c` it fails with `expected: the check check-loop-variables.sh`, and at
  `341a269` with `expected: exit code 1, not 0`. Both pass now.
- The second test stops at its first case. Run one by one against the checker before FIX-003, eight of
  its nine cases give the wrong result. The ninth, a default such as `${s:-v}`, was right before too.
- No case covers the open forms above.

Remaining risks:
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

REQUEST_CHANGES — R-002 is only partially resolved: the checker does not cover all that `PLAN.md` says
it covers. Either the list in `PLAN.md` leaves out the open forms, which a person decides, or a fix task
adds them. R-003 is resolved.

R-001 leads to a learning and has no section. `0a86c62` corrects the line that it names.
