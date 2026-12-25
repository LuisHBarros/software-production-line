#!/usr/bin/env bash
# The red of a task: stage 3 starts, and a fix is accepted, only if the new tests ran and failed.
# red_test.sh has every rule of the verdict. These tests are about what the loop compares, and
# what it does then.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# A session that also writes tests/extra, which passes from the start.
extra_test='write_test; echo good | tee tests/extra >src/extra; commit test'
judged=T01 # the task whose red the test is about

# A project with an earlier test that passes.
red_project() { # [<task or field>…]
  project
  tasks "${@:-T01}"
  echo old | tee "tests/old one" >"src/old one"
  save
}

# The same for FIX-001. src/extra is there without its test, so that a session can add a test
# that passes and change nothing but tests.
fix_project() { # [<task or field>…]
  red_project "${@:-FIX-001}"
  echo good >src/extra
  save
  judged=FIX-001
}

# in_red <code>: runs before the report of each commit that has the test of the task, but not
# its build or fix.
in_red() { on report "[[ ! -e tests/$judged || -e src/$judged ]] || { $1; }"; }

# red_run <number> "<result> <ID>"…: the whole report of this run on the test commit.
red_run() {
  local line
  for line in "${@:2}"; do printf '%s\t%s\n' "${line%% *}" "${line#* }"; done >"$STUB/red $1"
  echo complete >>"$STUB/red $1"
  in_red 'echo run >>"$STUB/runs"
    cp "$STUB/red $(grep -c run "$STUB/runs")" "$PL_TEST_REPORT"; exit'
}

# The same report in both runs.
red_has() { red_run 1 "$@"; red_run 2 "$@"; }

evidence_file() { echo "$(git rev-parse --absolute-git-dir)/production-line-red/f-$1"; }

expect_evidence() { # <task> <text>…
  local file text
  file=$(evidence_file "$1")
  [[ -f $file ]] || fail "the evidence in $file"
  for text in "${@:2}"; do
    grep -qF -- "$text" "$file" || fail "the evidence has: $text"
  done
}

expect_clean() { [[ -z $(git status --porcelain) ]] || fail "a clean working tree"; }

expect_accepted() { # [<sessions>]
  expect_done
  expect_sessions "${1:-T01 test,T01 build}"
  expect_evidence T01
  expect_out "production-line-red/f-T01"
  expect_clean
}

# Stage 3 did not start. The last line and the evidence have these texts.
expect_rejected() { # <text>…
  local text
  expect_failed "T01 2-test" "red is not valid: "
  for text in "$@"; do
    [[ $(last_line) == *"$text"* ]] || fail "the reason in the last line: $text"
  done
  expect_sessions "T01 test"
  expect_evidence T01 "$@"
  expect_out "production-line-red/f-T01"
  expect_clean
}

expect_branch() { [[ $(git branch --show-current) == feature/x ]] || fail "the branch feature/x"; }

expect_fix_accepted() { # <text in the evidence>…
  expect_done
  expect_sessions "FIX-001 fix"
  expect_evidence FIX-001 $'failed\ttests/FIX-001' "$@"
  expect_out "production-line-red/f-FIX-001"
  expect_clean
  expect_branch
}

# The loop did not go on after the fix, and is back on its branch.
expect_fix_failed() { # <reason>
  expect_failed "FIX-001 6-fix-execution" "$1"
  expect_sessions "FIX-001 fix"
  expect_clean
  expect_branch
}

# The last line and the evidence have these texts.
expect_fix_rejected() { # <text>…
  local text
  expect_fix_failed "red is not valid: "
  for text in "$@"; do
    [[ $(last_line) == *"$text"* ]] || fail "the reason in the last line: $text"
  done
  expect_evidence FIX-001 "$@"
  expect_out "production-line-red/f-FIX-001"
}

expect_same_last_line() { # <line>
  [[ $(last_line) == "$1" ]] || fail "the same last line as before: $1"
}

# A commit of a person on top, which has nothing to do with the task.
commit_a_note() {
  echo note >>README.md
  git add README.md
  git commit -qm "docs: a note"
}

# --- The verdict

test_accepts_new_and_changed_tests_that_fail() {
  local before
  red_project
  before=$(git rev-parse --short HEAD)
  on test 'write_test; echo new >"tests/old one"; commit test'
  on build 'implement; cp "tests/old one" "src/old one"; tick; commit build'
  ralph "$feature"
  expect_accepted
  # Both commits and both reports.
  expect_evidence T01 "$before" "$(git rev-parse --short HEAD~1)" \
    $'passed\ttests/old one' $'failed\ttests/old one' $'failed\ttests/T01'
}

test_judges_each_task() {
  red_project T01 T02
  ralph "$feature"
  expect_accepted "T01 test,T01 build,T02 test,T02 build"
  # Before T02 the test of T01 passed.
  expect_evidence T02 "$(git rev-parse --short HEAD~2)" "$(git rev-parse --short HEAD~1)" \
    $'passed\ttests/T01' $'failed\ttests/T02'
}

# The check fails, but not because of a test. For example, lint does not like the change.
test_rejects_red_if_only_something_else_fails() {
  red_project
  on test 'useless_test; commit test'
  on check '[[ ! -s tests/.keep ]] || { echo "lint: tests/.keep"; exit 1; }'
  ralph "$feature"
  expect_rejected
}

test_rejects_a_test_that_could_not_run() {
  red_project
  red_has "passed always passes" "passed tests/old one" "failed tests/T01" "error tests/bad file"
  ralph "$feature"
  expect_rejected "tests/bad file"
}

test_rejects_a_new_test_that_is_skipped() {
  red_project
  red_has "passed always passes" "passed tests/old one" "failed tests/T01" "skipped tests/slow"
  ralph "$feature"
  expect_rejected "tests/slow"
}

test_rejects_an_earlier_test_that_becomes_skipped() {
  red_project
  red_has "passed always passes" "skipped tests/old one" "failed tests/T01"
  ralph "$feature"
  expect_rejected "tests/old one"
}

test_names_the_commits_the_reports_and_every_reason() {
  local before
  red_project
  before=$(git rev-parse --short HEAD)
  on test 'git rm -q "tests/old one"; '"$extra_test"
  ralph "$feature"
  expect_rejected "tests/old one" "tests/extra"
  expect_evidence T01 "$before" "$(git rev-parse --short HEAD)" \
    $'passed\ttests/old one' $'failed\ttests/T01' $'passed\ttests/extra'
}

# The comparison starts before the first commit of the session.
test_judges_all_commits_of_the_session() {
  red_project
  on test 'echo good | tee tests/extra >src/extra; commit test; write_test; commit test'
  ralph "$feature"
  expect_rejected "tests/extra"
}

# Nothing tells the tests from the code, but the report does.
test_judges_red_without_test_paths() {
  red_project
  set_to "Test paths: none"
  save
  on test "$extra_test"
  ralph "$feature"
  expect_rejected "tests/extra"
}

# The check does not notice what the build broke, but the next task cannot start from there.
test_rejects_red_if_a_test_fails_before_the_change() {
  red_project T01 T02
  on report '[[ ! -e src/T01 ]] ||
    { printf "failed\tbroken\ncomplete\n" >"$PL_TEST_REPORT"; exit; }'
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED "
  [[ $(last_line) == *"before the change"*broken* ]] || fail "the test in the last line"
  ! grep -q "T02 build" "$STUB/sessions" || fail "no build of T02"
}

# --- Two runs on the test commit

flaky() { # <first result> <second result> <ID>
  red_project
  red_run 1 "failed tests/T01" "passed tests/old one" "passed always passes" "$1 $3"
  red_run 2 "failed tests/T01" "passed tests/old one" "passed always passes" "$2 $3"
  ralph "$feature"
  expect_rejected "$3"
}

test_rejects_a_new_test_that_fails_only_the_first_time() { flaky failed passed tests/flaky; }
test_rejects_a_new_test_that_fails_only_the_second_time() { flaky passed failed tests/flaky; }

# Each run would be a valid red by itself.
test_rejects_an_earlier_test_that_fails_only_once() {
  red_project
  red_run 1 "failed tests/T01" "failed tests/old one" "passed always passes"
  red_run 2 "failed tests/T01" "passed tests/old one" "passed always passes"
  ralph "$feature"
  expect_rejected "tests/old one"
}

test_the_order_of_the_two_runs_does_not_matter() {
  red_project
  red_run 1 "failed tests/T01" "passed tests/old one" "passed always passes"
  red_run 2 "passed always passes" "failed tests/T01" "passed tests/old one"
  ralph "$feature"
  expect_accepted
}

# --- A report that says nothing about the tests

test_rejects_a_report_that_is_not_valid() {
  red_project
  in_red 'exit'
  ralph "$feature"
  expect_failed "T01 2-test" "the test report is not valid: "
  expect_sessions "T01 test"
}

test_rejects_a_report_that_takes_too_long() {
  red_project
  set_to "Check timeout: 2s"
  save
  in_red 'sleep 30'
  ralph "$feature"
  expect_failed "T01 2-test" "the test report took longer than 2s"
  expect_sessions "T01 test"
}

test_rejects_a_report_that_changes_tracked_files() {
  red_project
  in_red 'echo formatted >"src/old one"'
  ralph "$feature"
  expect_failed "T01 2-test" "src/old one"
  expect_sessions "T01 test"
}

# --- Red exceptions

test_accepts_the_exceptions_of_the_task() {
  red_project T01 $'Red exceptions:\n  - tests/old one\n  - tests/extra'
  on test 'git rm -q "tests/old one"; '"$extra_test"
  ralph "$feature"
  expect_accepted
}

test_does_not_take_the_exceptions_of_another_task() {
  red_project T01 "Red exceptions: none" T02 $'Red exceptions:\n  - tests/extra'
  on test "$extra_test"
  ralph "$feature"
  expect_rejected "tests/extra"
}

test_an_exception_can_have_any_characters() {
  red_project T01 $'Red exceptions:\n  - tests/a  `b`, c: *'
  on test 'write_test; echo good | tee "tests/a  \`b\`, c: *" >"src/a  \`b\`, c: *"; commit test'
  ralph "$feature"
  expect_accepted
}

test_an_exception_is_compared_exactly() {
  red_project T01 $'Red exceptions:\n  - tests/a b\n  - `tests/c`'
  on test 'write_test; for name in "a  b" c; do echo good | tee "tests/$name" >"src/$name"; done
    commit test'
  ralph "$feature"
  expect_rejected "tests/a  b" "tests/c"
}

# names_only <field of the task> <ID that it names> <ID that differs in spaces>: a new test that
# passes is accepted only with the first ID.
names_only() {
  local id
  for id in "$3" "$2"; do
    rm -rf "$T/project" "$T/stub"
    cd "$T"
    red_project T01 "$1"
    red_has "passed always passes" "passed tests/old one" "failed tests/T01" "passed $id"
    ralph "$feature"
    if [[ $id == "$2" ]]; then expect_accepted; else expect_rejected "$id"; fi
  done
}

test_an_exception_keeps_the_spaces_after_the_id() {
  names_only $'Red exceptions:\n  - tests/extra  ' "tests/extra  " "tests/extra"
}

test_an_exception_keeps_the_spaces_before_the_id() {
  names_only $'Red exceptions:\n  -   tests/extra' "  tests/extra" "tests/extra"
}

test_an_exception_on_the_line_of_the_field_keeps_its_spaces() {
  names_only "Red exceptions:   tests/extra  " "  tests/extra  " "tests/extra"
}

# Only the exceptions that a person approved before the session count. With a new one, the task
# has to start again.
test_an_exception_does_not_change_an_earlier_red() {
  red_project
  on test "$extra_test"
  ralph "$feature"
  expect_rejected "tests/extra"
  tasks T01 $'Red exceptions:\n  - tests/extra'
  git commit -qam "allow tests/extra"
  ralph "$feature"
  expect_rejected "tests/extra"

  git revert --no-edit HEAD~1
  ralph "$feature"
  expect_accepted "T01 test,T01 test,T01 build"
}

# --- The evidence

test_the_evidence_has_no_output_of_the_tests() {
  local session
  for session in 'write_test; commit test' "$extra_test"; do
    rm -rf "$T/project" "$T/stub"
    cd "$T"
    red_project
    on test "$session"
    on check 'echo "password 123"'
    on report 'echo "password 123"; echo "password 123" >&2'
    ralph "$feature"
    expect_evidence T01 tests/T01
    ! grep -q password "$(evidence_file T01)" || fail "no output of the tests in the evidence"
  done
}

test_the_evidence_is_in_the_git_directory_of_the_worktree() {
  red_project
  git worktree add -q -b other "$T/other"
  cd "$T/other"
  ralph "$feature"
  expect_accepted
  [[ ! -e $T/project/.git/production-line-red ]] || fail "nothing for the main worktree"
}

# --- After an interruption

test_a_rejected_red_stays() {
  local first
  red_project
  on test "$extra_test"
  ralph "$feature"
  expect_rejected "tests/extra"
  first=$(last_line)

  # The verdict comes from the commits, and replaces what is in the file.
  echo "red is valid" >"$(evidence_file T01)"
  ralph "$feature"
  expect_rejected "tests/extra"
  [[ $(last_line) == "$first" ]] || fail "the same last line as before: $first"
  ! grep -q "red is valid" "$(evidence_file T01)" || fail "new evidence"

  rm .git/production-line.*
  ralph "$feature"
  expect_rejected "tests/extra"
  [[ $(last_line) == "$first" ]] || fail "the same last line without the state file: $first"
}

test_judges_red_after_a_kill_before_the_verdict() {
  red_project
  on test "$extra_test; kill_loop"
  ralph "$feature"
  expect_code 137
  ralph "$feature"
  expect_rejected "tests/extra"
}

# The trailer of the last commit says that the build has started.
test_judges_red_below_another_trailer() {
  red_project
  on test "$extra_test; echo more >src/more; commit build; kill_loop"
  ralph "$feature"
  expect_code 137
  ralph "$feature"
  expect_rejected "tests/extra"
  ralph "$feature"
  expect_rejected "tests/extra"
}

test_goes_on_after_a_kill_during_the_verdict() {
  red_project
  in_red 'touch "$STUB/reached"; kill_loop'
  ralph "$feature"
  expect_code 137
  [[ -e $STUB/reached ]] || fail "a report of the test commit"
  on report ''
  ralph "$feature"
  expect_accepted
}

test_goes_on_after_a_kill_after_the_verdict() {
  local build
  red_project
  build=$(<"$STUB/build")
  on build 'kill_loop'
  ralph "$feature"
  expect_code 137
  expect_evidence T01 $'failed\ttests/T01'
  rm "$(evidence_file T01)"
  on build "$build"
  ralph "$feature"
  expect_accepted "T01 test,T01 build,T01 build"
}

# The commit on top is not a part of the red.
test_judges_the_test_commit_below_a_commit_of_a_person() {
  local commit build
  red_project
  build=$(<"$STUB/build")
  on build 'exit 3'
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  expect_evidence T01
  rm "$(evidence_file T01)"
  commit=$(git rev-parse --short HEAD)
  echo good | tee tests/other >src/other
  git add tests src
  git commit -qm "a test of a person"
  on build "$build"
  ralph "$feature"
  expect_accepted "T01 test,T01 build,T01 build"
  expect_evidence T01 "$commit"
  ! grep -q tests/other "$(evidence_file T01)" || fail "only the tests of the test commit"
}

# The second run needs the report from before the tests, and is interrupted while it makes it.
test_goes_back_to_the_branch_after_a_signal() {
  local commit
  red_project
  on test 'write_test; commit test; kill_loop'
  ralph "$feature"
  expect_code 137
  commit=$(git rev-parse HEAD)
  on report '[[ -e tests/T01 ]] || { kill -TERM "$(<"$STUB/pid")"; sleep 5; }'
  ralph "$feature"
  expect_code 1
  [[ $(last_line) == "ralph: FAILED "*": interrupted" ]] || fail "interrupted in the last line"
  expect_branch
  [[ $(git rev-parse HEAD) == "$commit" ]] || fail "the same commit"
  expect_clean

  on report ''
  ralph "$feature"
  expect_accepted
  expect_branch
}

# --- A commit of stage 2 without its trailer. A later run could not tell it from the commit of a
# person, and would not judge it.

no_trailer='git add src tests; git commit -qm "more work"'

rejects_the_commit() { # <revision> <code of the session>
  red_project
  on test "$2"
  ralph "$feature"
  expect_rejected "$(git rev-parse --short "$1")"
}

test_rejects_tests_without_a_trailer() { rejects_the_commit HEAD "write_test; $no_trailer"; }
test_rejects_a_commit_without_a_trailer_after_the_tests() {
  rejects_the_commit HEAD "write_test; commit test; echo more >src/more; $no_trailer"
}
test_rejects_a_commit_without_a_trailer_before_the_tests() {
  rejects_the_commit HEAD~1 "echo more >src/more; $no_trailer; write_test; commit test"
}
test_rejects_a_commit_with_the_trailer_of_another_stage() {
  rejects_the_commit HEAD 'write_test; commit test; echo more >src/more; commit build'
}

extra_without_a_trailer="write_test; commit test
  echo good | tee tests/extra >src/extra; $no_trailer"

test_a_commit_on_top_does_not_accept_a_commit_without_a_trailer() {
  local commit first
  red_project
  on test "$extra_without_a_trailer"
  ralph "$feature"
  expect_rejected "tests/extra"
  commit=$(git rev-parse --short HEAD)
  first=$(last_line)
  ralph "$feature"
  expect_rejected "tests/extra"
  expect_same_last_line "$first"
  for _ in 1 2; do
    commit_a_note
    ralph "$feature"
    expect_rejected "$commit" "tests/extra"
    expect_same_last_line "$first"
  done

  git revert --no-edit HEAD~2 HEAD~3
  on test 'write_test; commit test'
  ralph "$feature"
  expect_accepted "T01 test,T01 test,T01 build"
}

# The commit on top says that the person has seen how the session ended, not that red is valid.
test_a_failed_session_does_not_hide_a_commit_without_a_trailer() {
  local commit
  red_project
  on test "$extra_without_a_trailer; exit 3"
  ralph "$feature"
  expect_failed "T01 2-test" "the session failed (exit 3)"
  commit=$(git rev-parse --short HEAD)
  commit_a_note
  ralph "$feature"
  expect_rejected "$commit"
}

# The person takes back only the commit without the trailer. The red of the other one is valid.
goes_on_after() { # <what the person does>
  red_project
  on test "write_test; commit test; echo more >src/more; $no_trailer"
  ralph "$feature"
  expect_rejected "$(git rev-parse --short HEAD)"
  eval "$1"
  ralph "$feature"
  expect_accepted
}

test_goes_on_after_the_commit_without_a_trailer_is_reverted() {
  goes_on_after 'git revert --no-edit HEAD'
}
test_goes_on_after_the_commit_without_a_trailer_is_removed() {
  goes_on_after 'git reset -q --hard HEAD~1'
}

# After a kill the loop cannot tell who made a commit without a trailer. One that changes a test
# can have an effect on the verdict.
killed_with_a_test_without_a_trailer="useless_test; commit test; write_test; $no_trailer; kill_loop"

test_every_run_after_a_kill_names_a_test_without_a_trailer() {
  local commit first
  red_project
  on test "$killed_with_a_test_without_a_trailer"
  on build 'exit 3'
  ralph "$feature"
  expect_code 137
  commit=$(git rev-parse --short HEAD)
  ralph "$feature"
  expect_rejected "$commit"
  first=$(last_line)
  ralph "$feature"
  expect_rejected "$commit"
  expect_same_last_line "$first"
}

# The note of a person does not count, also after the other commit is reverted.
test_goes_on_after_a_revert_below_a_note_of_a_person() {
  red_project
  on test "$killed_with_a_test_without_a_trailer"
  ralph "$feature"
  expect_code 137
  commit_a_note
  on test 'write_test; commit test'
  ralph "$feature"
  expect_rejected "$(git rev-parse --short HEAD~1)"
  [[ $(last_line) != *"$(git rev-parse --short HEAD) "* ]] || fail "no reason about the note"
  git revert --no-edit HEAD~1
  # What is left is the test that no check notices.
  ralph "$feature"
  expect_failed "T01 2-test" "the checks pass without the implementation"
}

# Nothing shows that a commit on top changes no test.
test_leaves_no_commit_out_without_test_paths() {
  red_project
  set_to "Test paths: none"
  save
  on test 'write_test; commit test; kill_loop'
  ralph "$feature"
  expect_code 137
  commit_a_note
  ralph "$feature"
  expect_rejected "$(git rev-parse --short HEAD)"
}

# A later edit of Test paths does not change which commits are judged, or how.
test_narrower_test_paths_do_not_hide_a_commit_of_a_killed_session() {
  local first
  red_project
  on test "$extra_without_a_trailer; kill_loop"
  ralph "$feature"
  expect_code 137
  ralph "$feature"
  expect_rejected "tests/extra"
  first=$(last_line)

  set_to "Test paths: tests/T01"
  git commit -qam "docs: narrow the test paths"
  ralph "$feature"
  expect_rejected "tests/extra"
  expect_same_last_line "$first"

  # After a revert of the commits of the task, the test paths of today count.
  git revert --no-edit HEAD~1 HEAD~2
  on test 'write_test; commit test'
  ralph "$feature"
  expect_accepted "T01 test,T01 test,T01 build"
}

test_no_test_paths_later_do_not_accept_a_red_without_a_test() {
  red_project
  on test 'echo broken >"src/old one"; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "no commit changes a test"

  set_to "Test paths: none"
  git commit -qam "docs: no test paths"
  ralph "$feature"
  expect_failed "T01 2-test" "no commit changes a test"
  expect_sessions "T01 test"
}

# --- The regression test of a fix

extra_fix='write_test; cp src/extra tests/extra; commit test; implement; tick; commit fix'

test_accepts_a_regression_test_that_fails() {
  local before
  fix_project
  before=$(git rev-parse --short HEAD)
  on fix 'write_test; echo new >"tests/old one"; commit test
    implement; cp "tests/old one" "src/old one"; tick; commit fix'
  ralph "$feature"
  expect_fix_accepted "$before" "$(git rev-parse --short HEAD~1)" \
    $'passed\ttests/old one' $'failed\ttests/old one'
}

test_judges_a_fix_between_other_tasks() {
  fix_project T01 FIX-001 T02
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,FIX-001 fix,T02 test,T02 build"
  expect_evidence FIX-001 $'passed\ttests/T01' $'failed\ttests/FIX-001'
  expect_evidence T02 $'passed\ttests/FIX-001' $'failed\ttests/T02'
}

test_rejects_a_fix_with_a_new_test_that_passes() {
  fix_project FIX-001 T02
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

test_rejects_a_fix_if_only_something_else_fails() {
  fix_project
  on fix 'useless_test; commit test; echo fixed >src/fixed; tick; commit fix'
  on check '[[ ! -s tests/.keep || -e src/fixed ]] || { echo "lint: tests/.keep"; exit 1; }'
  ralph "$feature"
  expect_fix_rejected
}

test_rejects_a_fix_with_a_test_that_could_not_run() {
  fix_project
  red_has "passed always passes" "passed tests/old one" "failed tests/FIX-001" \
    "error tests/bad file"
  ralph "$feature"
  expect_fix_rejected "tests/bad file"
}

test_rejects_a_fix_with_a_new_test_that_is_skipped() {
  fix_project
  red_has "passed always passes" "passed tests/old one" "failed tests/FIX-001" \
    "skipped tests/slow"
  ralph "$feature"
  expect_fix_rejected "tests/slow"
}

# Each run would be a valid red by itself.
test_rejects_a_fix_with_a_flaky_test() {
  fix_project
  red_run 1 "failed tests/FIX-001" "failed tests/old one" "passed always passes"
  red_run 2 "failed tests/FIX-001" "passed tests/old one" "passed always passes"
  ralph "$feature"
  expect_fix_rejected "tests/old one"
}

# The comparison starts before the first commit of the task, and ends at the last test commit.
test_judges_all_test_commits_of_a_fix() {
  fix_project
  on fix 'cp src/extra tests/extra; commit test; write_test; commit test
    implement; tick; commit fix'
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

test_accepts_the_exceptions_of_a_fix() {
  fix_project FIX-001 $'Red exceptions:\n  - tests/extra'
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_accepted $'passed\ttests/extra'
}

# Only the first of these two has a regression test.
test_does_not_judge_a_fix_that_needs_no_test() {
  fix_project FIX-001 FIX-002 "Regression test: none — only the text of a message changes"
  on fix 'if [[ $id == FIX-001 ]]; then write_test; commit test; implement
    else cp src/extra tests/extra; fi; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,FIX-002 fix"
  expect_evidence FIX-001 $'failed\ttests/FIX-001'
  [[ ! -e $(evidence_file FIX-002) ]] || fail "no evidence for FIX-002"
  expect_no_out "production-line-red/f-FIX-002"
}

# The check does not notice what T01 broke.
test_rejects_a_fix_if_a_test_fails_before_it() {
  fix_project T01 FIX-001
  on report '[[ ! -e src/T01 ]] ||
    { printf "failed\tbroken\ncomplete\n" >"$PL_TEST_REPORT"; exit; }'
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED "
  [[ $(last_line) == *"before the change"*broken* ]] || fail "the test in the last line"
  expect_branch
}

test_goes_back_to_the_branch_after_an_invalid_report_of_a_fix() {
  fix_project
  in_red 'exit'
  ralph "$feature"
  expect_fix_failed "the test report is not valid: "
}

test_goes_back_to_the_branch_after_a_slow_report_of_a_fix() {
  fix_project
  set_to "Check timeout: 2s"
  save
  in_red 'sleep 30'
  ralph "$feature"
  expect_fix_failed "the test report took longer than 2s"
}

test_goes_back_to_the_branch_after_a_signal_in_a_fix() {
  fix_project
  in_red 'kill -TERM "$(<"$STUB/pid")"; sleep 5'
  ralph "$feature"
  expect_fix_failed "interrupted"
  [[ $(git log -1 --format=%s) == "fix: FIX-001" ]] || fail "the commits of the session"

  on report ''
  ralph "$feature"
  expect_fix_accepted
}

expect_state() { # <entry>: the state file of the session has it
  local file
  for file in .git/production-line.*; do
    [[ $file == *.lock ]] || ! grep -qxF -- "$1" < <(tr '\0' '\n' <"$file") || return 0
  done
  fail "the state has: $1"
}

# expect_stash <file> <line>: the only stash has this change, and no file that Git did not track.
expect_stash() {
  [[ $(git stash list | wc -l) == 1 ]] || fail "one stash"
  [[ $(git stash show --name-only 'stash@{0}') == "$1" ]] || fail "only $1 in the stash"
  [[ $(git stash show -p 'stash@{0}') == *$'\n'"+$2"* ]] || fail "the change in the stash"
  ! git rev-parse -q --verify 'stash@{0}^3' >/dev/null || fail "no new files in the stash"
  expect_out "$(git rev-parse --short 'stash@{0}')"
}

# The file differs on the branch, where its box is ticked, so Git cannot switch with the change.
# The test commit must not pass for the end of the session: its box is open.
test_remembers_the_fix_if_the_report_changes_a_file_of_the_branch() {
  local fix
  fix_project FIX-001 T02
  on fix "$extra_fix"
  in_red 'echo "a line of the report" >>"$feature/TASKS.md"; echo kept >src/stray'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "the test report changes tracked files: "
  [[ -f src/stray ]] || fail "the file that Git does not track"
  rm src/stray
  fix=$(git rev-parse HEAD)
  expect_fix_failed "the test report changes tracked files: "
  expect_state "ended=$fix"
  expect_stash "$feature/TASKS.md" "a line of the report"

  on report ''
  commit_a_note
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

# Git could switch with this change, but it does not belong to the branch.
test_stashes_what_the_checks_change_on_a_test_commit() {
  fix_project
  on check '[[ ! -e tests/FIX-001 || -e src/FIX-001 ]] || echo "a line of the check" >>gates.conf'
  ralph "$feature"
  expect_fix_failed "the checks change tracked files: gates.conf"
  expect_stash gates.conf "a line of the check"
}

test_remembers_the_fix_if_a_new_file_blocks_the_way_back() {
  local fix
  fix_project FIX-001 T02
  on fix "$extra_fix"
  in_red 'echo blocks >src/FIX-001'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "git switch feature/x failed"
  expect_out "HEAD is still on an older commit"
  [[ $(<src/FIX-001) == blocks ]] || fail "the new file"
  fix=$(git rev-parse feature/x)
  expect_state "ended=$fix"
  expect_state "ended_on=feature/x"

  rm src/FIX-001
  git switch -q feature/x
  on report ''
  commit_a_note
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  expect_sessions "FIX-001 fix"
}

# The loop made no stash, is still on the test commit and remembers where the fix ended.
expect_no_stash() {
  local fix
  expect_failed "FIX-001 6-fix-execution" "change"
  expect_sessions "FIX-001 fix"
  expect_out "cannot stash the changes to tracked files"
  expect_out "HEAD is still on an older commit. To go back: git switch feature/x"
  [[ -z $(git stash list) ]] || fail "no stash"
  fix=$(git rev-parse feature/x)
  [[ $(git rev-parse HEAD) != "$fix" ]] || fail "HEAD on an older commit"
  expect_state "ended=$fix"
  expect_state "ended_on=feature/x"
}

# A stash would put the tracked file back, and remove the directory and what is in it.
test_keeps_a_directory_that_replaces_a_tracked_file() {
  fix_project
  on check '[[ ! -e tests/FIX-001 || -e src/FIX-001 ]] ||
    { rm gates.conf; mkdir gates.conf; echo kept >gates.conf/new; }'
  ralph "$feature"
  [[ $(cat gates.conf/new) == kept ]] || fail "the new file"
  expect_no_stash
}

test_keeps_an_ignored_file_in_a_directory_that_replaces_a_tracked_file() {
  fix_project
  echo new >>.git/info/exclude
  in_red 'rm gates.conf; mkdir gates.conf; echo kept >gates.conf/new'
  ralph "$feature"
  [[ $(cat gates.conf/new) == kept ]] || fail "the ignored file"
  expect_no_stash
}

test_keeps_a_file_that_replaces_a_tracked_directory() {
  fix_project
  mkdir -p lib/deep
  echo one >lib/deep/one
  save
  on check '[[ ! -e tests/FIX-001 || -e src/FIX-001 ]] || { rm -r lib; echo kept >lib; }'
  ralph "$feature"
  [[ -f lib && $(cat lib) == kept ]] || fail "the new file"
  expect_no_stash
}

# Git does not track the link, and a stash would put the directory back in its place.
test_keeps_a_link_that_replaces_a_tracked_directory() {
  fix_project
  mkdir lib
  echo one >lib/one
  save
  on check '[[ ! -e tests/FIX-001 || -e src/FIX-001 ]] || { rm -r lib; ln -s src lib; }'
  ralph "$feature"
  [[ -L lib ]] || fail "the link"
  expect_no_stash
}

# No trap runs, so a person has to go back to the branch.
test_judges_a_fix_after_a_kill_during_the_verdict() {
  fix_project
  on fix "$extra_fix"
  in_red 'touch "$STUB/reached"; kill_loop'
  ralph "$feature"
  expect_code 137
  [[ -e $STUB/reached ]] || fail "a report of the test commit"
  git switch -q feature/x
  on report ''
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

test_judges_a_fix_after_a_kill_before_the_verdict() {
  fix_project
  on fix "$extra_fix; kill_loop"
  ralph "$feature"
  expect_code 137
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

# The second session only commits the fix.
test_judges_the_regression_test_of_an_earlier_session() {
  local before
  fix_project
  before=$(git rev-parse --short HEAD)
  on fix 'write_test; cp src/extra tests/extra; commit test; kill_loop'
  ralph "$feature"
  expect_code 137
  : >"$STUB/sessions"
  on fix 'implement; tick; commit fix'
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  expect_evidence FIX-001 "$before" "$(git rev-parse --short HEAD~1)"
}

test_a_rejected_fix_stays() {
  local first
  fix_project FIX-001 T02
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  first=$(last_line)

  # The verdict comes from the commits, and replaces what is in the file.
  echo "red is valid" >"$(evidence_file FIX-001)"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  [[ $(last_line) == "$first" ]] || fail "the same last line as before: $first"
  ! grep -q "red is valid" "$(evidence_file FIX-001)" || fail "new evidence"

  rm .git/production-line.*
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  [[ $(last_line) == "$first" ]] || fail "the same last line without the state file: $first"
}

# A commit on top does not accept a rejected fix, although its box is ticked. T02 does not start.
fix_stays_rejected() { # <reason>
  local first
  expect_fix_failed "$1"
  first=$(last_line)
  for _ in 1 2; do
    commit_a_note
    ralph "$feature"
    expect_fix_failed "$1"
    expect_same_last_line "$first"
  done
}

fix_starts_again_after() { # <what the person does with the two commits below the two notes>
  fix_project FIX-001 T02
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  fix_stays_rejected "tests/extra"

  eval "$1"
  on fix 'write_test; commit test; implement; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,FIX-001 fix,T02 test,T02 build"
  expect_evidence FIX-001 "red is valid" $'failed\ttests/FIX-001'
}

test_a_rejected_fix_starts_again_after_a_revert() {
  fix_starts_again_after 'git revert --no-edit HEAD~2 HEAD~3'
}
test_a_rejected_fix_starts_again_after_its_commits_are_removed() {
  fix_starts_again_after 'git rebase -q --onto HEAD~4 HEAD~2'
}

test_a_commit_on_top_does_not_accept_a_useless_regression_test() {
  fix_project FIX-001 T02
  on fix 'useless_test; commit test; echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  fix_stays_rejected "the checks pass on the test commit"
}

test_a_commit_on_top_does_not_accept_a_fix_without_a_valid_report() {
  fix_project FIX-001 T02
  in_red 'exit'
  ralph "$feature"
  fix_stays_rejected "the test report is not valid: "
}

# A later edit of the settings or of the task does not lift a rejection. After a revert of the
# fix it counts, and the task starts again.
stays_rejected_after() { # <what the person changes>
  local first
  fix_project FIX-001 T02
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  first=$(last_line)

  eval "$1"
  git commit -qam "docs: an exemption"
  ralph "$feature"
  expect_fix_rejected "tests/extra"
  expect_same_last_line "$first"

  git revert --no-edit HEAD~1 HEAD~2
  on fix 'write_test; commit test; implement; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,FIX-001 fix,T02 test,T02 build"
}

test_a_rejected_fix_stays_without_test_paths() {
  stays_rejected_after 'set_to "Test paths: none"'
}

test_a_rejected_fix_stays_if_the_task_needs_no_test_later() {
  stays_rejected_after \
    'sed -i "s/Regression test: .*/Regression test: none — covered elsewhere/" "$feature/TASKS.md"'
}

# The old tree may have a perfectly readable but inactive PROJECT.md at the new location.
moved_settings() { # <killed / ordinary / fix> <keep / revert>
  local first paths=none start
  case $1 in
    killed) red_project; on test "$extra_without_a_trailer; kill_loop"; paths=tests/T01 ;;
    ordinary) red_project; on test 'echo broken >"src/old one"; commit test' ;;
    fix) fix_project FIX-001 T02; on fix "$extra_fix" ;;
  esac
  mkdir docs
  if [[ $2 == keep ]]; then
    sed "s|^- Test paths: .*|- Test paths: $paths|" "$home/PROJECT.md" >docs/PROJECT.md
    save
  fi
  start=$(git rev-parse HEAD)
  ralph "$feature"
  if [[ $1 == killed ]]; then
    expect_code 137
    ralph "$feature"
  fi
  case $1 in
    killed) expect_rejected "$(git rev-parse --short HEAD)" tests/extra ;;
    ordinary) expect_failed "T01 2-test" "no commit changes a test" ;;
    fix) expect_fix_rejected tests/extra ;;
  esac
  first=$(last_line)
  if [[ $2 == revert ]]; then
    git revert --no-edit "$start..HEAD"
    on test 'write_test; commit test'
    on fix 'write_test; commit test; implement; tick; commit fix'
  fi
  git mv -f "$home/PROJECT.md" docs/PROJECT.md
  git commit -qm "move the active settings"
  ralph "$feature"
  if [[ $2 == revert ]]; then
    expect_done
    if [[ $1 == fix ]]; then expect_sessions "FIX-001 fix,FIX-001 fix,T02 test,T02 build"
    else expect_sessions "T01 test,T01 test,T01 build"; fi
  else
    expect_code 1
    expect_same_last_line "$first"
    if [[ $1 == fix ]]; then expect_sessions "FIX-001 fix"; else expect_sessions "T01 test"; fi
  fi
}

test_moving_settings_preserves_a_killed_test_rejection() { moved_settings killed keep; }
test_moving_settings_preserves_a_missing_test_rejection() { moved_settings ordinary keep; }
test_moving_settings_preserves_a_fix_rejection() { moved_settings fix keep; }
test_moving_settings_after_reverting_a_killed_test() { moved_settings killed revert; }
test_moving_settings_after_reverting_a_test() { moved_settings ordinary revert; }
test_moving_settings_after_reverting_a_fix() { moved_settings fix revert; }

test_a_rejected_fix_stays_if_the_earlier_settings_cannot_be_read() {
  fix_project FIX-001 T02
  on fix "$extra_fix"
  ralph "$feature"
  expect_fix_rejected "tests/extra"

  set_to "Test paths: none"
  mkdir -p docs
  git mv "$home/PROJECT.md" docs/PROJECT.md
  git commit -qam "docs: move the project file"
  ralph "$feature"
  expect_fix_failed "red is not valid: cannot read "
}

# The session failed after its fix, so a later run looks at its commits.
test_a_later_edit_does_not_judge_a_fix_that_was_exempt() {
  fix_project FIX-001 "Regression test: none — only the text of a message changes" T02
  on fix 'echo fixed >src/fixed; tick; commit fix; exit 3'
  ralph "$feature"
  expect_code 1

  sed -i "s/Regression test: .*/Regression test: it fails before the fix/" "$feature/TASKS.md"
  git commit -qam "docs: ask for a regression test"
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,T02 test,T02 build"
}

# The test commit is from an earlier session, which failed before the fix.
test_no_test_paths_later_do_not_accept_the_fix_after_an_earlier_session() {
  fix_project FIX-001 T02
  on fix 'write_test; cp src/extra tests/extra; commit test; exit 3'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "the session failed (exit 3)"

  set_to "Test paths: none"
  git commit -qam "docs: no test paths"
  on fix 'implement; tick; commit fix'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "red is not valid: "
  expect_sessions "FIX-001 fix,FIX-001 fix"
}

# The fix commits a file that Git ignores. On the test commit, the report puts something of the
# person at its path, and the way back to the branch must not replace it.
keeps_ignored_on_the_way_back() { # <path that the fix adds> <code of the report> <file to keep>
  local fix
  fix_project FIX-001 T02
  echo /src/kept >>.git/info/exclude
  on fix "write_test; cp src/extra tests/extra; commit test; implement; tick
    mkdir -p src/kept; rmdir src/kept; mkdir -p \"\$(dirname $1)\"; echo branch >$1
    git add -f $1; commit fix"
  in_red "$2"
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" ""
  [[ $(cat "$3") == private ]] || fail "the ignored file $3"
  expect_out "HEAD is still on an older commit. To go back: git switch feature/x"
  fix=$(git rev-parse feature/x)
  expect_state "ended=$fix"

  rm -rf src/kept
  git switch -q feature/x
  on report ''
  commit_a_note
  ralph "$feature"
  expect_fix_rejected "tests/extra"
}

test_keeps_an_ignored_file_that_the_branch_has() {
  keeps_ignored_on_the_way_back src/kept 'echo private >src/kept' src/kept
}
test_keeps_an_ignored_file_if_the_report_also_changes_a_tracked_file() {
  keeps_ignored_on_the_way_back src/kept \
    'echo private >src/kept; echo line >>"$feature/TASKS.md"' src/kept
}
test_keeps_an_ignored_directory_where_the_branch_has_a_file() {
  keeps_ignored_on_the_way_back src/kept 'mkdir -p src/kept; echo private >src/kept/new' src/kept/new
}
test_keeps_an_ignored_file_where_the_branch_has_a_directory() {
  keeps_ignored_on_the_way_back src/kept/deep 'echo private >src/kept' src/kept
}

# The other direction: the test commit still has the file that the fix removed.
test_keeps_an_ignored_file_that_the_test_commit_has() {
  fix_project FIX-001 T02
  echo branch >src/local
  save
  echo /src/local >>.git/info/exclude
  on fix 'write_test; commit test; implement; git rm -q src/local; tick; commit fix
    echo private >src/local'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "git switch failed"
  [[ $(<src/local) == private ]] || fail "the ignored file"
  expect_sessions "FIX-001 fix"
  expect_branch
}

# The file at the path of a tracked one is not in Git any more, and a stash would take it.
keeps_an_untracked_replacement() { # <how the report takes the file out of Git>
  fix_project
  in_red "$1 gates.conf; echo private >gates.conf"
  ralph "$feature"
  [[ $(<gates.conf) == private ]] || fail "the new file"
  expect_no_stash
}

test_keeps_a_new_file_that_replaces_a_removed_one() { keeps_an_untracked_replacement 'git rm -q'; }
test_keeps_a_file_that_is_taken_out_of_the_index() {
  keeps_an_untracked_replacement 'git rm -q --cached'
}

# Capture the index and private bytes inside the historical checkout, before cleanup.
preserves_checkout() { # <fix / alone> <rename / ignored>
  local action tip path
  echo 'private content' >"$T/private"
  if [[ $1 == fix ]]; then
    fix_project FIX-001 T02
    on fix 'write_test; cp src/extra tests/extra; commit test; implement; tick
      echo branch >src/kept; git add -f src/kept; commit fix'
  else
    red_project
    on test 'echo broken >"src/old one"; useless_test
      echo branch >src/kept; git add -f src/kept; commit test'
  fi
  echo /src/kept >>.git/info/exclude
  if [[ $2 == rename ]]; then
    action='git mv gates.conf moved.conf'
    path=gates.conf
  else
    action='echo tracked >>gates.conf'
    path=src/kept
  fi
  action+="; cp '$T/private' $path; cp $path '$T/saved'; git ls-files -s -z >'$T/index'"
  if [[ $1 == fix ]]; then in_red "$action"
  else on report '[[ $(git show -s --format=%s) != "tests only" ]] || { '"$action"'; }'; fi
  ralph "$feature"
  expect_code 1
  cmp "$T/saved" "$path" || fail "the private file stayed in place"
  git ls-files -s -z >"$T/after"
  cmp "$T/index" "$T/after" || fail "the same index"
  expect_out "HEAD is still on an older commit"
  tip=$(git rev-parse feature/x)
  expect_state "ended=$tip"
  expect_state "ended_on=feature/x"
  [[ $(git rev-parse HEAD) != "$tip" ]] || fail "still on the historical commit"
  if [[ $2 == rename ]]; then
    expect_out "cannot stash the changes"
    [[ -z $(git stash list) ]] || fail "no stash"
    mv gates.conf "$T/replacement"
    git mv moved.conf gates.conf
  else
    expect_stash gates.conf tracked
    git show 'stash@{0}:gates.conf' >"$T/stashed"
    printf 'one\ntracked\n' | cmp - "$T/stashed" || fail "only the tracked edit"
    mv src/kept "$T/replacement"
  fi
  git switch -q feature/x
  on report ''
  commit_a_note
  ralph "$feature"
  if [[ $1 == fix ]]; then expect_fix_rejected tests/extra
  else expect_rejected "do not make it fail: tests/old one"; fi
}

test_preserves_a_rename_on_the_test_commit() { preserves_checkout fix rename; }
test_preserves_a_rename_with_only_test_changes() { preserves_checkout alone rename; }
test_preserves_an_ignored_collision_on_the_test_commit() { preserves_checkout fix ignored; }
test_preserves_an_ignored_collision_with_only_test_changes() { preserves_checkout alone ignored; }

# --- An earlier test counts only if the changes of the tests make it fail

breaks_old='echo broken >"src/old one"'

# Stage 3 does not start, whatever happens to other test paths.
rejects_a_broken_earlier_test() { # <what the session does to the tests>
  red_project
  on test "$breaks_old; $1; commit test"
  ralph "$feature"
  expect_rejected "do not make it fail: tests/old one"
}

test_rejects_an_earlier_test_that_the_code_breaks() {
  rejects_a_broken_earlier_test useless_test
  expect_evidence T01 "Report with only the changes of the tests:" $'passed\ttests/old one'
}
test_rejects_a_broken_test_if_a_test_path_is_deleted() {
  rejects_a_broken_earlier_test 'git rm -q tests/.keep'
}
test_rejects_a_broken_test_if_a_test_path_is_renamed() {
  rejects_a_broken_earlier_test 'git mv tests/.keep tests/.other'
}

test_accepts_an_earlier_test_that_is_changed() {
  red_project
  on test 'echo new >"tests/old one"; commit test'
  on build 'cp "tests/old one" "src/old one"; tick; commit build'
  ralph "$feature"
  expect_accepted
  expect_evidence T01 "Report with only the changes of the tests:" $'failed\ttests/old one'
}

# A test that fails because a file of the tests is gone.
test_accepts_an_earlier_test_that_fails_after_a_deletion() {
  red_project
  echo data >tests/.data
  save
  on report 'r=passed; [[ -e tests/.data ]] || r=failed
    printf "%s\tneeds data\ncomplete\n" "$r" >"$PL_TEST_REPORT"; exit'
  on check '[[ -e tests/.data || -e src/done ]] || { echo "no data"; exit 1; }'
  on test 'git rm -q tests/.data; commit test'
  on build 'echo >src/done; tick; commit build'
  ralph "$feature"
  expect_accepted
}

test_accepts_a_fix_that_changes_an_earlier_test() {
  fix_project
  on fix 'echo new >"tests/old one"; commit test; cp "tests/old one" "src/old one"; tick
    commit fix'
  ralph "$feature"
  expect_done
  expect_evidence FIX-001 "red is valid"
  expect_branch
}

test_goes_back_to_the_branch_after_the_report_with_only_the_tests() {
  red_project
  on test "$breaks_old; useless_test; commit test"
  on report '[[ $(git show -s --format=%s) != "tests only" ]] || echo more >>gates.conf'
  ralph "$feature"
  expect_failed "T01 2-test" "the test report changes tracked files: gates.conf"
  expect_stash gates.conf more
  expect_clean
  expect_branch
}

run_tests
