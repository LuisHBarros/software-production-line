# Engineering Learnings

The observations below come from the reviews and stage 7 reports. For
`red-verification-contract`, the first report is in `167277a` and verifies `27f86e0`.
The second verifies `b13bfe5`. Its four additional cases have no review IDs yet.
They inform the learnings below and the note on rule 4 without adding occurrences.
Both reviewed commits (`fdc2b6a` and `e2b6f62`) have commit date 2026-12-24.

Stage 8 inspected the history, scripts and tests. It did not replay the scenarios or
run the full gate. Stage 9 verification below records the checks run for each
enforcement commit. The effectiveness counts cover observations since enforcement.
The full gate ran through the stage 9 check script with a temporary Go cache
and a Git wrapper that checks both identities for fixture commits. The loop
used stubs. Only the automated link check scanned the guide.

## L-001 — Replay a rejection with the inputs that governed the attempt

- Category: Session recovery
- Status: ENFORCED
- Occurrences: 4
- Severity: High
- Prevention: test
- Mechanism: `tests/loop_red_test.sh` with the stub adapter
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: 0ba0001164b97a5f9b2ecd4ad1e72e005b9e5111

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

The loop records the active project file, uses the historical selection for test
paths and reports, and checks whether the attempt survives before reading its
settings. Six stub cases move the settings after a killed test, a source-only
test commit or a rejected FIX, with and without a full revert.

### Verification

- Ran all six cases on `d466bff`. Two sessions advanced, the source-only rejection
  changed reason, and all three full reverts failed to restart.
- Ran the full gate after the change. All 607 tests passed. The three refusals
  kept the same final line and session log. All three reverted attempts restarted.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: Without recorded state, recovery relies on trailers and
  project discovery. A live attempt still stops if the current project file is
  absent from the historical tree.

## L-002 — Check what survives the whole checkout and cleanup sequence

- Category: Working tree preservation
- Status: ENFORCED
- Occurrences: 3
- Severity: High
- Prevention: test
- Mechanism: `tests/loop_red_test.sh` in disposable Git projects
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: aee0bf2b13264af75f231d68edb7abf2bb5bf9a5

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

Four cases capture private bytes and index entries during a historical report,
on both a FIX test commit and the tests-only commit. They check a staged rename
with a replacement, an ignored collision with a tracked edit, stash contents,
the saved branch and tip, and the original rejection after manual recovery.

### Verification

- Replayed the two FIX cases against the scripts at `27f86e0`. Both detected a
  byte mismatch after cleanup. The rename also produced an unsafe stash.
- All four cases passed with the current scripts. The full gate passed 611 tests,
  including the existing safe tracked-only stash control.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: A blocked return can still require moving a file and
  switching back manually.

## L-003 — Compare the command selected at execution with the protected command

- Category: Gate integrity
- Status: ENFORCED
- Occurrences: 1
- Severity: High
- Prevention: script
- Mechanism: `command_files` and `require_same_command` in `scripts/loop/checks.sh`, `command_path` in `scripts/lib.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: bb4c8351daa6a5a0e55218e6be154e0a1ae8b9d2

### Evidence

- red-verification-contract/R-005

### Root cause

The gate list described paths at startup. The wrappers looked up the command again
when they ran it. FIX-004 followed ordinary relative links, but filtered out paths
starting with `../` and stripped final newlines from link targets. Its tests edited
targets behind ordinary links. FIX-012 expanded startup resolution. Its tests still
edited an existing target, leaving command selection unchanged.

### Action

The loop records the executable and in-project paths at startup. It repeats the
lookup before each check and report and stops on a different selection. The
wrappers and loop share the same fresh command lookup.

### Verification

- Ran both substitutions on `1e034d0`. Each replacement wrote its marker and the
  loop finished. The unchanged external command also finished.
- Ran the full gate after the change. All 614 tests passed. Neither replacement
  ran, and both the external command and a permitted edit to the selected target
  still worked.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The comparison cannot detect changes between lookup and
  execution or control code loaded by the selected program.

## L-004 — Distinguish a failed test from a failure to run it

- Category: Test execution
- Status: ENFORCED
- Occurrences: 2
- Severity: High
- Prevention: test
- Mechanism: `tests/stacks_test.sh` with the fixture reporters and `scripts/red.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: 3bc7814b5e39757e26ea3a9970e63fd023c97085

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

The Python fixture preserves a setup error when a cleanup skips. The TypeScript
fixture classifies a runner timeout as an error. Isolated tests use body markers
and check the result and verdict for each failure.

### Verification

- On `beca248`, direct and subtest setup failures followed by a skipped and a
  failing cleanup both reached stage 3. So did a timed-out test. The body and
  teardown failure controls qualified individually.
- Ran the full gate after the change. All 619 tests passed. Each error now stops
  before build. Only the timeout among those errors had a body marker.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The reporter depends on the runner exposing the failure
  type. A test may hide a missing command by translating its exit status.

## L-005 — Match report rows to the tests that ran under each suite

- Category: Test discovery and reporting
- Status: ENFORCED
- Occurrences: 2
- Severity: High
- Prevention: test
- Mechanism: TypeScript fixture cases in `tests/stacks_test.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: 37dad97779faecbe1265eddf5e6c7fa7405a6041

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

The fixture distinguishes file events using nesting and source metadata. The
tests compare both complete reports with the expected leaves for two files
sharing a helper. Body markers distinguish beforeEach from afterEach failures.

### Verification

- On `c62ecc1`, the two file-named passes disappeared and stage 3 ran. A lone
  failing child lost its row and a file-named top-level test disappeared. The
  helper hook control already passed.
- The full gate passed 623 tests after the change. Both passes now stop the
  build, the isolated failure qualifies, and an empty file contributes no row.
  The skipped-suite controls passed.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: Verified on Node v26.15.1. File event metadata can
  vary between runner versions.

## L-006 — Keep file and test name boundaries distinct across revisions

- Category: Test identity
- Status: ENFORCED
- Occurrences: 1
- Severity: High
- Prevention: test
- Mechanism: TypeScript replacement cases in `tests/stacks_test.sh` with `scripts/red.sh`
- First observed: 2026-12-24
- Last observed: 2026-12-24
- Enforcement commit: a4884a64a38858cc4cf761743888eec1d57b7cd2

### Evidence

- red-verification-contract/R-014

### Root cause

FIX-008 joined names with spaces. Its same-name cases varied the words in the
ancestry but never moved a separator between components. FIX-014 encoded nested
names as a list but still concatenated the file with the rest of the ID. Tests
kept the file fixed. Duplicate detection only sees IDs present in one report.
Two different tests can trade places between reports with no duplicate in either.

### Action

The TypeScript fixture keeps existing top-level IDs. When a nested ID could
look like a top-level ID, or the filename contains `::`, the JSON list includes
the running file. The tests cover coexistence, replacement and an unchanged pass
beside a new failure.

### Verification

- Ran the three cases on `8f2eff4`. The two passes together produced a duplicate
  ID. Replacing one with the other allowed stage 3. The unchanged control passed.
- All three cases passed after the change. Both reports contain distinct identities
  for the replacement and the original across revisions. The loop names the
  removed test and the new pass and stops before build. The full gate passed
  all 626 tests.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The legacy top-level format still joins file and name
  with a space. These tests cover collisions between top-level and nested tests,
  not collisions between two legacy top-level IDs.

## L-007 — Check the names in a mechanism against the code

- Category: Documentation integrity
- Status: DEFERRED
- Occurrences: 1
- Severity: Low
- Prevention: test
- Mechanism: a new test in `tests/text_test.sh`, beside `wrong_script_paths`
- First observed: 2026-12-25
- Last observed: 2026-12-25
- Enforcement commit: none

### Evidence

- split-ralph/R-001

### Root cause

T04 of `split-ralph` moved `command_files` and `require_same_command` to another file. The plan saw
that L-003 names them, but no task of the loop could change this file, because the loop protects it.
So the correction depended on somebody remembering it after the loop.

No check noticed. `wrong_script_paths` reads only `CLAUDE.md`, and only asks if a path exists. The path
in L-003 did exist: `scripts/ralph.sh` was still there, without the two functions.

### Action

For each learning with the status `ENFORCED`, the test reads the line Mechanism. Every path in it must
exist, and each function named before "in" and a path must be defined in that file. The test names the
learning, the function and the file.

### Verification

- Not implemented. A trial of the same comparison, outside the repository, reported both functions of
  L-003 in the version before `0a86c62`, and nothing in the current one.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: Only names in backticks can be compared. The test does not see if a mechanism
  that is still there has lost its effect. During a loop that moves such a function the gate would
  fail, so a person has to correct the line before the loop can go on.

## L-008 — Start programs of spl by a path that others cannot replace

- Category: Security
- Status: ENFORCED
- Occurrences: 1
- Severity: Medium
- Prevention: test
- Mechanism: `TestNoProgramIsLookedUpInPATH` in `spl/internal/gitx/path_test.go`
- First observed: 2026-12-25
- Last observed: 2026-12-25
- Enforcement commit: f67fa80fc742bb8e2e6759f6548e8ee696752013

### Evidence

- spl-testrepo/R-001

### Root cause

`exec.Command("git", …)` is the usual way to run Git in Go, and the scripts of the framework also find
it through `PATH`. Neither the plan nor the task said that a program must come from a safe directory.

No check of this repository looks at it: `go vet` has no rule for it, and the tests ran with a safe
`PATH`. Only SonarCloud saw it, after the push, and `PROJECT.md` does not list SonarCloud as a gate.

### Action

The test reads every Go file of `spl/` that is not a test. It fails if one calls `exec.Command` or
`exec.CommandContext` with the bare name of a program, or `exec.LookPath`, and names the file and the
line. A second test runs the rule on the original mistake, its variants and code that is right.
`spl/internal/gitx` is how Git is started. `.production-line/check.sh` already runs the Go
tests, so no gate path, dependency or Source changes.

### Verification

- Put `testrepo.go` of `8dad237` back. The test failed and named `testrepo.go:107` with
  `exec.Command("git")`, also through the Go part of `.production-line/check.sh`.
- With the current code all Go tests and `tests/text_test.sh` passed. The whole gate runs in the
  check of the pull request.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The test sees a name that is written in the call, not one in a variable or a
  constant, behind another import name, or in an `exec.Cmd` that is filled in by hand. It covers `spl/`
  only, not its tests or the scripts, and no other rule of SonarCloud.

## L-009 — Compare the words of the framework with those that spl knows

- Category: Consistency of repeated rules
- Status: ENFORCED
- Occurrences: 1
- Severity: Medium
- Prevention: test
- Mechanism: `TestTheWordsAreThoseOfTheFramework` and `TestSplReadsTheTemplatesOfTheFramework` in `spl/internal/artifacts/framework_test.go`
- First observed: 2026-12-26
- Last observed: 2026-12-26
- Enforcement commit: 234698f4ff532357412ad159a0c8aaaaec37bd1a

### Evidence

- terminal-diffs-metrics/R-010

### Root cause

`spl` repeats rules of the scripts in Go, as its plan wants: which statuses and fields there are, and which
stage comes next. The tasks that wrote this code did not add it to the list in `CLAUDE.md` of what changes
together. That list is kept by hand, and nothing compares it with the code.

No check noticed. The Go tests compare `spl` with `scripts/lib.sh` and with the messages of the loop, but not
with `templates/` or with the words that `scripts/artifacts.sh` accepts. So a new status passes the gate, and
`spl status` gives a wrong next action.

### Action

One test takes each list of statuses, field and setting that a function of `scripts/artifacts.sh` looks for, and
compares them with a list of what `spl` knows. Another one fills in the placeholders of the templates, reads them
with `artifacts.Read`, and expects a value for each field that `spl` uses. A failure names the word, the function or
the file, and the Go packages to look at. A third test runs both rules on the mistakes of R-010 and similar ones.
In `CLAUDE.md`, four entries under Change these together name the Go packages with the same rules.

`CLAUDE.md` is a Source of `PROJECT.md`, which needs a refresh and an approval before the loop runs here again
in any case, because `spl/go.mod` changed.

### Verification

- Added the decision `DUPLICATE` to `scripts/artifacts.sh` and renamed the line Decision in `templates/REVIEW.md`.
  The first test failed and named `check_review` and `DUPLICATE`, the second one named `REVIEW.md` and Decision.
- Before this, the tests of `artifacts`, `project` and `diffs` passed with both changes.
- With the current files all tests of the package and `tests/text_test.sh` passed. The whole gate runs in the check
  of the pull request.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The list in the test is written by hand, so somebody can add a word there without a rule
  for it in `spl`. The test does not see a rule that keeps its words and changes its meaning, a new field of a
  template that no script checks, or the names of the stages. It depends on how `scripts/artifacts.sh` writes its
  lists: a list in another form than today's is not found.

## L-010 — Print every text of spl through one function that makes it safe

- Category: Output safety
- Status: ENFORCED
- Occurrences: 1
- Severity: Low
- Prevention: test
- Mechanism: `TestNothingElsePrints` in `spl/cmd/spl/print_test.go`
- First observed: 2026-12-26
- Last observed: 2026-12-26
- Enforcement commit: af82a62d013da415dc9f7af6b00dc39d0c28a3f7

### Evidence

- terminal-diffs-metrics/R-006

### Root cause

Whoever prints a text from a file or from Git has to remember `app.Visible`. Several tasks forgot it, in seven
places. The review named two of them, and FIX-003 found two more, but searched only `spl/cmd/spl` and missed one
even there. FIX-007 corrected the last three.

No check noticed. A raw text looks right in every test that has no control character, and no test asked how a
text gets to the terminal. The comment of `say` has said since FIX-003 that nothing else may print a message, and
two places still did.

### Action

`show` in `spl/cmd/spl/main.go` makes every text safe that `spl` prints, and `say` uses it. `pass` prints JSON and
CSV for a program. The test reads every Go file of `spl/` that is not a test. It fails for any other call that
writes to stdout or stderr, or that gives one of them to a library, such as an encoder of JSON, and names the file
and the line. An `io.Writer` that a function gets counts as one of the two, also in a function inside another one. A
second test runs the rule on the seven original places, on similar ones and on code that is right.

The exceptions are six functions, each with its reason: `show`, `pass`, `say` of a session, and three in
`spl/internal/agents/session.go` that pass on what an agent prints. One that does not print any more fails too.

### Verification

- Ran the test on the code of `spl` at the reviewed commit. It named all seven places. After FIX-003 it named the
  three that were left.
- The review found two ways to print that the rule missed: a method of an expression without a name, and an
  `io.Writer` that a function literal gets. Both are in the second test now, which failed on them before.
- With the current code all Go tests passed. The whole gate runs in the check of the pull request.

### Effectiveness

- Recurrences after enforcement: 0
- False positives: 0
- Remaining limitations: The test does not see what the screens draw, where `app.Wrap` and `app.Visible` stay a rule
  for people. It sees a stream by its name or as an `io.Writer` that a function gets, so one in a field or a variable
  with another name gets past it. What `pass` prints has to be safe before.

## Without a learning

- red-verification-contract/R-001: Amendment A and FIX-017 already test an unrelated source failure against a changed test that fails in isolation. Stage 7 case 4 needs a separate decision on whether rule 4 rejects an error on another ID in the tests-only report.
- red-verification-contract/R-006: Amendment B already gates the shared result writer and FIX-013 checks an unauthorized edit. Test files can still write rows in the same shell, an explicit limit of the amendment.
- red-verification-contract/R-010: FIX-006 already checks exact and trimmed exception IDs with leading, trailing and inline spaces. Stage 7 found no remaining gap in that syntax.
- split-ralph/R-002: FIX-001 and FIX-003 already added the prevention, `.production-line/check-loop-variables.sh`, which `tests/loop_files_test.sh` runs in the gate. `PLAN.md` names the forms that it does not cover.
- split-ralph/R-003: One missing comment with low severity, corrected in FIX-002. No check can tell if a comment is complete, and `CLAUDE.md` already has the rule that such a function says so.
- terminal-diffs-metrics/R-001: One forgotten case, corrected in FIX-001. Every way back to the home screen goes through one function now, and its tests cover each of them.
- terminal-diffs-metrics/R-002: Two tasks each had a part of the contract, and none had the rest. No tool can compare a contract in prose with the tasks. The review of the whole feature is the check for that, and it found the gap before the merge.
- terminal-diffs-metrics/R-003: The plan had no task for a text for persons, which the review of the whole feature found too. FIX-006 already added a test that every command of the usage text is in `README.md`.
- terminal-diffs-metrics/R-004: One missing mark with low severity, corrected in FIX-005. Golden files of the screen and of both exports have an imported attempt now.
- terminal-diffs-metrics/R-005: One command with low severity, corrected in FIX-004. A test gives each of the four filters a wrong value.
