#!/usr/bin/env bash
# tests/run.sh, which runs the test files.
# shellcheck disable=SC2016 # code for the test files, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# A copy of run.sh with three test files. Each one fails if another one runs at the same time.
files() {
  local name
  cp "$root/tests/run.sh" .
  for name in a b c; do
    printf '%s\n' 'mkdir running || exit 1' 'sleep 0.3' 'rmdir running' "echo $name ran" \
      >"${name}_test.sh"
  done
}

test_can_run_one_file_at_a_time() {
  files
  run env TEST_FILES_AT_ONCE=1 ./run.sh
  expect_code 0
  [[ $out == $'a ran\nb ran\nc ran' ]] || fail "every file, in order"
}

test_a_failing_file_fails_the_run_one_at_a_time() {
  files
  echo 'exit 1' >a_test.sh
  run env TEST_FILES_AT_ONCE=1 ./run.sh
  expect_code 1
  expect_out "c ran"
}

test_refuses_a_limit_that_is_not_a_number() {
  local limit
  files
  for limit in 0 -1 two; do
    run env TEST_FILES_AT_ONCE="$limit" ./run.sh
    expect_code 1
    expect_out "TEST_FILES_AT_ONCE is not a number: $limit"
  done
}

run_tests
