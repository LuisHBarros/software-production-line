#!/usr/bin/env bash
# Rare cases of the loop, found while it was built.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_stage_2_cannot_tick_its_box() {
  project
  on test 'write_test; tick; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "marked as completed before the implementation"
}

test_the_base_branch_can_be_only_in_origin() {
  project
  git init -q --bare "$T/origin"
  git remote add origin "$T/origin"
  git push -q origin main
  git branch -qD main
  ralph "$feature"
  expect_done
}

test_refuses_without_the_base_branch() {
  project
  git branch -qD main
  ralph "$feature"
  expect_refused "there is no base branch"
}

test_warns_if_a_setting_gets_around_the_push_block() {
  project
  git config url.x:.pushInsteadOf https://
  ralph "$feature"
  expect_done
  expect_out "a session can push"
}

test_an_error_in_the_loop_is_a_failure() {
  project
  cp -R "$root" "$T/framework"
  rm "$T/framework/prompts/3-build.md"
  root=$T/framework ralph "$feature"
  expect_failed "T01 3-build" "an unexpected error"
}

test_a_repeated_fix_needs_its_own_test() {
  project
  tasks FIX-001
  save
  ralph "$feature"
  expect_done
  sed -i 's/^- \[x\]/- [ ]/' "$feature/TASKS.md"
  git commit -qam "open the task again"
  on fix 'echo again >src/again; tick; commit fix; kill_loop'
  ralph "$feature"
  ralph "$feature"
  expect_code 1
  expect_out "no commit with a regression test"
}

test_a_test_commit_cannot_move_a_source_file() {
  project
  seq 50 >src/keep
  tasks FIX-001
  save
  on fix 'git mv src/keep tests/keep; write_test; commit test
    implement; cp tests/keep src/keep; tick; commit fix'
  ralph "$feature"
  expect_code 1
  expect_out "the test commit also changes: src/keep"
}

test_ends_what_a_session_left_running() {
  project
  on build 'implement; tick; commit build; sleep 40 & echo $! >"$STUB/background"'
  ralph "$feature"
  expect_done
  ! kill -0 "$(<"$STUB/background")" 2>/dev/null || fail "no process left"
}

test_starts_after_a_merged_fix() {
  project
  tasks FIX-001
  save
  ralph "$feature"
  git switch -q main
  git merge -q --ff-only feature/x
  git switch -qc feature/y
  ralph "$feature"
  expect_done
}

test_refuses_a_time_limit_of_zero() {
  project
  set_to "Check timeout: 0"
  save
  ralph "$feature"
  expect_refused "must be like 60m"
}

run_tests
