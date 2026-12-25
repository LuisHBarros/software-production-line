# Tasks — split-ralph

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

Do not run the loop from this checkout: these tasks change the script that runs. Use the framework
from a worktree of `2e35bf8`.

T01 to T05 move the files from the bottom of the chain to the top. After each one, `ralph.sh` loads the
highest file that exists and keeps the rest. Move each function with its comment, and change only what
`PLAN.md` names. The new tests are in `tests/loop_files_test.sh`. Each one first checks that the files
it needs exist, so that it is `failed` and not `error` before the build.

## Implementation

- [x] T01 — Move the end of the loop and the processes

  Requirements: AC-02, AC-03, AC-04, AC-05, AC-06, AC-09
  Depends on: none
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `loop/end.sh` has `end`, `keep_failure`, `fail` and `warn`, sets `here` and loads `lib.sh`.
  - `loop/process.sh` has `lock_worktree`, `limited`, `took_too_long`, `stop_processes` and
    `marked_processes`.
  - Each file starts with its purpose, and each shared variable in it has a comment.

  Verification:
  - For every file in `scripts/loop/`, so that later files are covered too: it loads alone, without
    output, without a change in the directory and without any command in `PATH`. In a copy of the
    framework without it, the loop fails and starts no session.
  - In a copy of the framework, a session deletes `scripts/loop/`, and the loop still ends with `DONE`.
  - Each function is defined once in `ralph.sh` and `scripts/loop/` together.
  - Each file has a purpose, and each variable at its top level has a comment.
  - `limited` and `took_too_long`, with only `process.sh` loaded.

- [x] T02 — Move Git, the tasks and the text of a session

  Requirements: AC-02, AC-09
  Depends on: T01
  Risk: Medium
  May change: none
  Red exceptions: none

  Expected behavior:
  - `loop/git.sh` has the functions `list…`, `except`, `joined`, `git_settings` and
    `print_git_settings`, and those that leave the branch, go back and stash.
  - `loop/tasks.sh` has `next_task`, `box`, `is_ticked`, `ticks`, `trailer_of` and `needs_no_test`.
  - `loop/prompt.sh` has `session_text`, `with_links` and `allowed_commands`.

  Verification:
  - `list_committed` and `except` with paths that have spaces and line breaks.
  - `next_task` and `is_ticked` with open and completed tasks.
  - `with_links` with a link to a skill and one to another file.

- [x] T03 — Move the rules for commits and the session

  Requirements: AC-02, AC-09
  Depends on: T02
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `loop/commits.sh` has `check_commit`, `check_protected_files`, `check_box` and
    `check_tests_unchanged`.
  - `loop/session.sh` has `run_session`, `check_session`, `check_branch`, `look_around`, `warn_about`,
    and the functions that save, read and accept the state.

  Verification:
  - `check_box` accepts a commit that ticks the box of its task. It rejects one that ticks another.
  - `save_session`, `replace_recorded` and `recorded` keep values with spaces. The file has the format
    of today.

- [x] T04 — Move the verdict and the checks

  Requirements: AC-02, AC-09
  Depends on: T03
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `loop/verdict.sh` has `judge_red`, the functions that only it uses, `judge_earlier_red`,
    `require_a_test`, `check_fix`, `check_red_of_fix`, `needs_red` and `read_earlier_test_paths`.
  - `loop/checks.sh` has `checks_pass`, `make_report`, `require_passing_tests`, `command_files`,
    `require_same_command` and `list_way`.
  - `judge_earlier_red` returns by itself if the red of the task was already judged in this run.
  - Functions that use local variables of their caller say which.

  Verification:
  - `only_earlier_tests_failed` with an earlier test that failed, a new one, and none.
  - `list_way` with a link that leads to another link.

- [x] T05 — Move recovery and the conditions to start

  Requirements: AC-02, AC-08, AC-09
  Depends on: T04
  Risk: High
  May change: none
  Red exceptions: none

  Expected behavior:
  - `loop/recovery.sh` has the functions about what an earlier run left, from `check_last_session` to
    `reverted_by`.
  - `loop/start.sh` has the functions `require_…` that are left, `read_settings`, `read_test_paths` and
    `fail_at_the_start`.
  - `ralph.sh` has only `main`, `run_task`, `read_arguments` and `usage`.
  - The comment at the top of `ralph.sh` says where the rest is, and how the chain and its rule for
    variables work.

  Verification:
  - `ralph.sh` defines these four functions and no other.
  - `read_test_paths` with a list and with `none`.

- [x] T06 — Name the new files in the documents

  Requirements: AC-07
  Depends on: T05
  Risk: Low
  May change: none
  Red exceptions: none

  Expected behavior:
  - `CLAUDE.md` says what belongs in `scripts/loop/`, and explains the chain and the rule for
    variables. Change these together names the files that have each thing now.
  - `README.md` has `scripts/loop/` under Architecture.
  - The report of the session has the exact text for `PROJECT.md` and for L-003 in `LEARNINGS.md`,
    which it does not change.

  Verification:
  - `tests/text_test.sh`, in one test, because the second half already passes today: both documents name
    `scripts/loop/`, and every path under `scripts/` in `CLAUDE.md` exists.

This task is the last one because `CLAUDE.md` is one of the `Sources`: after it, the loop does not start
until `PROJECT.md` is refreshed and approved again.

## Review fixes

- [x] FIX-001 — Check where the loop declares shared variables

  Finding: R-002
  Severity: P3
  Risk: Low
  Complexity: Medium
  Affected files: `.production-line/check-loop-variables.sh`, `tests/loop_files_test.sh`, `scripts/ralph.sh`
  May change: none
  Red exceptions: none

  Root cause:
  The check runs ShellCheck on each file, but a function's assignment can satisfy its assignment
  analysis without a top-level declaration in that file's source chain. For example, in
  `scripts/loop/session.sh`, `check_session` assigns `commits` and `run_session` reads it. Moving the
  declaration from `session.sh` to `verdict.sh` passes ShellCheck, but loading `session.sh` alone
  leaves the array unbound. ShellCheck also misses reads in some empty-string tests.

  Expected behavior:
  The quality gate reports a shared variable declared above the lowest file that reads it, even
  if a function in that file also assigns it or the read is an empty-string test.

  Proposed correction:
  Add a project check in `.production-line/check-loop-variables.sh` that inspects the loop sources
  without running them. Follow the source chain and compare top-level declarations with reads of
  those shared variables, accounting for function-local variables that reuse a name. Exercise the
  checker from `tests/loop_files_test.sh` so the existing gate runs it on the live tree. Update
  the chain comment in `scripts/ralph.sh` to explain the roles of ShellCheck and the new check.
  New dependencies: none.

  Acceptance criteria:
  - The checker accepts the current declarations and identifies the variable, the declaration
    file, and the lower reader when a declaration is moved too high.
  - The checker covers scalar and array reads, including arithmetic and empty-string tests.
    Comments and independent locals with the same name produce no diagnostics.
  - The chain comment names both checks, and `.production-line/check.sh` passes.

  Regression test:
  In one test in `tests/loop_files_test.sh`, assert that the checker exists and accepts the live
  tree. In separate temporary copies, move `commits` from `session.sh` to `verdict.sh` and
  `ending` from `end.sh` to `process.sh`. Assert that the checker rejects each copy and reports
  its variable and both files. Before the fix, the test fails with an assertion that the checker
  is absent. The isolated ShellCheck probes at `fbe5060` accepted both moves, and Bash
  with `set -u` reported `commits: unbound variable` when loading `session.sh` alone.

- [x] FIX-002 — Document the caller's test paths in end

  Finding: R-003
  Severity: P3
  Risk: Low
  Complexity: Low
  Affected files: `scripts/loop/end.sh`
  May change: none
  Red exceptions: none

  Root cause:
  The comment above `end` omits Bash's dynamic scoping at the warning that reads `tests`.
  `judge_red`, `check_fix` and `judge_red_below` declare `tests` locally and can reach
  `end` through `fail`. `read_earlier_test_paths` fills that local with the test paths
  from before the task. In an isolated probe at `fbe5060`, the warning followed the local
  array when it disagreed with the global array.

  Expected behavior:
  The comment on `end` explains that its warning may read the caller's local `tests` array
  and that the array holds historical test paths.

  Proposed correction:
  Add that explanation to the comment above `end`. New dependencies: none.

  Acceptance criteria:
  - Read the updated comment against `end`, `fail` and the callers of
    `read_earlier_test_paths`. Confirm it explains the local binding and that the paths come
    from before the task, including the possibility of an empty array.
  - Inspect the diff to confirm the change is limited to the comment and run
    `.production-line/check.sh`.

  Regression test:
  none — the correction documents existing behavior. Inspection can verify whether the
  comment accurately explains the caller's local binding and where its value comes from.

- [x] FIX-003 — Read the other forms of declarations, reads and locals

  Finding: R-002
  Severity: P3
  Risk: Low
  Complexity: Medium
  Affected files: `.production-line/check-loop-variables.sh`, `tests/loop_files_test.sh`
  May change: none
  Red exceptions: none

  Root cause:
  `.production-line/check-loop-variables.sh` knows only some textual forms. A top-level declaration
  counts only at the start of a line, with `=`, and only the first name. A bare name counts as a
  read only in `((`, in a subscript or a slice after it, and after `-eq` and the like, not before it.
  Only `local` makes a name local, and only up to the end of its line.

  Expected behavior:
  With the variable declared above the file that reads it, the checker reports:
  - a bare name on the left of an arithmetic comparison in `[[`, as in `[[ v -gt 0 ]]`
  - a bare name as the offset or length of a scalar, as in `${s:v}`
  - a bare name in `let`, as in `let v+1`
  - each declaration on a line, as in `w= v=`
  - a declaration without `=`, as in `declare -a v`

  It reports nothing for a name that `declare` makes local in a function, or a `local` statement
  that goes on to the next line.

  Proposed correction:
  Extend `find_reads`, `add_locals` and the reading of top-level declarations in the checker for
  these forms. A default such as `${v:-x}` or `${v:=x}` is not an offset. New dependencies: none.

  Acceptance criteria:
  - Each form above gives the result under Expected behavior.
  - The checker accepts the live tree, the two moves of the existing test are still reported, and
    `.production-line/check.sh` passes.

  Regression test:
  In one new test in `tests/loop_files_test.sh`, make a chain of two files for each form above, with
  the declaration in `scripts/ralph.sh` and the reader in `scripts/loop/`. Assert exit code 1 with
  the variable and both files for the five reads and declarations, and exit code 0 for the two
  locals. Before the fix, the first of these assertions fails.
