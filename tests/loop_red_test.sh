#!/usr/bin/env bash
# The red of a task: stage 3 starts only if the new tests ran and failed. red_test.sh has every
# rule of the verdict. These tests are about what the loop compares, and what it does then.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# A session that also writes tests/extra, which passes from the start.
extra_test='write_test; echo good | tee tests/extra >src/extra; commit test'

# A project with an earlier test that passes.
red_project() { # [<task or field>…]
  project
  tasks "${@:-T01}"
  echo old | tee "tests/old one" >"src/old one"
  save
}

# in_red <code>: runs before the report of each commit that has the test of T01 and no build.
in_red() { on report "[[ ! -e tests/T01 || -e src/T01 ]] || { $1; }"; }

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

run_tests
