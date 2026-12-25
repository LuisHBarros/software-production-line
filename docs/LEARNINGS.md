# Engineering Learnings

The observations below come from the reviews and stage 7 reports. For
`red-verification-contract`, the first report is in `167277a` and verifies `27f86e0`.
The second verifies `b13bfe5`. Its four additional cases have no review IDs yet.
They inform the proposals below and the note on rule 4 without adding occurrences.
Both reviewed commits (`fdc2b6a` and `e2b6f62`) have commit date 2026-12-24.

Stage 8 inspected the history, scripts and tests. It did not replay the scenarios or
run the full gate. Verification below describes earlier observations and how to
check each proposal. No prevention has been applied or measured.

## L-001 — Replay a rejection with the inputs that governed the attempt

- Category: Session recovery
- Status: APPROVED
- Occurrences: 4
- Severity: High
- Prevention: test
- Mechanism: `tests/loop_red_test.sh` with the stub adapter
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- project-agnostic/R-001
- red-verification-contract/R-002
- red-verification-contract/R-003
- red-verification-contract/R-011

### Root cause

Recovery reconstructed a past decision from information that could change between runs.
In `project-agnostic` the loop had no record of the refused session and trusted trailers
and current Git state. The state file fixed those cases. For red, the first resume after
a kill could judge an untagged commit that trailer-based recovery later omitted. A later
exemption could also erase a rejected FIX while its commits remained.

FIX-001 checked trailers but used today's test paths to decide which commits to omit.
Its repeated resumes and personal note left those paths unchanged. FIX-002 and FIX-010
read past values through today's project filename. The move test used an empty destination,
so it could catch a missing file but never a readable, previously inactive one.

### Action

Extend the existing rejection and revert cases for a killed T, an ordinary T and a FIX.
Start with an active file and a fallback with narrower paths or `none`. After refusal,
move the active settings over the fallback without changing their values. Compare the
offending commit or ID, final reason and session log across resumes. No build or next
task may start. In a separate run revert the entire attempt and move the settings to a
previously absent destination. Require a fresh attempt under the current settings.
Keep the accepted-red and personal-note cases as controls.

### Verification

- The first verification caught FIX-001 by narrowing `tests/` to `tests/T01` between
  resumes. The untagged passing extra test disappeared from judgment. FIX-010 now
  covers that edit in place.
- The second verification's cases 1 and 2 would fail the APPROVED checks. Relocation
  let a rejected T build and a rejected FIX advance to T02. After full revert the
  loop tried to read a historical file before checking whether any commits remained.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: These replays require the session state file. The earlier
  feature allowed a personal commit to acknowledge ordinary failures. Red has a
  stricter release condition.

## L-002 — Check what survives the whole checkout and cleanup sequence

- Category: Working tree preservation
- Status: APPROVED
- Occurrences: 3
- Severity: High
- Prevention: test
- Mechanism: `tests/loop_red_test.sh` in disposable Git projects
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- red-verification-contract/R-004
- red-verification-contract/R-012
- red-verification-contract/R-013

### Root cause

Cleanup inferred the session tip and file ownership from the checkout it happened to
be in. A blocked return left a detached test commit in the session record. FIX-003 saved
the real tip, but its new stash could unblock a destructive switch or take a replacement
file itself. The tests used a stray file away from the tracked edit and an ordinary
blocker. FIX-009 checked changes of file type. A regular file can become untracked
without changing type, and the destination can track a path the source ignores.

### Action

Extend the preservation assertions across the original test commit and the tests-only
checkout. Have the fixture record private file contents and index entries immediately
after the reporter writes them. Exercise a staged rename with a replacement at the old
path, and a tracked edit alongside an ignored file tracked only at the destination.
Compare bytes and index entries after cleanup, inspect the actual stash contents and
check the recorded branch and tip. An unsafe stash must leave the index and replacement
intact. A blocked switch must preserve the private file and warn. After manual recovery
the original rejection must still hold. Retain the safe tracked-only stash as a control.

### Verification

- The first verification caught FIX-003 by combining the ignored collision with a
  tracked edit and, separately, recreating `gates.conf` after `git rm`. The former
  lost the private bytes. The latter put them in the stash. An ignored collision
  without a tracked edit already lost data before FIX-003.
- FIX-011 and FIX-015 cover those examples. The second verification also saw the
  rename and replacement survive and an ignored collision block entry to the
  tests-only commit. Use those probes to check the broader assertions.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: Preservation can require the person to move a blocker and
  restore the branch.

## L-003 — Compare the command selected at execution with the protected command

- Category: Gate integrity
- Status: APPROVED
- Occurrences: 1
- Severity: High
- Prevention: script
- Mechanism: `read_settings` in `scripts/ralph.sh` and `project_command` in `scripts/lib.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- red-verification-contract/R-005

### Root cause

The gate list described paths at startup. The wrappers looked up the command again
when they ran it. FIX-004 followed ordinary relative links, but filtered out paths
starting with `../` and stripped final newlines from link targets. Its tests edited
targets behind ordinary links. FIX-012 expanded startup resolution. Its tests still
edited an existing target, leaving command selection unchanged.

### Action

Use the same resolution for protection and execution. Before invoking either `Check`
or `Test report` in the loop, compare the selected executable and in-project link
chain with the protected selection. Stop before running an unauthorized substitute,
including a newly created executable earlier on `PATH`. Preserve exact path bytes
and the scope of `May change`. A lint check of command text cannot see the selection
in a later checkout.

### Verification

- The first verification reached `DONE` via `../project/report-link` and via a target
  ending in a newline beside its unpadded twin. Editing only the effective target
  distinguishes the two files. FIX-012 now covers these paths.
- In the second verification, adding `bin/reportcmd` ahead of `real/reportcmd`
  fabricated red. Adding `bin/checkcmd` allowed green without an implementation.
  Check both substitutions with an execution marker that must stay absent. An
  unchanged external command and a permitted target edit must still work.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: This checks command selection. It cannot establish the
  integrity of arbitrary code a command loads or of rows written by test code.

## L-004 — Distinguish a failed test from a failure to run it

- Category: Test execution
- Status: APPROVED
- Occurrences: 2
- Severity: High
- Prevention: test
- Mechanism: `tests/stacks_test.sh` with the fixture reporters and `scripts/red.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- red-verification-contract/R-007
- red-verification-contract/R-008

### Root cause

The reporters treated a nonzero exit or a runner's start event as proof of an
executed test failure. Report validation accepts both `failed` and `error` and
cannot recover the phase from the row. FIX-007 covered direct setup exceptions
through `addError` and `addFailure`. A failed setup subtest used `addSubTest`
instead. FIX-016 covered that callback, but a cleanup skip can overwrite an
earlier error before another cleanup fails.

### Action

Use a marker written only by the test body. For direct and subtest setup failures,
make cleanup skip and then fail, in that order. Require an absent marker, a final
`error` for that ID and rejection before build. Run each case as the only candidate
for red so another error cannot mask it. Pair with a body failure and a teardown
failure after a marked body, each of which must still qualify. Apply the same check
to a runner timeout, which AC-02 excludes even when the body started.

### Verification

- The first verification saw missing commands classified correctly after FIX-005.
  The Bash gate already checks exits 126 and 127 against a false assertion.
  A setup `subTest` with no body marker still qualified before and after FIX-007.
- The second verification saw the setup error survive ordinary cleanup but turn
  into an accepted `failed` after skip then failure. It also saw a TypeScript
  `testTimeoutFailure` qualify on all three revisions. Check the individual row
  and verdict for each sequence.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: A reporter cannot recover an exit status that a test
  catches and translates before returning it.

## L-005 — Match report rows to the tests that ran under each suite

- Category: Test discovery and reporting
- Status: APPROVED
- Occurrences: 2
- Severity: High
- Prevention: test
- Mechanism: TypeScript fixture cases in `tests/stacks_test.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- red-verification-contract/R-009
- red-verification-contract/R-015

### Root cause

The reporter first substituted a suite result for all its children. FIX-008 tracked
nesting by declaring file, assuming a child and parent shared that file. It also
treated cancellation by the parent as the only way a child could fail before its
body. The suite tests used local declarations and a `before` hook. A valid report
with a missing child can pass the format check and both runs can omit the same row.

### Action

Register the same helper under suites in two executing files. Give a passing child
the name of its running file and include a failing sibling. Compare the complete
set of expected leaf rows, ancestry and outcomes with each report. Require rejection
for the new pass by ID. Run a failing child alone as a valid control. Use body
markers to distinguish failures in `beforeEach` and `afterEach` for helper children.
Keep the skipped-suite fallback when the runner emits no child events.

### Verification

- The first verification showed that moving the child into a helper broke ancestry
  and produced no report after FIX-008. A throwing `beforeEach` with no body marker
  already qualified before that fix. The skipped-suite test passed both ways.
- FIX-014 covers a helper in one running file and the hook distinction. Stage 7
  saw two executing files yield distinct rows, but a child named like its file
  disappeared on all three revisions. Its body ran and the sibling made red pass.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The expected rows must come from the fixture definitions.
  Counting runner events alone would include suite and file events.

## L-006 — Keep file and test name boundaries distinct across revisions

- Category: Test identity
- Status: APPROVED
- Occurrences: 1
- Severity: High
- Prevention: test
- Mechanism: TypeScript replacement cases in `tests/stacks_test.sh` with `scripts/red.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: none

### Evidence

- red-verification-contract/R-014

### Root cause

FIX-008 joined names with spaces. Its same-name cases varied the words in the
ancestry but never moved a separator between components. FIX-014 encoded nested
names as a list but still concatenated the file with the rest of the ID. Tests
kept the file fixed. Duplicate detection only sees IDs present in one report.
Two different tests can trade places between reports with no duplicate in either.

### Action

Extend the replacement case across legal filenames. Exercise each pair together
and across two revisions, moving a boundary between the filename and the test name.
Require two distinct rows together. Replace a passing test with the other pass
beside a separate failure and require both the missing ID and the new pass in the
rejection. Keeping the original pass alongside the failure must still allow red.

### Verification

- The first verification distinguished `a b` / `c` from `a` / `b c` and a top-level
  `a b c` by checking both coexistence and replacement. FIX-008 merged their IDs.
  The single-file tests now cover both cases.
- In the second verification's case 3, the top-level name `second.test.ts::["a","b"]`
  in `test/more.test.ts` collided with `a` / `b` in `test/more.test.ts second.test.ts`.
  Replacement was rejected before FIX-014 and accepted afterwards. Coexistence
  alone only demonstrated a duplicate.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The contract also preserves existing top-level IDs.
  The check does not choose a new encoding.

## Without a learning

- red-verification-contract/R-001: Amendment A and FIX-017 already test an unrelated source failure against a changed test that fails in isolation. Stage 7 case 4 needs a separate decision on whether rule 4 rejects an error on another ID in the tests-only report.
- red-verification-contract/R-006: Amendment B already gates the shared result writer and FIX-013 checks an unauthorized edit. Test files can still write rows in the same shell, an explicit limit of the amendment.
- red-verification-contract/R-010: FIX-006 already checks exact and trimmed exception IDs with leading, trailing and inline spaces. Stage 7 found no remaining gap in that syntax.
