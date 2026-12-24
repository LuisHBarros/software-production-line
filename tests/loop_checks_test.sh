#!/usr/bin/env bash
# The checks of the project: they pass at the start, fail with the new tests, and pass with
# the implementation.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_runs_the_checks_around_each_session() {
  project
  ralph "$feature"
  expect_done
  printf '%s\n' "check passes" "T01 test" "check fails" "T01 build" "check passes" |
    diff - "$STUB/events" || fail "these checks and sessions"
}

test_needs_passing_checks_to_start() {
  project
  echo old >tests/old
  save
  ralph "$feature"
  expect_refused "the checks fail"
  expect_out "check: tests/old fails"
}

test_needs_a_check_that_runs() {
  project
  set_to "Check: no-such-command"
  save
  ralph "$feature"
  expect_refused "the checks fail"
  expect_out "no-such-command"
}

test_needs_checks_that_change_nothing() {
  project
  echo one >"src/my file"
  save
  on check 'echo formatted >"src/my file"'
  ralph "$feature"
  expect_refused "the checks change tracked files"
  expect_out "src/my file"
}

# For example a report about the coverage. The session did not leave it.
test_accepts_checks_that_create_files() {
  project
  tasks T01 T02
  save
  on check 'date >"report $(grep -c ^check "$STUB/events")"'
  ralph "$feature"
  expect_done
}

test_stops_if_the_new_tests_pass() {
  project
  on test 'useless_test; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "the checks pass without the implementation"
  expect_sessions "T01 test"
}

test_stops_if_a_later_task_breaks_the_checks() {
  project
  tasks T01 T02 FIX-001
  save
  on build 'implement; [[ $id != T02 ]] || echo wrong >src/T01; tick; commit build'
  ralph "$feature"
  expect_failed "T02 3-build" "the checks fail"
  expect_sessions "T01 test,T01 build,T02 test,T02 build"
}

test_stops_if_a_fix_does_not_work() {
  project
  tasks FIX-001 T02
  save
  on fix 'write_test; commit test; echo wrong >"src/$id"; tick; commit fix'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "the checks fail"
  expect_sessions "FIX-001 fix"
}

run_tests
