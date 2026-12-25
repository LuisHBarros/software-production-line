# Verification — red-verification-contract

- Reviewed commit: e2b6f628a4f6f7537eb857289227c20515eafaaa
- Verified commit: 27f86e028ff7a8bffe8ecab1e9f2ce94a9e6f085
- Executed:
  - Replayed all ten review scenarios at both revisions in disposable repositories.
    Used the loop with the stub adapter for R-001 through R-006 and R-010. For R-007
    through R-009 ran the real fixture reporters via `scripts/test-report.sh` and compared
    their output to passing baselines with `scripts/red.sh` (0 accepts, 1 rejects).
    The additional probes and their results appear below.
  - Ran the added tests from the six test commits, then on HEAD. For the three single-commit
    fixes, restored just the corrected file from the parent in a disposable checkout of
    the fix. Of 27 added tests, 26 failed without their fixes. The skipped-suite test
    passed both ways. All 27 passed on HEAD.
  - Ran `.production-line/check.sh` on HEAD. The sandbox run failed nine TypeScript cases
    because Node returned no individual results. With normal process access, syntax checks,
    ShellCheck and 561/561 tests passed, including 26/26 stack cases. Used a temporary
    Go cache and a Git wrapper to check fixture commit identities and exclude the prohibited
    guide from the Markdown link scan. No real agent ran.
  - `git diff --check e2b6f62..HEAD` passed with the guide excluded.
  - `../production-line-f6a13a6/scripts/artifacts.sh docs/red-verification-contract`
    exited 0.
- Inspection only:
  - Compared the approved plan, review, tasks, fix and test patches, documentation and
    callers. No removed, skipped or weakened existing tests found in the range.
    The five deleted setup lines in `tests/stacks_test.sh` moved to `add_to_the_tests`.
    The original assertions remain. The helper's 126/127 change retains the failure
    count and exit behavior. The only new test that passed before its fix is explained
    under R-009.
  - No session transcript was available to verify the FIX-003 warning-text handoff.

## R-001 — An unchanged, unrelated test can supply the only failure

Status: UNRESOLVED

Evidence:
- On both revisions, stage 2 touched only `tests/.keep` under tests and broke
  `src/old one`. Both reports showed only `tests/old one` failing. Stage 3 restored
  the source, ticked T01 and reached `DONE`. Changing the actual test instead also
  reached `DONE` with the same result rows.
- Inspection of `scripts/ralph.sh:424-431` and `scripts/red.sh:56-57` shows separate
  checks for a touched path and a failing ID. Neither links the ID to that path.

Regression test:
- No fix task or committed negative test. The review's no-build assertion fails on both
  revisions. The positive control passes.

Remaining risks:
- AC-01 and AC-03 remain unmet. Plan rule 2 still allows any previously passing ID.

## R-002 — A killed stage 2 can use a commit without a trailer on only the first resume

Status: PARTIALLY_RESOLVED

Evidence:
- Killed the loop after a tagged `useless_test` and untagged `write_test`. At review,
  the first resume started the build, which exited 3. The next said the checks passed
  without implementation. On HEAD both resumes named the same offending commit
  (`0a14c6a` in the fixture), exited 1 and recorded only `T01 test`.
- A note alone preserved rejection of an untagged test. The existing personal-commit
  cases in `loop_resume_test.sh` and `loop_red_test.sh` passed. A later path edit can
  still change which commits count, as shown in new defect 1.

Regression test:
- FIX-001 (`1317067` → `2cecfe2`). All three new `loop_red_test.sh` cases failed on
  the test commit. The two-resume case reached stage 3 and the note and no-path cases
  reached `DONE`. All three passed on HEAD.

Remaining risks:
- AC-06, AC-07 and T08 still fail when the path edit hides a rejected commit.

## R-003 — A later exemption clears a rejected fix

Status: RESOLVED

Evidence:
- Ran `fix_project FIX-001 T02` with `extra_fix` twice per revision. After rejection,
  committed only `Test paths: none` in one project and only
  `Regression test: none — covered elsewhere` in the other. Both reviewed runs built
  T02 and finished. Both HEAD runs repeated the exact `tests/extra` rejection and
  recorded only `FIX-001 fix`.
- Inspection of `scripts/ralph.sh:474-484,609-610` confirms the rejection check reads
  both inputs from the first task commit's parent and scopes those paths to the verdict.

Regression test:
- FIX-002 (`604c4cb` → `8d182e0`). All four new loop cases failed before the fix.
  Both exemptions and a moved project file let the task through. A formerly exempt
  task wrongly needed a test. All passed on HEAD, including restart after reverting
  both fix commits, refusal on unreadable history and preservation of the original exemption.

Remaining risks:
- The historical lookup covers rejected FIX tasks. In a separate T01 probe on both
  revisions, breaking only `src/old one` gave `no commit changes a test`. Changing
  only `Test paths` to `none` then let stage 3 run and finish. This predates FIX-002.

## R-004 — A dirty historical checkout records the test commit as the end of a fix

Status: PARTIALLY_RESOLVED

Evidence:
- With `extra_fix`, appended `report-edit` to `TASKS.md` during the test-commit report.
  At review, Git stayed detached with the test SHA in `ended` and empty `ended_on`.
  Saved the edit, restored the file, switched back, committed a note and resumed with
  a working reporter. T02 ran and finished.
- HEAD returned clean on `feature/x`. The recorded end matched the fix tip
  (`1d1b527` in the fixture), `ended_on` matched the branch, and the stash contained
  the added line. After the note, rejection again named `tests/extra`. No T02 ran.

Regression test:
- FIX-003 (`e01f5e4` → `9795753`). All three new tests failed before the fix.
  The report and check left dirty trees and a blocking new file caused a wrong end SHA.
  All passed unchanged on HEAD, including recovery after removing the blocker.
- FIX-009 (`4b14fc9` → `365e0c2`). All four cases failed with FIX-003 alone. Stashing
  lost the ordinary and ignored directory contents and the file replacing a directory.
  For a replacement link the older-commit warning was missing. HEAD kept all four
  replacements, printed both warnings, stayed detached without a stash and recorded
  the fix tip and branch.

Remaining risks:
- The reporter still writes in the user's checkout. With only an ignored `src/FIX-001`
  created on the test commit and tracked on the branch, both revisions silently replaced
  its content on return. New defects 2 and 3 show additional consequences of automatic
  stashing. Session recovery works for the original case, but preservation is incomplete.

## R-005 — A symlink leaves the actual report script writable by the session

Status: PARTIALLY_RESOLVED

Evidence:
- With `./report-link` pointing to tracked `results.sh`, stage 2 touched `tests/.keep`
  and added a fabricated failure to the target. At review a separate lint failure
  sufficed to build and finish. HEAD stopped at `changed protected files: results.sh`
  before the verdict. A directory link followed by the file link also stopped.
- Two in-project targets still escaped protection on both revisions. Running the same
  link as `../project/report-link` from the project root reached `DONE`. So did
  `./report-link` targeting a filename ending in a newline when the same filename
  without the newline was also tracked. Both saved `failed` for the fabricated ID.

Regression test:
- FIX-004 (`ca7f1e6` → `1d72439`). The linked report, linked check, multi-link and
  uncommitted-target tests all wrongly reached `DONE` before the fix. All four passed
  on HEAD, including the explicit `May change` allowance.

Remaining risks:
- Inspection of `scripts/ralph.sh:837-844,878` shows that paths starting with `../`
  bypass resolution and command substitution strips trailing newlines from link targets.
  A session can still supply its own verdict for those paths.

## R-006 — The repository's own result writer is outside its gate paths

Status: UNRESOLVED

Evidence:
- Copied `tests/{helpers,run,report}.sh` and the project's gate list into each stub
  project. Stage 2 appended a synthetic failed row before the helper moved its results
  and triggered a separate lint failure. Both revisions printed `1 of 1 passed` on
  both report runs, saved the synthetic failure, built and reached `DONE`.
- Inspection of `.production-line/PROJECT.md:17`, `tests/helpers.sh:43-58` and
  `tests/report.sh:15-21` confirms the writer is still editable and its rows are trusted.

Regression test:
- No fix task or committed negative test. The review's stop-before-report assertion
  fails on both revisions. FIX-005 changed classification in the same unprotected helper.

Remaining risks:
- A session can manufacture its own evidence. The approved gates still omit the writer.

## R-007 — A missing executable counts as a failing Bash test

Status: RESOLVED

Evidence:
- Against a passing baseline, a nonexistent command and a non-executable file each
  produced `failed` and exit 0 from `red.sh` at review. HEAD reported each as `error`
  and rejected each with exit 1. A false assertion remained `failed` and qualified
  on its own. The combined case named both errors, counted three failures and returned
  1 from the test runner.

Regression test:
- FIX-005 (`1e980b6`). Ran `tests/run.sh test_report_test.sh` with the parent version
  of `tests/helpers.sh`. Only `test_a_test_without_its_command_is_an_error` failed
  (19/20), because both execution errors were `failed`. HEAD passed 20/20.

Remaining risks:
- The classification at `tests/helpers.sh:44-52` depends on the final test exit code.
  A test that catches and translates 126 or 127 obscures that information.

## R-008 — Python setup errors count as failures of unexecuted tests

Status: PARTIALLY_RESOLVED

Evidence:
- With `FileNotFoundError` in `setUp`, the body marker stayed absent. At review
  the result was `failed` and red was accepted. HEAD emitted `error` and rejected it.
  The stack case also rejected an assertion in setup and a failed setup with failing
  cleanup, while body and teardown exceptions stayed `failed`.
- A failing assertion inside `with self.subTest(...)` in `setUp` left the body marker
  absent on both revisions. Both emitted `failed` and `red.sh` returned 0.

Regression test:
- FIX-007 (`65ff04f`). With the parent `scripts/report_tests.py` in the Python fixture,
  `test_python_reports_a_failed_setup_as_an_error` accepted red and reached stage 3.
  HEAD stopped in stage 2, named the setup errors and passed the test.

Remaining risks:
- The fixture's `report_tests.py:39-42` still writes `failed` directly in `addSubTest`,
  bypassing the setup check at lines 17-24. This AC-02 gap predates the fix.

## R-009 — A failing TypeScript suite hides passing and skipped tests

Status: PARTIALLY_RESOLVED

Evidence:
- At review the mixed suite produced only a failed suite row for the new file and
  `red.sh` returned 0. HEAD emitted all three children, rejected both `suite passes`
  and `suite is skipped` by name and retained `suite fails` in evidence. The stack
  cases distinguished three same-named children and rejected a broken `before` hook.
- A throwing `beforeEach` produced two setup errors and neither body wrote its marker.
  A separate Node event trace showed `hookFailed` for the child. HEAD reported both
  children as `failed` and accepted red. The reviewed
  reporter accepted the failed suite too. The false verdict predates FIX-008.
  The TypeScript fixture's `test-report.mjs:27-31` handles `cancelledByParent` only.

Regression test:
- FIX-008 (`27f86e0`). With the parent `.production-line/test-report.mjs` in the
  fixture, three of four added stack tests failed. The mixed suite and failed hooks
  reached stage 3, and the ancestry case reported only the outer names. HEAD passed all four.
- `test_typescript_reports_a_skipped_suite` already passed before the fix. Node emitted
  a skipped suite event for `later` and no child event for `waits`. Both versions
  reported `skipped` for `later` and rejected red. Lines 34-38 retain this fallback
  despite the proposal to omit suite results. It preserves visible skips and is a
  compatibility check, not evidence of a new correction.

Remaining risks:
- AC-02 and AC-04 remain exposed through setup failures and ambiguous ancestry.
  New defects 4 and 5 also prevent reliable identification of individual tests.

## R-010 — Trimming exception IDs can authorize a different test

Status: RESOLVED

Evidence:
- With a separate failure, approved `tests/extra` with two trailing spaces and repeated
  with two leading spaces. At review both trimmed IDs built and both exact IDs were
  rejected. HEAD rejected both trimmed IDs before build and finished with each exact ID.
  Direct `red_exceptions` calls emitted no ID for empty, plain or padded `none` fields.

Regression test:
- FIX-006 (`cca7325` → `1e70305`). All three added loop tests failed because the
  trimmed ID reached `DONE`. HEAD passed the leading, trailing and inline cases.
  Inspection of `scripts/lib.sh:153-166` confirms only the marker and one separator
  are removed from a list item after indentation.

Remaining risks:
- None found for the reviewed exception syntax.

## New defects

1. **FIX-001 can discard a rejected test commit after a settings edit.** Committed a
   failing `tests/T01` with its trailer, added an already passing `tests/extra` without
   a trailer and killed the loop. HEAD rejected both the missing trailer and the passing
   test. Changing only `Test paths: tests/` to `Test paths: tests/T01` then produced
   `red is valid`, stage 3 and `DONE` with both commits intact. The reviewed revision
   and `1317067` rejected the passing test again. The bypass appeared by `604c4cb`.
   `scripts/ralph.sh:332-348,597-612,834` trims the range using current paths.
2. **FIX-003 can lose an ignored file when a report also dirties a tracked file.**
   In R-004, ignored `src/FIX-001` locally, force-added it in the fix, and had the
   historical report write `private` there and append to `TASKS.md`. Confirmed the
   ignore rule with `git check-ignore`. At review and `e01f5e4` the tracked edit blocked
   the switch and `private` survived. At `4b14fc9` and HEAD only `TASKS.md` entered the
   stash. Returning to the branch silently replaced `private` with `FIX-001 1`.
   The guard at `scripts/ralph.sh:507-540,1126-1131` checks the current checkout,
   leaving collisions with files tracked only at the destination unprotected.
3. **FIX-003 can stash an untracked replacement.** On the historical commit the report
   ran `git rm gates.conf` and recreated it with `private`. Git showed a staged deletion
   and `?? gates.conf`. At `e01f5e4` the untracked file remained. At `4b14fc9` and HEAD
   the checkout contained `one` and `git show stash@{0}:gates.conf` returned `private`.
   The content is recoverable, but the automatic stash captured an untracked file
   despite FIX-003's tracked-only requirement. The FIX-009 guard misses same-type replacements.
4. **FIX-008 merges distinct TypeScript IDs.** In one file the suite/test pairs
   `a b` / `c` and `a` / `b c` produced distinct rows at review. HEAD rejected a
   duplicate `a b c` because `test-report.mjs:44-45` joins names with spaces.
   Across revisions of a fixture, replacing a passing top-level `a b c` with passing
   `a` / `b c` and adding a separate failure changed the verdict from rejection at
   review to acceptance on HEAD. Both a removed test and a new pass went unnoticed.
5. **FIX-008 can produce no report for a suite registered across files.** Called
   `describe('outer', register)` in `test/more.test.ts`, with `register` defining
   a failing `it('inner', ...)` in `test/util.ts`. Node ran the child. At review the
   suite was reported and red accepted. On HEAD the wrapper said the command wrote
   no report. Inspection of `test-report.mjs:15-17,33-42` shows that indexing ancestry
   by the declaring file leaves the child's parent slot empty in the helper file.

## Recommendation

REQUEST_CHANGES — R-001 and R-006 remain open. R-002, R-004, R-005, R-008 and R-009
are partial. The five new defects include loss of ignored data and acceptance of invalid
reds. R-003, R-007 and R-010 are resolved.
