#!/usr/bin/env bash
# The proof that the regression test of a fix failed before the fix.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# A project whose only open task is FIX-001, with these fields.
fix_project() {
  project
  tasks FIX-001 "$@"
  save
}

expect_branch() {
  [[ $(git branch --show-current) == feature/x ]] || fail "the branch feature/x again"
}

expect_fix_failed() { # <reason>
  expect_failed "FIX-001 6-fix-execution" "$1"
  expect_branch
}

test_checks_the_test_commit_and_the_fix() {
  fix_project
  on check 'git log -1 --format=%s >>"$STUB/checked"'
  ralph "$feature"
  expect_done
  expect_branch
  printf '%s\n' "check passes" "FIX-001 fix" "check fails" "check passes" |
    diff - "$STUB/events" || fail "these checks"
  tail -n 2 "$STUB/checked" | diff <(printf '%s\n' "test: FIX-001" "fix: FIX-001") - ||
    fail "checks of these commits"
}

test_accepts_several_commits() {
  fix_project
  on fix 'useless_test; commit test; write_test; commit test
    echo part >src/part; commit fix; implement; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_branch
}

test_needs_a_regression_test() {
  fix_project
  on fix 'echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "no commit with a regression test"
}

test_needs_the_test_in_its_own_commit() {
  fix_project
  on fix 'write_test; implement; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "the test commit also changes"
  expect_out "src/FIX-001"
}

test_needs_the_test_before_the_fix() {
  fix_project
  on fix 'echo "$id" >"src/$id"; commit fix; echo "$id" >"tests/$id"; commit test
    tick; commit fix'
  ralph "$feature"
  expect_fix_failed "the test commit also changes: src/FIX-001"
}

# The fix is not allowed to change the test that proves it.
test_needs_a_fix_without_tests() {
  fix_project
  on fix 'write_test; commit test; echo weak | tee "tests/$id" >"src/$id"; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "the test commit also changes"
}

test_needs_a_fix_after_the_test() {
  fix_project
  on fix 'write_test; commit test'
  ralph "$feature"
  expect_code 1
  expect_branch
  [[ $out == *"no fix after the test commit"* || $out == *"not marked as completed"* ]] ||
    fail "one of the two reasons"
}

test_needs_a_test_that_fails() {
  fix_project
  on fix 'useless_test; commit test; echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "the checks pass on the test commit"
}

test_can_have_a_reason_for_no_test() {
  fix_project "Regression test: none — only the text of a message changes"
  on fix 'echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_done
}

test_can_have_the_reason_on_the_next_line() {
  fix_project $'Regression test:\n  none — only the text of a message changes'
  on fix 'echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_done
}

# The other rules stay.
test_a_fix_without_a_test_still_needs_passing_checks() {
  fix_project "Regression test: none — only the text of a message changes"
  on fix 'echo broken >tests/broken; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "the checks fail"
}

test_needs_the_reason() {
  fix_project "Regression test: none"
  ralph "$feature"
  expect_refused "the artifacts are not valid"
}

test_a_scenario_can_start_with_none() {
  fix_project "Regression test: nonexistent accounts answer 404, none answer 500"
  on fix 'echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "no commit with a regression test"
}

test_the_reason_is_only_for_its_task() {
  project
  tasks FIX-001 FIX-002 "Regression test: none — only the text of a message changes"
  save
  on fix 'echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_fix_failed "no commit with a regression test"
}

test_works_without_test_paths() {
  fix_project
  set_to "Test paths: none"
  save
  on fix 'write_test; implement; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_out "test integrity was not checked"
  [[ ! -e .git/production-line-red ]] || fail "no verdict"
}

test_new_fix_tasks_can_have_a_reason() {
  local file
  for file in templates/TASKS.md prompts/5-fix-planning.md; do
    grep -q "none — <reason>" "$root/$file" || fail "none — <reason> in $file"
  done
}

run_tests
