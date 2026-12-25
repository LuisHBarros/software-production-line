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


# The checks fail, but there is no test that says what the task needs.
test_stops_if_stage_2_writes_no_test() {
  project
  echo old | tee tests/old >src/old
  save
  on test 'echo broken >src/old; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "no commit changes a test"
  expect_sessions "T01 test"
}

test_finds_a_missing_test_after_a_kill() {
  project
  echo old | tee tests/old >src/old
  save
  on test 'echo broken >src/old; commit test; kill_loop'
  ralph "$feature"
  ralph "$feature"
  expect_code 1
  expect_out "no commit changes a test"
  expect_sessions "T01 test"
}

# The new test is in the code, as in a project that has its tests there.
test_needs_no_test_without_test_paths() {
  project
  set_to "Test paths: none"
  save
  on report '{
    printf "passed\talways passes\n"
    [[ ! -e src/inline ]] ||
      printf "%s\tinline\n" "$([[ -e src/done ]] && echo passed || echo failed)"
    echo complete
  } >"$PL_TEST_REPORT"; exit'
  on check '[[ ! -e src/inline || -e src/done ]] || { echo "inline fails"; exit 1; }'
  on test 'echo >src/inline; commit test'
  on build 'echo >src/done; tick; commit build'
  ralph "$feature"
  expect_done
}

# A changed test cannot be told from the code there, so it does not count.
test_needs_a_new_test_without_test_paths() {
  project
  set_to "Test paths: none"
  echo old | tee tests/old >src/old
  save
  on test 'echo broken >src/old; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "no test failed that is new"
  expect_sessions "T01 test"
}

test_warns_about_deleted_tests() {
  project
  tasks T01 $'Red exceptions:\n  - tests/old one' FIX-001 $'Red exceptions:\n  - tests/old two'
  echo old | tee "tests/old one" >"src/old one"
  echo old | tee "tests/old two" >"src/old two"
  save
  on test 'git rm -q "tests/old one"; write_test; commit test'
  on fix 'git rm -q "tests/old two"; write_test; commit test; implement; tick; commit fix'
  ralph "$feature"
  expect_done
  grep -q '^ralph: warning: .*deletes tests: tests/old one$' "$STUB/out" || fail "one in stage 2"
  grep -q '^ralph: warning: .*deletes tests: tests/old two$' "$STUB/out" || fail "one in the fix"
}

test_does_not_warn_about_other_deleted_files() {
  project
  tasks T01 $'Red exceptions:\n  - tests/long\n  - tests/longer'
  seq 50 >tests/long
  seq 50 >src/long
  echo old >src/old
  save
  on test 'git mv tests/long tests/longer; git mv src/long src/longer; git rm -q src/old
    write_test; commit test'
  ralph "$feature"
  expect_done
  expect_no_out "deletes tests"
}

test_names_files_that_an_interrupted_session_may_have_left() {
  project
  on test 'echo new >"tests/left over"; kill_loop'
  ralph "$feature"
  ralph "$feature"
  expect_failed "T01 2-test" "new files that are not committed: tests/left over"
  git commit -q --allow-empty -m "accept the file"
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED before the first session: the checks fail"
  grep -q '^ralph: warning: .*tests/left over' "$STUB/out" || fail "a warning with the name"
}

run_tests
