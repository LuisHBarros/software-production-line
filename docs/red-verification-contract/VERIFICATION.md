# Verification — red-verification-contract

- Reviewed commit: e2b6f628a4f6f7537eb857289227c20515eafaaa
- Verified commit: b13bfe5e866373912fa7df4b61e82d71090b188f
- Executed:
  - Reproduced R-001 through R-010 at the reviewed commit and R-011 through R-015 at
    27f86e028ff7a8bffe8ecab1e9f2ce94a9e6f085. Repeated all 15 at the verified commit.
    Below, “review”, “previous” and “current” refer to those three revisions.
  - Ran `scripts/ralph.sh` with the stub adapter in disposable Git projects. Checked
    session logs, reports, evidence, state, branch, index, files and stashes. For R-007
    through R-009 and R-014 through R-015, also ran the fixture reporters directly via
    `scripts/test-report.sh` and compared against passing baselines with `scripts/red.sh`
    (0 accepts, 1 rejects). Used Node v26.15.1. No real agent or CI ran.
  - Ran individual regression functions in external worktrees at their test commits.
    For combined changes used the new tests with the parent helper or reporter, or the
    pre-167277a gate list for FIX-013. Of 69 added or revised cases replayed without
    the correction, 63 failed and six passed. Some failures only show an interface
    change. The distinctions and additional comparisons are below.
  - Ran `.production-line/check.sh`. The sandbox returned no individual Node results
    (14 stack failures). A checkout omitting the restricted guide also broke the link
    to it. With normal process access in the project, syntax, ShellCheck and 601/601
    tests passed, including 32/32 stacks. A temporary Git wrapper checked fixture
    commit identities and excluded the guide from the Markdown source scan. Used a
    temporary Go cache. The guide's contents were outside verification.
  - The gate included evidence placement and output exclusion (AC-08), completed
    T and FIX tasks on all three stacks (AC-09), and refusal before any session
    when the report setting was missing (AC-10).
  - `git diff --check 167277a..b13bfe5` passed. From review, excluding the guide, it
    reported a blank line at EOF in `TASKS.md:766` introduced in 167277a.
  - `../production-line-f6a13a6/scripts/artifacts.sh docs/red-verification-contract` exited 0.
- Inspection only:
  - Read the approved inputs, amendments, earlier verification, fix and test patches,
    callers and documentation. No session transcripts were available to verify the
    warning-text handoff or what the implementing sessions themselves ran.
  - Found no removed or skipped test in the resulting changes. The setup moved into
    `add_to_the_tests` in 65ff04f retains the patch preparation and assertions. The
    Bash helper still counts each nonzero exit. Changes to earlier expectations in
    FIX-012, FIX-014 and FIX-017 are assessed under R-005, R-009 and R-001.

## R-001 — An unchanged, unrelated test can supply the only failure

Status: RESOLVED

Evidence:
- Ran stage 2 changing only `tests/.keep` under tests and breaking `src/old one`.
  Review built and finished. Current stopped in stage 2. Both full reports failed
  `tests/old one`, but the saved report with only test changes passed it. Changing
  the test itself failed in all three runs after baseline and reached `DONE`.
- Ran the changed-test FIX case, deletion and rename cases, and the no-path cases.
  A new inline ID qualified without test paths. An old failure alone did not.
  SIGINT and a two-second timeout during the extra report each stopped on the
  original branch tip with no staged changes and the ignored file intact.

Regression test:
- FIX-017, c9ec500 and 5eda6e1 before b13bfe5. All three unrelated-failure cases
  reached stage 3. The dirty-report case missed the extra run. The changed-test
  case lacked the fourth report. The changed FIX, deleted test data, new failing
  ID and inline positive controls already passed. All passed on current.
- Ran both older expectations against the new implementation. Both failed for the
  intended rule 2 change. In `red_test.sh` the old passing verdict now supplies the
  fourth file. Negative and malformed fourth-file tests hit usage on the old CLI,
  so the loop reproductions establish the behavioral change. In `loop_checks_test.sh`
  the former source-only success became a rejection with no build, and a separate
  inline test retains the success case. Removing the repair from the negative case
  does not hide a build because the test checks stage and sessions. Both changes
  follow amendment A. The latter file was outside FIX-017's affected-file list.

Remaining risks:
- The amended rule attributes failure to changes under the declared test paths.
  It cannot judge assertion quality. See the mixed fourth-report result below.

## R-002 — A killed stage 2 can use a commit without a trailer on only the first resume

Status: PARTIALLY_RESOLVED

Evidence:
- Ran a tagged `useless_test`, untagged `write_test` and kill. At review the first
  resume built and exited 3 in the stub. The second said the checks passed without
  implementation. Current rejected the same commit (`1bc2a35`) twice with identical
  final lines. Only `T01 test` ran.
- Ran the alternate project-file case in new defect 1. After the initial refusal,
  the next run dropped the untagged test and built with both commits still present.

Regression test:
- All three FIX-001 cases failed at 1317067 and passed on current. Also ran the
  personal-note, accepted-red and no-path controls. The three FIX-010 cases failed
  at e74f3e8 and passed on current.

Remaining risks:
- AC-06 and AC-07 still depend on which settings file the resume selects.

## R-003 — A later exemption clears a rejected fix

Status: PARTIALLY_RESOLVED

Evidence:
- Ran `extra_fix` with FIX-001 and T02. After the rejection, separately committed
  `Test paths: none` and `Regression test: none — covered elsewhere`. At review both
  ran T02. Current repeated the same `tests/extra` rejection in both projects.
- With a pre-existing fallback project file, moving the active settings over it
  cleared the rejection and completed T02. The active test paths were `tests/` both
  before and after the move. New defect 1 also affects FIX recovery.

Regression test:
- All four FIX-002 cases failed at 604c4cb and passed on current. They cover the
  exemptions, an unreadable historical file, restart and a previously exempt task.
  The moved-file test starts with no file at the destination. It misses stale settings
  already there. The FIX-010 split-session case also passed on current.

Remaining risks:
- AC-05 through AC-07 remain open for this settings change. Reverting all the
  commits can also fail to release the task, as shown in new defect 2.

## R-004 — A dirty historical checkout records the test commit as the end of a fix

Status: RESOLVED

Evidence:
- Appended `report-edit` to `TASKS.md` on the test commit of `extra_fix`. Review
  stayed detached, recorded the test SHA and empty branch, then ran T02 after
  saving the edit, restoring the checkout and committing a note.
- Current returned clean to `feature/x`, recorded the fix tip `21bbaf1` and branch,
  and preserved the exact line in the named stash. With the reporter restored
  and a note committed, the next run rejected `tests/extra`. No T02 ran.

Regression test:
- The three FIX-003 cases failed at e01f5e4 on checkout cleanliness or the stored
  tip. All four FIX-009 cases failed at 4b14fc9 on preservation or warnings.
  All seven passed unchanged on current, including the check and blocking-file
  variants. Also ran the FIX-011 and FIX-015 cases under R-012 and R-013.

Remaining risks:
- Reports still run in the checkout. A collision can require manual recovery.
  The tested collisions retained the files and correct session end.

## R-005 — A symlink leaves the actual report script writable by the session

Status: PARTIALLY_RESOLVED

Evidence:
- Ran a linked reporter with a fabricated failure, a `tests/.keep` edit and a
  separate lint failure. Review built. Current refused the target edit before a
  verdict. Relative and absolute paths leaving and re-entering the project and a
  target ending in a newline all built on previous and stopped on current.
- Ran with `PATH` starting with project directories `bin` then `real`. Initially
  `real/reportcmd` linked to the tracked reporter. Stage 2 added executable
  `bin/reportcmd` supplying a fake failed ID. Current saved it twice and finished.
  In a separate build, adding `bin/checkcmd` that returned 0 allowed `DONE` with
  no implementation. Running the original check still failed. Previous also
  accepted these substitutions. A system command and an external target worked.

Regression test:
- FIX-004's four cases failed at ca7f1e6 and passed on current. For FIX-012, 11
  of 12 failed at both 8f05017 and 7ec3b14. The permission control passed before
  protection existed. All 12 passed at 2115534 and on current.
- 2c31786 fully reverted 8f05017. The replacement 7ec3b14 drops a final newline
  from the expected diagnostic. Ran the original expectations against 2115534.
  Only the two newline cases failed, despite both sessions stopping on the right
  edit. Shell command substitution removes trailing newlines. The revised assertion
  is weaker on exact filename display but justified for detecting the stop. The
  reproductions changed only the newline target while the file without the
  newline also existed.

Remaining risks:
- Inspected `scripts/ralph.sh:902-915` and `scripts/lib.sh:45-62`. Gate paths are
  collected at startup. The command lookup runs again after the session. Adding a
  higher-priority command leaves every original protected path untouched.

## R-006 — The repository's own result writer is outside its gate paths

Status: RESOLVED

Evidence:
- Copied the repository's helper, runner, reporter and gate list into a stub
  project with one passing test. At review both reports printed `1 of 1 passed`,
  saved the injected failure and allowed a build after an independent lint failure.
  Current ran only the clean baseline, then stopped at `changed protected files:
  tests/helpers.sh`. Inspected the approved gate list in 167277a.

Regression test:
- Ran b461e67 with the previous gate list. It accepted red and reached stage 3,
  where the check failed. With the approved list it passed on current. The committed
  case also writes T01, so the separate one-test reproduction isolates the fake row.

Remaining risks:
- Amendment B explicitly leaves test files able to write rows in the same shell.
  Protecting the shared writer addresses the approved finding.

## R-007 — A missing executable counts as a failing Bash test

Status: RESOLVED

Evidence:
- Ran a missing command and a non-executable file separately. Review reported
  `failed` and accepted each. Current reported `error` and rejected both. A false
  assertion remained `failed` and qualified alone.

Regression test:
- Ran 1e980b6 with its parent helper. Both commands were misclassified in
  `test_a_test_without_its_command_is_an_error`. Current passed, including the
  combined failure count, runner exit and both named errors.

Remaining risks:
- Inspected `tests/helpers.sh:43-54`. This relies on 126 or 127 reaching the runner.

## R-008 — Python setup errors count as failures of unexecuted tests

Status: PARTIALLY_RESOLVED

Evidence:
- Ran a missing file in `setUp` and a failing setup `subTest`. Neither body ran.
  Review accepted both. Previous rejected only the direct error. Current rejected
  both as `error`, including a separate asynchronous setup probe.
- In `setUp`, registered `self.addCleanup(self.fail, "cleanup")` then
  `self.addCleanup(self.skipTest, "skip")`, then failed a setup subtest. Cleanup
  skipped first and failed next. The body marker was absent. Previous and current
  emitted `failed` and accepted red. A direct setup assertion gave the same result.

Regression test:
- With the parent Python reporter, the added cases in 65ff04f and d5cc75c each
  reached stage 3. Both passed on current, covering ordinary failed cleanups, body,
  teardown and subtest exceptions. Neither exercises the intervening skip.

Remaining risks:
- Inspected `tests/fixtures/python/project/scripts/report_tests.py:17-51`.
  `addSkip` overwrites the setup error. The next cleanup failure sees no saved
  error. This pre-existing AC-02 gap remains.

## R-009 — A failing TypeScript suite hides passing and skipped tests

Status: PARTIALLY_RESOLVED

Evidence:
- Ran a suite with a pass, skip and failure. Review emitted only the failed suite
  and accepted red. Current reported all three children and rejected both the
  pass and skip by ID. A throwing `beforeEach` was accepted on previous. Current
  reported `error` with no body marker. A throwing `afterEach` left the body marker
  and a `failed` row.
- Named a passing child `test/more.test.ts` in that file, beside failing `bad`.
  `node --test 'test/*.test.ts'` showed the pass and its body wrote a marker.
  The reporter dropped it and `red.sh` accepted on all three revisions. Separately,
  a 20 ms test timeout produced Node's `testTimeoutFailure`, a `failed` row and
  acceptance on all three revisions.

Regression test:
- Ran 27f86e0 with its parent reporter. Three of four cases failed. The skipped
  suite already gave one skipped row and was rejected. That case preserves behavior.
- Ran the four old cases against 81b7089's reporter. Three failed solely on changed
  nested IDs. The top-level skip still passed. The updates in `stacks_test.sh`
  preserve the outcomes, ancestry and no-build checks. Fixed-string matching
  correctly treats JSON brackets literally. All passed on current.
- Of FIX-014's five added cases, all failed with the parent reporter and passed
  at 81b7089 and on current. The nested skipped suite had already been reported
  and rejected. Its failure concerned only the ID. The hook case actually built.

Remaining risks:
- Inspected the TypeScript fixture's `.production-line/test-report.mjs:25-37`.
  Name equality with a file path discards real results. Runner timeouts fall
  through to ordinary failures. Both leave AC-02 or AC-04 unmet.

## R-010 — Trimming exception IDs can authorize a different test

Status: RESOLVED

Evidence:
- Ran both leading and trailing two-space approvals, each with the trimmed and
  exact passing ID plus another failure. Review built only for the trimmed IDs.
  Current rejected both trimmed IDs and finished for both exact ones. Empty,
  plain and padded `none` fields emitted zero bytes from `red_exceptions`.

Regression test:
- All three cases at cca7325 built for the wrong ID. Current passed the leading,
  trailing and inline cases. Inspected `scripts/lib.sh:153-167` for separator removal.

Remaining risks:
- None found for the approved syntax.

## R-011 — A later Test paths edit hides a rejected commit of a killed stage 2

Status: PARTIALLY_RESOLVED

Evidence:
- Killed after a tagged failing T01 and untagged passing extra test. Previous
  rejected, then built after narrowing test paths to `tests/T01`. Current rejected
  twice with the same final line naming `a2803db` and `tests/extra`. No build ran.
- Repeated with a change of settings location and unchanged active paths. Current
  built after the rejection. Also reproduced refusal to restart after reverting
  both commits and moving the project file. See new defects 1 and 2.

Regression test:
- All three e74f3e8 cases failed before 890ebd7. The killed task built, the
  source-only task reached stage 3 after switching to `none`, and the split FIX
  reached T02. All three passed on current, including restart after ordinary revert.

Remaining risks:
- Historical values are read from the current location. FIX-010's requirement
  that today's paths count after a full revert also fails for a moved file.

## R-012 — The way back to the branch replaces an ignored file

Status: RESOLVED

Evidence:
- Ignored `src/FIX-001` locally, force-added it in the fix, then wrote `private`
  there and edited `TASKS.md` in the historical report. Confirmed the ignore rule
  with `git check-ignore`. Previous returned with `FIX-001 1`. Current stashed the
  tracked edit, warned, stayed detached and retained `private` and the fix tip.
  After moving the blocker, switching back and adding a note, it rejected the fix.
- An ignored collision entering FIX-017's tests-only commit also stopped the
  switch and kept the private file on the branch.

Regression test:
- All five 266c696 cases failed before c22814b and passed on current, including
  both directions, a clean report and both file/directory collisions. Inspected
  the shared switch command in `scripts/ralph.sh:542-557`.

Remaining risks:
- A blocked return still requires moving the file before switching back.

## R-013 — The stash takes an untracked file that has the path of a tracked one

Status: RESOLVED

Evidence:
- Ran `git rm -q gates.conf` and recreated it with `private` in the historical
  report. Git showed a staged deletion and untracked replacement. Previous
  restored `one` and put `private` in the stash. Current preserved the replacement
  and index, made no stash, printed both warnings and retained the fix tip and
  branch in state. Repeated with `git mv` and a replacement, with the same result.

Regression test:
- Both 278b9b9 cases lost the working copy of the new content. Current passed
  both removal and `--cached` cases plus the unchanged FIX-003 and FIX-009 cases.
  Inspected the deletion check with rename detection off in `scripts/ralph.sh:579-600`.

Remaining risks:
- None found for the tested replacements.

## R-014 — Different TypeScript tests get the same ID

Status: PARTIALLY_RESOLVED

Evidence:
- Ran the two combinations `a b` / `c` and `a` / `b c` with top-level `a b c`.
  Previous emitted three identical IDs. Current emitted two distinct JSON lists
  and the original top-level ID. Replacing the top-level pass with the second
  nested pass alongside a failure was accepted on previous. Current named both
  the missing test and the new pass.
- Repeated across two legal file names. Current merged the IDs and accepted the
  replacement. See new defect 3.

Regression test:
- With the pre-81b7089 reporter the combination case hit a duplicate ID and the
  replacement reached `DONE`. Both tests passed on current. Both use one file
  for the names that could collide.

Remaining risks:
- The list separates names inside a file. The file/name boundary remains
  ambiguous, so AC-04 still fails across files.

## R-015 — A suite that registers a test of another file leaves no report

Status: RESOLVED

Evidence:
- Ran `describe('outer', register)` with a failing `inner` declared in
  `test/util.ts`. Previous wrote no report. Catching the reporter import showed a
  TypeError setting `reported` at line 41. Current emitted a failed
  `test/more.test.ts::["outer","inner"]` and accepted the valid red.
- Registered the same helper in two running files. Current emitted two distinct
  failed rows, one per running file. Inspected per-file ancestry at
  `test-report.mjs:15-23,39-59`.

Regression test:
- The helper case in 81b7089 wrote no report with its parent reporter. It passed
  at 81b7089 and on current, identifying both the nested and top-level helper
  passes under the executing file and stopping before build.

Remaining risks:
- A top-level helper's ID now uses the running file, as specified by FIX-014.

## New defects

1. **Historical settings can come from an inactive file and clear a rejection.**
   Executed with active `.production-line/PROJECT.md` declaring `tests/` and a
   tracked fallback `docs/PROJECT.md` declaring `tests/T01`. After the R-011
   rejection, copied the active file over the fallback and removed the original
   in one commit. Both active configurations said `tests/`. At e74f3e8 the
   rejection held. At 890ebd7 and current the loop trimmed the untagged commit,
   built and finished. For R-003, used `none` in the inactive file. The same
   relocation preserved rejection at review and 604c4cb but ran T02 by e01f5e4,
   on previous and on current. This variant dates to FIX-002. Inspection shows
   `scripts/ralph.sh:525-533,659-666,864-874` uses today's selected path in the
   earlier tree, even if a different file governed that task.
2. **FIX-010 can prevent restart after a full revert.** Executed the killed
   stage 2 case with no fallback file. Reverted both session commits, then moved
   the settings to `docs/PROJECT.md`. At e74f3e8 the task restarted and finished.
   At 890ebd7 and current it failed reading the historical destination. Reproduced
   on current with an ordinary rejected T and a fully reverted FIX as well. Both
   restarted on previous. Inspected `judge_red_below` at `scripts/ralph.sh:649-675`.
   It requires the historical settings before determining that no commits remain.
3. **FIX-014 introduces a collision between a top-level and a nested test in
   different files.** Executed a passing top-level test named
   `second.test.ts::["a","b"]` in `test/more.test.ts`. Replaced it with passing
   `a` / `b` in `test/more.test.ts second.test.ts` and a separate failure in the
   original file. Previous rejected the removal and new pass. Current produced
   identical results on two runs and `red.sh` returned 0. With both passes present
   together the wrapper rejected a duplicate. Inspected `test-report.mjs:50-54`.
   Both formats yield `test/more.test.ts second.test.ts::["a","b"]`.
4. **FIX-017 ignores errors elsewhere in the extra report.** Executed a stub
   case with two previously passing IDs. In both full reports the changed test
   failed and the other passed. With only test changes the same test failed and
   the other was `error` because a declaration was absent. The evidence saved
   the error, yet stage 3 ran and finished. Inspected `scripts/red.sh:45`. It
   retains only failed IDs from that report. Rule 2 is satisfied for R-001.
   I read rule 4's prohibition of errors as applying to every report used as
   evidence. If the extra report is exempt, the plan does not state that limit.

## Recommendation

REQUEST_CHANGES — Eight findings are resolved. R-002, R-003, R-005, R-008, R-009,
R-011 and R-014 are partial. All 15 original examples now behave as expected, but
the additional cases still allow invalid reds, a bypassed green check and blocked
recovery. Resolve the settings, command lookup and reporter defects and clarify
the fourth-report error rule before approval.
