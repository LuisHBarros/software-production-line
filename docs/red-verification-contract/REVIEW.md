# Review — red-verification-contract

- Base: f6a13a6 (f6a13a6e73198a7df4d1dcad27bdfa8e04a0dcde)
- Merge base: f6a13a6e73198a7df4d1dcad27bdfa8e04a0dcde
- Reviewed commit: e2b6f628a4f6f7537eb857289227c20515eafaaa
- Scope and limitations: Reviewed the 45 changed files, the approved plan and tasks, and the
  callers of the reporting, verdict and recovery code. Excluded the uncommitted edit to
  `How to use it/README.md`. No changes to the three listed gate paths. T01 explicitly calls for
  `tests/report.sh`, which becomes an automatic gate under the new setting.
  No tests removed or skipped. One assertion narrowed in `tests/loop_resume_test.sh:801`
  from `production-line*` to `production-line.*`. It still checks every session state file and
  now permits the evidence directory. The deletion and rename tests in
  `tests/loop_checks_test.sh:117-143` add exceptions and retain their warning assertions.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | UNMET | `scripts/red.sh:56-57` and `tests/red_test.sh:107` count an unchanged test as proof. R-001, R-005 and R-006. |
| AC-02 | UNMET | `tests/test_report_test.sh` covers malformed reports and `tests/stacks_test.sh` covers load failures. Missing tools, failed setup and nested skips still get through. R-007 to R-009. |
| AC-03 | UNMET | `tests/loop_red_test.sh` rejects lint alone. An unrelated test failure still suffices in R-001. |
| AC-04 | UNMET | `scripts/lib.sh:153-162` changes some exception IDs. The TypeScript reporter drops passing children. R-009 and R-010. |
| AC-05 | UNMET | `check_fix` normally judges the last test commit. The recovery paths in R-003 and R-004 accept a fix without that proof. |
| AC-06 | UNMET | The rejection messages in `tests/loop_red_test.sh` name the task, stage and reason. R-002 to R-004 show sessions proceeding despite invalid evidence. |
| AC-07 | UNMET | Two successive resumes of identical commits gave opposite verdicts in R-002. |
| AC-08 | MET | `scripts/ralph.sh:295-308,332-346` and the worktree and output exclusion tests in `tests/loop_red_test.sh`. Inspected saved commits and all three reports in temporary repositories. |
| AC-09 | MET | `tests/stacks_test.sh` passed all 21 cases, including successful T and FIX tasks in all three projects. |
| AC-10 | MET | `scripts/artifacts.sh:78-81` and `test_needs_the_test_report_setting` in `tests/loop_start_test.sh` verify the missing setting is named before a session starts. |

## Verification evidence

- Executed: `git diff --check f6a13a6...HEAD` passed. The first `.production-line/check.sh`
  run encountered a read-only Go cache and no individual TypeScript results in the sandbox.
  With normal filesystem access the same gate passed syntax checks, ShellCheck and all 534 tests.
- Executed: Additional probes used the committed stub adapter in temporary repositories and
  copies of the report scripts with the real runners. The observations below are from those
  probes. No real agent ran.
- CI: Unavailable. The project declares no CI.
- Inspection only: Reviewed the prompts, discovery instructions, templates and test/build
  commit pairs. Did not replay every historical test commit or verify the handoff of guide
  text to the person.

## Findings

### R-001 — An unchanged, unrelated test can supply the only failure

- Severity: P1
- Confidence: High
- File: scripts/red.sh:56-57, scripts/ralph.sh:403-410
- Requirement: AC-01, AC-03
- Decision: APPROVED

**Problem** — The loop checks for any touched test path and separately accepts any previously
passing ID that fails. Nothing connects the two. This implements rule 2 of the design, but
the risk acknowledged in `PLAN.md:176-177` conflicts with “Red is rejected if only something
else failed, such as lint or an unrelated test.”

**Impact** — A task can finish without exercising any new or changed test.

**Reproduction** — In `red_project`, stage 2 changed only `tests/.keep` and broke
`src/old one`. Both reports showed only the unchanged `tests/old one` failing. Stage 3 restored
the source and ticked the box. The loop printed `DONE`.

**Expected behavior** — Require evidence linking at least one failing ID to a task test. The
current pair of reports cannot establish that link for an existing ID. Resolve this gap in
the approved design before changing how existing IDs qualify.

**Regression test** — Repeat the scenario and assert no build starts. Retain a positive case
where the task actually changes the failing test.

### R-002 — A killed stage 2 can use a commit without a trailer on only the first resume

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:471-473, scripts/ralph.sh:490-492, scripts/ralph.sh:315-321
- Requirement: AC-06, AC-07, T08
- Decision: APPROVED

**Problem** — Invalid states that can be represented. With the state file present but no
`ended`, the loop sets `unsure=1`, skips trailer checks and marks the whole range judged.
After it clears the state, `find_attempt` only reconstructs commits with trailers. This breaks
“A new run comes to the same verdict on the same commits.”

**Impact** — Stage 3 can start on evidence that the next run rejects.

**Reproduction** — Commit `useless_test` with the test trailer, then `write_test` without a
trailer and kill the loop. On resume it warned, saved the second commit as valid and started
the build. Have the build exit 3 without committing. The next resume failed with
`the checks pass without the implementation` on the first commit.

**Expected behavior** — Use a consistent stage 2 range across resumes. Stop and identify
the ambiguous commit before accepting evidence from it. Preserve the existing allowance for
personal commits after an accepted red.

**Regression test** — Kill after the second commit and resume twice. Both runs must name
the offending commit and start no build.

### R-003 — A later exemption clears a rejected fix

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:523-524, scripts/ralph.sh:416, scripts/ralph.sh:441-445
- Requirement: AC-05, AC-06, AC-07, T08
- Decision: APPROVED

**Problem** — `judge_red_below` reads the historical box, but `needs_red` uses today's
`Test paths` and `Regression test`. It can return early and let `accept_session` delete the
rejection while every rejected commit remains.

**Impact** — A later configuration or task edit can silently approve an earlier failed fix.

**Reproduction** — Run `fix_project FIX-001 T02` with `extra_fix`. It rejected the already
passing `tests/extra`. In separate runs, commit only a change to `Test paths: none` or to
`Regression test: none — covered elsewhere`. Both resumes built T02 and printed `DONE`.

**Expected behavior** — Determine the original obligation and test paths from the approved
inputs before the attempt. Keep the rejection until the task commits are reverted or removed.

**Regression test** — Exercise both edits after rejection and assert the same failure, with
no T02 session, until the rejected commits are removed.

### R-004 — A dirty historical checkout records the test commit as the end of a fix

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:1014-1019, scripts/ralph.sh:1033-1036, scripts/ralph.sh:524
- Requirement: AC-05, AC-06, AC-07, T06, T08
- Decision: APPROVED

**Problem** — When a report edits a file that differs on the branch, Git refuses to switch
back. Cleanup records the detached test commit as `ended` and an empty `ended_on`. The box
there is open, so recovery can skip the completed fix.

**Impact** — The user is left on a dirty detached checkout. After recovery the loop can
advance past an invalid regression test.

**Reproduction** — Use `extra_fix` and have the report append a line to `TASKS.md` on the
test commit. The loop warned and saved the test SHA. Preserve the edit separately, restore
the file, switch back, commit a note and resume with a working reporter. T02 ran and the
loop printed `DONE` despite the passing extra test.

**Expected behavior** — Capture the branch and actual session tip before visiting historical
commits. Isolate report writes from the user's checkout and preserve any unexpected changes.

**Regression test** — Dirty a file changed by the fix during reporting. Assert branch
restoration, the recorded fix SHA and rejection again after a note.

### R-005 — A symlink leaves the actual report script writable by the session

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:752-759
- Requirement: T04, PLAN.md:44,92
- Decision: APPROVED

**Problem** — Module boundaries that could be protected. The loop protects only the literal
link path even though the command executes its target. This breaks “No session can change
how its own red is judged.”

**Impact** — A session can supply its own failure evidence without `May change`.

**Reproduction** — Set `Test report: ./report-link` with a tracked link to the tracked
reporter. Stage 2 touched `tests/.keep` and changed the target to emit a fabricated failed ID.
With a failing lint check and all real tests passing, the loop accepted red and ran stage 3.

**Expected behavior** — Protect the resolved in-project target and the link, or refuse
report paths whose targets cannot be protected.

**Regression test** — Extend `tests/loop_protected_test.sh:77` with a linked reporter and
assert that a target-only edit stops the session before any verdict.

### R-006 — The repository's own result writer is outside its gate paths

- Severity: P1
- Confidence: High
- File: tests/helpers.sh:43-54, tests/report.sh:15-21, .production-line/PROJECT.md:17
- Requirement: PLAN.md:44
- Decision: APPROVED

**Problem** — Module boundaries that could be protected. `tests/report.sh` trusts the rows
written by `run_tests`. The automatic gate covers the entry script and the explicit gates
cover `tests/run.sh`, leaving the result writer editable as ordinary test code. This also
breaks “No session can change how its own red is judged.”

**Impact** — A change to the shared helper can manufacture a valid red for this project.

**Reproduction** — Copy the three scripts and the project's gate list into the stub project.
Run one passing test. Have stage 2 append a synthetic failed row in the helper before the
move at line 54 and trigger a separate check failure. Both runs printed one of one passed,
yet the loop accepted the synthetic row and built.

**Expected behavior** — Put result production in a protected file or include its owner in
the project's approved gates. Changing the approved project settings requires human review.

**Regression test** — Attempt this helper edit without permission and assert the loop stops
before it runs the edited reporter.

### R-007 — A missing executable counts as a failing Bash test

- Severity: P1
- Confidence: High
- File: tests/helpers.sh:39-48
- Requirement: AC-02
- Decision: APPROVED

**Problem** — Every nonzero test exit becomes `failed`, including shell status 127 when
the required command cannot be found.

**Impact** — A missing prerequisite supplies the only failure needed to accept red.

**Reproduction** — In a copy of the repository runner, add a test whose only command is
absent. The log said `command not found`, the report said `failed`, and `scripts/red.sh`
returned 0 against the passing baseline.

**Expected behavior** — Classify missing or non-executable prerequisites as `error`.

**Regression test** — Exercise an absent tool and a non-executable tool alongside a real
assertion failure. Both execution errors must invalidate red.

### R-008 — Python setup errors count as failures of unexecuted tests

- Severity: P2
- Confidence: High
- File: tests/fixtures/python/project/scripts/report_tests.py:12-21
- Requirement: AC-02
- Decision: APPROVED

**Problem** — The runner calls `startTest` before instance setup. Membership in `results`
therefore cannot prove that the test body ran.

**Impact** — A broken fixture can satisfy the Python project's red contract.

**Reproduction** — Add a case whose `setUp` raises `FileNotFoundError`. The runner reported
an error before the body ran. The script emitted `failed` and `scripts/red.sh` returned 0.

**Expected behavior** — Report setup failures as `error` and retain `failed` for genuine
test failures.

**Regression test** — Add this case to the Python stack and assert rejection before build.

### R-009 — A failing TypeScript suite hides passing and skipped tests

- Severity: P2
- Confidence: High
- File: tests/fixtures/typescript/project/.production-line/test-report.mjs:13-14
- Requirement: AC-02, AC-04, PLAN.md:64-65
- Decision: APPROVED

**Problem** — The reporter drops every nested result and keeps the enclosing suite's outcome.

**Impact** — A single failure conceals new tests that would individually disqualify red.

**Reproduction** — Add a `describe` suite containing a passing `it`, an `it.skip` and a
failing `it`. Only the failed suite appeared in the report. `scripts/red.sh` returned 0.

**Expected behavior** — Report individual tests with stable IDs including the suite ancestry.

**Regression test** — Run the mixed suite and assert both disqualifying IDs appear in the
rejection. Include same-named children under different suites.

### R-010 — Trimming exception IDs can authorize a different test

- Severity: P2
- Confidence: High
- File: scripts/lib.sh:157-161
- Requirement: AC-04, T05
- Decision: APPROVED

**Problem** — `red_exceptions` strips all whitespace after the bullet and at the end of the
ID. The report accepts those spaces as significant, as illustrated by
`tests/test_report_test.sh:74`.

**Impact** — An exception can allow the wrong passing test and reject the approved one.

**Reproduction** — Approve `tests/extra` followed by two spaces in a list item. With another
failing test present, the loop accepted the unspaced ID and rejected the exact spaced ID.

**Expected behavior** — Remove only the list syntax and preserve the ID exactly.

**Regression test** — Test both leading and trailing spaces against their trimmed counterparts.
Only the exact ID may use the exception.

### R-011 — A later `Test paths` edit hides a rejected commit of a killed stage 2

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:332-349 at 27f86e0
- Requirement: AC-06, AC-07, T08
- Decision: APPROVED

**Problem** — `leave_out_commits_on_top` trims the judged range with the `Test paths` of today. New defect 1 of
`VERIFICATION.md`, found at 27f86e0. It extends R-002.
**Impact** — A settings edit turns a rejected red into an accepted one.
**Reproduction** — Stage 2 commits a failing `tests/T01` with its trailer, then a passing `tests/extra` without one,
and the loop is killed. The next run rejects. After a commit that sets `Test paths: tests/T01`, the
run after it builds and prints `DONE`.
**Expected behavior** — The test paths from before the first commit of the task decide which commits are judged.
**Regression test** — The scenario above. The run after the edit has the same last line and no build session.

### R-012 — The way back to the branch replaces an ignored file

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh:498,503,530-541 at 27f86e0
- Requirement: PLAN.md, Failure Scenarios; FIX-003
- Decision: APPROVED

**Problem** — `git switch` overwrites ignored files by default. When the report also changes a tracked file, the
stash now lets the switch happen, which destroys an ignored file that only the branch tracks. New
defect 2 of `VERIFICATION.md`. It extends R-004.
**Impact** — The file of the person is lost. It is in no commit and no stash.
**Reproduction** — With `src/FIX-001` in `.git/info/exclude` and added by force in the fix, the report of the test
commit writes `private` there and appends to `TASKS.md`. Afterwards the file has `FIX-001 1`.
**Expected behavior** — Neither direction of the switch replaces an ignored file.
**Regression test** — The scenario above. The file keeps `private`, and the loop says that HEAD is on an older commit.

### R-013 — The stash takes an untracked file that has the path of a tracked one

- Severity: P2
- Confidence: High
- File: scripts/ralph.sh:510-525 at 27f86e0
- Requirement: FIX-003, FIX-009
- Decision: APPROVED

**Problem** — After `git rm` and a new file at the same path, the guard sees no directory or link change, and
`git stash push` takes the content of the new file and restores the old one. New defect 3 of
`VERIFICATION.md`. It extends R-004.
**Impact** — A file that Git does not track leaves the working tree. It is only in the stash.
**Reproduction** — The report of the test commit runs `git rm -q gates.conf; echo private >gates.conf`. Afterwards
`gates.conf` has `one`, and `private` is in `stash@{0}`.
**Expected behavior** — No stash is made, the files stay as they are and the loop says so.
**Regression test** — The scenario above. `gates.conf` has `private` and there is no stash.

### R-014 — Different TypeScript tests get the same ID

- Severity: P1
- Confidence: High
- File: tests/fixtures/typescript/project/.production-line/test-report.mjs:44-45 at 27f86e0
- Requirement: AC-02, AC-04
- Decision: APPROVED

**Problem** — Names of suites and tests are joined with spaces. New defect 4 of `VERIFICATION.md`. It extends
R-009.
**Impact** — A valid report is refused, or a removed test and a new passing test go unnoticed.
**Reproduction** — Suite `a b` with test `c`, suite `a` with test `b c` and a test `a b c` give three lines
`test/more.test.ts a b c`. A passing `a b c` replaced by a passing `a` / `b c`, with another test
that fails, is accepted.
**Expected behavior** — Each combination of suites and test has its own ID, and IDs outside suites do not change.
**Regression test** — The three tests above give three IDs. The replacement is rejected because an earlier test is gone.

### R-015 — A suite that registers a test of another file leaves no report

- Severity: P2
- Confidence: High
- File: tests/fixtures/typescript/project/.production-line/test-report.mjs:15-18,33-42 at 27f86e0
- Requirement: AC-09
- Decision: APPROVED

**Problem** — Ancestry is kept by the file that declares a test, so the outer suite is missing for a test from a
helper file. New defect 5 of `VERIFICATION.md`. It extends R-009.
**Impact** — The script stops with an error, so no red of the project can be judged.
**Reproduction** — `describe('outer', register)` in `test/more.test.ts`, with `register` in `test/util.ts` defining a
failing `it('inner')`. The script ends with a TypeError and writes nothing.
**Expected behavior** — The test is reported below its suite, in the test file that runs it.
**Regression test** — The scenario above gives a report with `outer` and `inner` in one ID.

## Risks and optional improvements

- The loop sources `lib.sh` for settings and task fields, runs the check and report wrappers,
  and sends validated reports to `red.sh`. The project reporters own runner-specific outcomes.
  R-002 covers invalid states. R-005 and R-006 cover module boundaries.
- Checked the other six architecture categories and found no additional confirmed issues in
  complex abstractions, APIs easy to misuse, dependency direction, recurring workarounds,
  conventions that could be automated, or patterns future agents could copy.
- The approved plan retains the warning-only behavior for FIX tasks with no test paths.
  The README also states the recovery limits of a missing state file. R-002 through R-004
  were reproduced with the state file present.

## Recommendation

REQUEST_CHANGES — The loop accepted unrelated failures and advanced past rejected fixes.
Resolve the mismatch between verdict rule 2 and AC-01/AC-03, then have a person decide
each pending finding before fix planning.
