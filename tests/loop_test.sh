#!/usr/bin/env bash
# The loop, with a stub agent in a throwaway repository.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_completes_open_tasks() {
  project
  tasks "- [x] T01 — Done" "- [ ] T02 — Next" "- [ ] FIX-001 — Fix"
  git commit -qam tasks
  ralph docs/f
  expect_code 0
  expect_out "no open tasks"
  expect_sessions "T02 test,T02 build,FIX-001 fix"
}

test_stops_without_a_commit() {
  project
  on build 'true'
  ralph docs/f
  expect_code 1
  expect_out "T01: nothing was committed"
}

test_stops_if_the_box_is_open() {
  project
  on build 'cp "tests/$id" "src/$id"; commit'
  ralph docs/f
  expect_code 1
  expect_out "T01: not marked as completed"
}

test_stops_if_the_checks_fail() {
  project
  on build 'echo wrong >"src/$id"; tick; commit'
  ralph docs/f
  expect_code 1
  expect_out "T01: the checks fail"
}

run_tests
