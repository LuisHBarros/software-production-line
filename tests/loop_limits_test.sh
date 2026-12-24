#!/usr/bin/env bash
# Time limits and interruptions. A limit is 1 second, and a hanging command takes 30.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Code for the stubs that waits for a child process. It leaves the IDs of both.
hang='sleep 30 & echo $$ $! >"$STUB/processes"; touch "$STUB/ready"; wait'

# The same, and it does not end when it is asked to.
stubborn='trap "" INT TERM; '$hang'; sleep 30'

# Nothing of $hang is left. A process that ended can take a moment to disappear.
expect_no_processes() {
  local pid pids i
  read -ra pids <"$STUB/processes"
  for pid in "${pids[@]}"; do
    for ((i = 0; i < 20; i++)); do
      [[ $(ps -o stat= -p "$pid") == [!Z]* ]] || continue 2
      sleep 0.05
    done
    fail "the process $pid ended: $(ps -o args= -p "$pid")"
  done
}

test_ends_a_session_after_its_limit() {
  project
  set_to "Stage timeout: 1s"
  save
  on test "write_test; commit test; $hang"
  ralph "$feature"
  expect_failed "T01 2-test" "took longer than 1s"
  expect_sessions "T01 test"
  expect_no_processes
}

test_ends_a_session_that_ignores_signals() {
  project
  set_to "Stage timeout: 1s"
  save
  on build "implement; tick; commit build; $stubborn"
  ralph "$feature"
  expect_failed "T01 3-build" "took longer than 1s"
  expect_no_processes
}

test_ends_the_first_checks_after_their_limit() {
  project
  set_to "Check timeout: 1s"
  save
  on check "$hang"
  ralph "$feature"
  expect_refused "took longer than 1s"
  expect_no_processes
}

# They did not pass, but that says nothing about the new tests.
test_slow_checks_are_no_failing_test() {
  project
  set_to "Check timeout: 1s"
  save
  on check "! check_number 2 || { $hang; }"
  ralph "$feature"
  expect_failed "T01 2-test" "took longer than 1s"
  expect_sessions "T01 test"
  expect_no_processes
}

test_slow_checks_that_ignore_signals_are_no_failing_test() {
  project
  set_to "Check timeout: 1s"
  save
  on check "! check_number 2 || { $stubborn; }"
  ralph "$feature"
  expect_failed "T01 2-test" "took longer than 1s"
  expect_sessions "T01 test"
  expect_no_processes
}

test_slow_checks_are_no_proof_of_a_regression_test() {
  project
  tasks FIX-001
  set_to "Check timeout: 1s"
  save
  on check "git symbolic-ref -q HEAD >/dev/null || { $hang; }"
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "took longer than 1s"
  expect_no_processes
  [[ $(git branch --show-current) == feature/x ]] || fail "the branch feature/x again"
}

# The limits are separate: a session may take longer than a check.
test_a_session_does_not_have_the_limit_of_a_check() {
  project
  set_to "Check timeout: 1s" "Stage timeout: 1m"
  save
  on test 'sleep 1.5; write_test; commit test'
  ralph "$feature"
  expect_done
}

test_needs_timeout() {
  local dirs dir
  project
  mkdir "$T/bin"
  IFS=: read -ra dirs <<<"$PATH"
  for dir in "${dirs[@]}"; do ln -s "$dir"/* "$T/bin/" 2>/dev/null || true; done
  rm "$T/bin/timeout"
  PATH=$T/bin ralph "$feature"
  expect_refused "timeout is not installed"
}

ctrl_c() {
  code=0
  python3 "$root/tests/terminal.py" "$STUB/ready" \
    "$root/scripts/ralph.sh" --agent "$STUB/agent" "$feature" >"$STUB/out" || code=$?
  out=$(<"$STUB/out")
  echo "$out"
}

test_ctrl_c_ends_the_session() {
  project
  on test "$hang"
  ctrl_c
  expect_failed "T01 2-test" "interrupted"
  expect_no_processes
}

test_ctrl_c_ends_a_session_that_ignores_signals() {
  project
  on build "$stubborn"
  ctrl_c
  expect_failed "T01 3-build" "interrupted"
  expect_no_processes
}

test_ctrl_c_ends_the_checks() {
  project
  on check "$hang"
  ctrl_c
  expect_refused "interrupted"
  expect_no_processes
}

test_ctrl_c_returns_to_the_branch() {
  project
  tasks FIX-001
  save
  on check "git symbolic-ref -q HEAD >/dev/null || { $hang; }"
  ctrl_c
  expect_failed "FIX-001 6-fix-execution" "interrupted"
  expect_no_processes
  [[ $(git branch --show-current) == feature/x ]] || fail "the branch feature/x again"
}

# Uncommitted work of the session stays where it is.
test_a_signal_ends_the_session() {
  project
  on test 'write_test; ( sleep 0.2; kill -TERM "$(<"$STUB/pid")" ) & '"$hang"
  ralph "$feature"
  expect_failed "T01 2-test" "interrupted"
  expect_no_processes
  [[ -f tests/T01 ]] || fail "the file of the session"
}

run_tests
