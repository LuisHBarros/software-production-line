# Review — split-ralph

- Base: origin/main, 2e35bf85e6c865713fd10aca490b5f09c477275c
- Merge base: 2e35bf85e6c865713fd10aca490b5f09c477275c
- Reviewed commit: 7c5010ea08b87df07b1dd09421166922de66ebb1
- Scope and limitations: the whole branch, 14 commits. The base is `origin/main`, because the local
  `main` is still at `fd9fb9f`, 178 commits behind it. The guide in `How to use it/` was not read,
  since agents may not open it. No uncommitted changes. Changed gate paths: none. Tests removed,
  skipped or weakened: none, the diff of `tests/` only adds lines.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | All tests pass, and `git diff --numstat` shows no removed line in `tests/` |
| AC-02 | MET | tests/loop_files_test.sh: `test_each_function_is_defined_once`, `test_ralph_has_only_the_arguments_and_the_flow` |
| AC-03 | MET | tests/loop_files_test.sh: `test_each_file_loads_alone` |
| AC-04 | MET | tests/loop_files_test.sh: `test_a_session_can_delete_the_files`. A changed file was only inspected: nothing reads these files again |
| AC-05 | MET | tests/loop_files_test.sh: `test_a_missing_file_stops_the_loop`, for each file |
| AC-06 | MET | The same two tests run a copy in `frame & work` on another project |
| AC-07 | UNMET | R-001. `CLAUDE.md`, `README.md` and `PROJECT.md` are right, `LEARNINGS.md` is not |
| AC-08 | MET | The gate passes. The two `shellcheck disable` lines of the loop are the two from before |
| AC-09 | MET | tests/loop_files_test.sh: `test_each_file_and_variable_is_explained`, and `max` in scripts/ralph.sh:21 |

## Verification evidence

- Executed: `.production-line/check.sh` on the reviewed commit, exit code 0.
- Executed: a comparison of all 103 functions before and after with `declare -f`. Only `main`,
  `judge_earlier_red` and `keep_failure` differ, exactly as Proposed Design says. No existing variable
  got another initial value, except the random `marker`.
- Executed: `loop_files_test.sh` and `text_test.sh` at each of the 12 commits of T01 to T06. The new
  tests fail as `expected: …` at each test commit and pass at the build commit after it.
- Executed, in copies outside the repository with stubs: runs that were killed at four points of T01
  and continued with the other version of the loop, from old to new and from new to old. All were
  completed. A red that was not valid stayed rejected with the same last line in both directions.
- Executed, in copies: seven changes that the new tests should notice. They noticed an output while
  loading, a second definition, a variable without a comment, a fifth function in `ralph.sh` and a
  file outside the chain. They did not notice a wrong file name without its directory in `CLAUDE.md`,
  and a changed explanation in `README.md`, which no criterion asks them to check.
- Executed, in copies: each shared variable declared one file higher or lower, for R-002.
- CI: unavailable, the project has none.
- Inspection only: Bash 4.4, and sessions of a real agent.

## Findings

### R-001 — L-003 names a file that no longer has its mechanism

- Severity: P3
- Confidence: High
- File: docs/LEARNINGS.md:125
- Requirement: AC-07
- Decision: APPROVED
- Leads to: learning

**Problem** — The mechanism of L-003 says that `command_files` and `require_same_command` are in
`scripts/ralph.sh`. They are in `scripts/loop/checks.sh`. The plan leaves this to stage 8, after the
loop. It has not been done, and no fix task can do it: the loop protects the file under `Learnings`.
**Impact** — Who looks for the prevention of an enforced learning finds nothing in the named file, and
could take it for lost. The criterion and the Definition of Done are not met.
**Reproduction** — `grep -c 'command_files()' scripts/ralph.sh` prints 0, and the same for
`scripts/loop/checks.sh` prints 1.
**Expected behavior** — The line is: "- Mechanism: `command_files` and `require_same_command` in
`scripts/loop/checks.sh`, `command_path` in `scripts/lib.sh`". A person can change it, or stage 8 with
this finding. The status and the other fields stay.
**Regression test** — For each learning with the status `ENFORCED`, a function that its mechanism names
is defined in the file that it names. Today this fails for L-003.

### R-002 — The gate accepts a shared variable that is declared too high in the chain

- Severity: P3
- Confidence: High
- File: scripts/ralph.sh:15
- Requirement: PLAN.md, Proposed Design: "Shellcheck enforces this in both directions"
- Decision: APPROVED

**Problem** — A module boundary that could be protected: the comment says that shellcheck enforces the
rule for variables, but it does so only in part. It says nothing if the file that reads the variable,
or one below, also assigns it, or if the file tests it with `-z` or `-n`. Of 37 declarations moved one
file higher, 11 gave no warning: `lock`, `detached`, `ending`, `scratch`, `child`, `status`, `files`,
`commits`, `problem`, `tests_alone` and `project_override`. All 25 moved lower gave one. The code
follows the rule today.
**Impact** — Who trusts the comment can break the rule with every gate passing. The loop itself still
works, because it loads all files. A file loaded alone, which the plan promises to support, can end
with `unbound variable`.
**Reproduction** — In a copy, move the declaration of `commits` from `scripts/loop/session.sh` to
`scripts/loop/verdict.sh`. `.production-line/check.sh` ends with 0. Then load
`scripts/loop/session.sh` alone with `set -u` and read `${#commits[@]}`: `commits: unbound variable`.
**Expected behavior** — A check notices every declaration above the lowest file that reads the
variable, and the comment says what checks it.
**Regression test** — In `tests/loop_files_test.sh`: every variable declared at the top level of a file
is not read in any file below it. It passes today, and fails after the move above.

### R-003 — `end` does not say that it can read a local variable of its caller

- Severity: P3
- Confidence: High
- File: scripts/loop/end.sh:24
- Requirement: PLAN.md, Requirements 3: "a function that uses a local variable of its caller says so"
- Decision: APPROVED

**Problem** — `end` reads `tests` for its last warning. `judge_red`, `check_fix` and `judge_red_below`
have it as a local variable, and a failure below them reaches `end` with that value. Only a comment
inside `check_fix` says so. The comment on `tests` in `end.sh` describes only the global value. The
other functions of `scripts/loop/` that use a local variable of a caller do say it.
**Impact** — Who changes the warning or the declaration in `end.sh` does not see that the value can be
the test paths from before the task.
**Reproduction** — Read `scripts/loop/end.sh`: nothing says it. Then follow `fail` from `judge_red` in
`scripts/loop/verdict.sh`, which starts with `local tests=()`.
**Expected behavior** — The comment of `end` says that `tests` can be a local variable of a caller, and
which value it then has.
**Regression test** — none — only a comment changes, and no check can tell if it is complete.

## Risks and optional improvements

- `judge_red` also hides `PRODUCTION_LINE_DIR` with a local variable, which `project_dir` in
  `scripts/lib.sh` reads through `setting`. A comment at that line would help. The plan leaves
  `lib.sh` unchanged.
- No test notices if `judge_earlier_red` loses its first line, which skips a red that was already
  judged: `loop_red_test.sh` and `loop_resume_test.sh` still pass. By inspection the verdict stays the
  same and the reports only run again.
- `wrong_script_paths` in `tests/text_test.sh` checks only names that start with `scripts/`. The
  names without it under Change these together, such as `commits.sh`, can become wrong unnoticed.
- With only `end.sh` or `process.sh` loaded, `fail` prints `command not found` and a wrong warning
  about HEAD, because `end` calls up the chain. It still ends with 1 and the right last line. Only a
  test can meet this.
- Architecture review, kinds without a finding: abstractions that are too complex, APIs that are easy
  to use wrongly, invalid states, dependencies that do not fit, workarounds that keep coming back,
  conventions that could be automated, and patterns that future agents could copy. Calls up the chain
  exist in `end`, `session.sh` and `verdict.sh`, and the plan allows them.

## Recommendation

REQUEST_CHANGES — The loop behaves as before, and no defect in its behavior was found. AC-07 is not met
until L-003 names the right file (R-001). R-002 and R-003 are small, and a person decides on them.
