#!/usr/bin/env bash
# When the loop refuses to start: each test checks the reason, and that no session started.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_needs_a_project_file() {
  project
  git rm -q "$home/PROJECT.md"
  git commit -qm "no PROJECT.md"
  ralph "$feature"
  expect_refused "no PROJECT.md"
}

test_needs_an_approved_project_file() {
  project
  set_to "Status: PROPOSED"
  git commit -qam "proposed"
  ralph "$feature"
  expect_refused "PROJECT.md is not APPROVED"
}

test_names_a_missing_setting() {
  project
  sed -i '/^- Gate paths:/d' "$home/PROJECT.md"
  git commit -qam "no gate paths"
  ralph "$feature"
  expect_refused ""
  expect_out "Gate paths"
}

test_needs_an_approved_plan() {
  project
  sed -i 's/^- Status: APPROVED/- Status: PROPOSED/' "$feature/PLAN.md"
  git commit -qam "proposed"
  ralph "$feature"
  expect_refused "PLAN.md is not APPROVED"
}

# It is a valid status, so the loop does not say that the artifacts are wrong.
test_refuses_a_rejected_plan() {
  project
  sed -i 's/^- Status: APPROVED/- Status: REJECTED/' "$feature/PLAN.md"
  git commit -qam "rejected"
  ralph "$feature"
  expect_refused "$feature/PLAN.md is not APPROVED"
}

# The word alone, somewhere in the plan, is not an approval.
test_needs_a_plan_with_a_status() {
  project
  sed -i 's/^- Status: APPROVED/Until it is APPROVED, nobody starts./' "$feature/PLAN.md"
  git commit -qam "no status"
  ralph "$feature"
  expect_refused ""
  expect_out "PLAN.md"
}

test_needs_committed_artifacts() {
  local file
  project
  for file in "$home/PROJECT.md" "$feature/PLAN.md" "$feature/TASKS.md"; do
    git rm -q --cached "$file"
    git commit -qm "without $file"
    ralph "$feature"
    expect_refused "$file is not committed"
    [[ -f $file ]] || fail "$file is still there"
    git add "$file"
    git commit -qm "with $file"
  done
}

test_needs_a_committed_review_for_a_fix() {
  project
  tasks FIX-001
  save
  git rm -q --cached "$feature/REVIEW.md"
  git commit -qm "without REVIEW.md"
  ralph "$feature"
  expect_refused "$feature/REVIEW.md is not committed"
}

# git status says nothing about ignored files.
test_needs_artifacts_that_are_not_ignored() {
  project
  git rm -q --cached "$feature/TASKS.md"
  echo TASKS.md >.gitignore
  git add .gitignore
  git commit -qm "ignore TASKS.md"
  ralph "$feature"
  expect_refused "$feature/TASKS.md is not committed"
}

test_shows_what_is_wrong_with_the_artifacts() {
  project
  tasks T01 T01
  save
  ralph "$feature"
  expect_refused "the artifacts are not valid"
  expect_out "$feature/TASKS.md:"
}

test_needs_open_tasks_in_the_task_format() {
  project
  printf '\n- [ ] **T1 (high).** Do more\n' >>"$feature/TASKS.md"
  tasks_before=$(<"$feature/TASKS.md")
  save
  ralph "$feature"
  expect_refused "the artifacts are not valid"
  [[ $(<"$feature/TASKS.md") == "$tasks_before" ]] || fail "the same TASKS.md"
}

test_does_not_take_them_for_no_open_tasks() {
  project
  tasks x:T01
  printf '\n- [ ] **T1 (high).** Do more\n' >>"$feature/TASKS.md"
  save
  ralph "$feature"
  expect_refused "the artifacts are not valid"
  expect_no_out "no open tasks"
}

test_refuses_a_detached_head() {
  project
  git switch -q --detach
  ralph "$feature"
  expect_refused "HEAD is detached"
  expect_out "git switch feature/x"
  [[ -z $(git branch --show-current) ]] || fail "HEAD is still detached"
}

test_refuses_the_base_branch() {
  project
  git switch -q main
  ralph "$feature"
  expect_refused "main is the base branch"
}

# No name of a branch is special.
test_takes_the_base_branch_from_the_settings() {
  project
  git branch -m main trunk
  git switch -qc master
  set_to "Base branch: trunk"
  git commit -qam "trunk"
  ralph "$feature"
  expect_done

  git switch -q trunk
  git merge -q --ff-only master
  : >"$STUB/sessions"
  ralph "$feature"
  expect_refused "trunk is the base branch"
}

# The folder must not turn the pattern into the names of its files.
test_refuses_a_protected_branch() {
  project
  mkdir release
  touch release/notes
  set_to "Protected branches: develop, release/*"
  save
  git switch -qc release/1.0
  ralph "$feature"
  expect_refused "release/1.0 is a protected branch"
  git switch -qc develop
  ralph "$feature"
  expect_refused "develop is a protected branch"
  git switch -qc development
  ralph "$feature"
  expect_done
}

test_refuses_uncommitted_changes() {
  project
  echo mine >"src/my file.txt"
  save
  echo changed >>"src/my file.txt"
  ralph "$feature"
  expect_refused "uncommitted changes"
  expect_out "src/my file.txt"
  [[ $(<"src/my file.txt") == $'mine\nchanged' ]] || fail "the same content"
}

test_refuses_staged_files() {
  project
  echo staged >src/new
  git add src/new
  ralph "$feature"
  expect_refused "uncommitted changes: src/new"
  [[ $(git status --porcelain) == "A  src/new" ]] || fail "the file is still staged"
}

test_refuses_a_changed_source() {
  project
  mkdir "ci files"
  echo one >"ci files/build"
  set_to "Sources: $home/check.sh, ci files/, gates.conf"
  save
  echo two >"ci files/build"
  git commit -qam "change a source"
  touch src/other
  git add src/other
  git commit -qm "change something else"
  ralph "$feature"
  expect_refused "changed since PROJECT.md was written"
  expect_out "ci files/build"
  expect_no_out "gates.conf"
  expect_no_out "src/other"
}

test_refuses_a_deleted_source() {
  project
  set_to "Sources: gates.conf"
  save
  git rm -q gates.conf
  git commit -qm "delete a source"
  ralph "$feature"
  expect_refused "changed since PROJECT.md was written: gates.conf"
}

test_refuses_an_unknown_commit() {
  project
  set_to "Discovered at: 0123456789abcdef0123456789abcdef01234567"
  git commit -qam "unknown commit"
  ralph "$feature"
  expect_refused "unknown commit in Discovered at"
}

test_needs_an_approved_finding() {
  local decision
  project
  tasks FIX-001
  for decision in PENDING REJECTED DEFERRED; do
    review R-001 "$decision" R-002 APPROVED
    save
    ralph "$feature"
    expect_refused "R-001 is not APPROVED"
  done
}

test_does_not_confuse_findings() {
  project
  tasks FIX-001 $'Finding:\n\n  R-001'
  review R-0010 APPROVED R-001 PENDING
  save
  ralph "$feature"
  expect_refused "R-001 is not APPROVED"
}

test_checks_the_finding_of_every_fix() {
  project
  tasks FIX-001 FIX-002 "Finding: R-002"
  review R-001 APPROVED R-002 PENDING
  save
  ralph "$feature"
  expect_code 1
  expect_out "R-002 is not APPROVED"
  ! grep -q FIX-002 "$STUB/sessions" || fail "no session for FIX-002"
}

test_ignores_the_decision_of_a_completed_fix() {
  project
  tasks x:FIX-001 T01
  review R-001 DEFERRED
  save
  ralph "$feature"
  expect_done
}

test_needs_completed_dependencies() {
  project
  tasks T01 "Depends on: T02" T02
  save
  ralph "$feature"
  expect_refused "depends on T02, which is open"
}

test_checks_every_dependency() {
  project
  tasks x:T01 T02 $'Depends on:\n  T01, T03' T03
  save
  ralph "$feature"
  expect_refused "depends on T03, which is open"
}

test_does_not_confuse_dependencies() {
  project
  tasks x:T1 T2 "Depends on: T1" T10
  save
  ralph "$feature" 1
  expect_code 0
  expect_sessions "T2 test,T2 build"

  : >"$STUB/sessions"
  tasks x:T10 T2 "Depends on: T1" T1
  save
  ralph "$feature"
  expect_refused "depends on T1, which is open"
}

test_accepts_a_dependency_that_the_run_completes() {
  project
  tasks T01 T02 "Depends on: T01"
  save
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,T02 test,T02 build"
}

# A person approves requirements and a plan, so the templates and the prompts only propose.
test_a_new_plan_is_proposed() {
  local file
  for file in {templates/REQUIREMENTS,examples/requirements,templates/PLAN,examples/plan}.md; do
    grep -qx -e '- Status: PROPOSED' "$root/$file" || fail "the status in $file"
  done
  for file in 0-requirements 1-plan; do
    grep -q PROPOSED "$root/prompts/$file.md" || fail "the status in $file"
  done
}


# Without this the loop would not see that a session changes it.
test_needs_a_committed_check() {
  project
  git rm -q --cached "$home/check.sh"
  git commit -qm "without the check"
  set_to "Sources: gates.conf"
  git commit -qam "sources"
  ralph "$feature"
  expect_refused "$home/check.sh is not committed"
}


# --- The test report. The check of the project passes in all of these tests.

test_needs_the_test_report_setting() {
  project
  sed -i '/^- Test report:/d' "$home/PROJECT.md"
  git commit -qam "no test report"
  ralph "$feature"
  expect_refused "the artifacts are not valid"
  expect_out "Test report is missing"
}

expect_invalid_report() { # <reason>
  expect_refused "the test report is not valid: "
  [[ $(last_line) == *"$1"* ]] || fail "the reason in the last line: $1"
}

test_needs_a_test_report_that_runs() {
  project
  set_to "Test report: no-such-command --all"
  save
  ralph "$feature"
  expect_invalid_report "no-such-command was not found or is not executable"
}

test_needs_a_valid_test_report() {
  project
  on report 'exit 0'
  ralph "$feature"
  expect_invalid_report "complete"
  on report 'printf "passed\ta\n" >"$PL_TEST_REPORT"; exit'
  ralph "$feature"
  expect_invalid_report "complete"
  on report 'echo complete >"$PL_TEST_REPORT"; exit'
  ralph "$feature"
  expect_invalid_report "no test"
  on report 'printf "passed\ta b\nfailed\ta b\ncomplete\n" >"$PL_TEST_REPORT"; exit'
  ralph "$feature"
  expect_invalid_report "twice: a b"
}

# The output of the tests is not the reason, also if it looks like one.
test_gives_the_reason_and_not_the_output_of_the_tests() {
  project
  on report 'echo "test-report: from a test" >&2; echo "from a test"
    echo complete >"$PL_TEST_REPORT"; exit'
  ralph "$feature"
  expect_invalid_report "no test"
  [[ $(last_line) != *"from a test"* ]] || fail "no output of the tests in the last line"
}

test_needs_passing_tests_in_the_report() {
  local id
  project
  echo old >tests/old
  echo old >"tests/one, two"
  echo good | tee tests/good >src/good
  set_to "Check: true"
  save
  ralph "$feature"
  expect_refused "tests fail before the change: "
  for id in tests/old "tests/one, two"; do
    [[ $(last_line) == *"$id"* ]] || fail "the test in the last line: $id"
  done
  [[ $(last_line) != *tests/good* ]] || fail "no test that passes in the last line"
}

# A test that cannot run is no better than one that fails. A skipped one does not matter.
test_needs_tests_in_the_report_that_can_run() {
  project
  on report 'printf "%s\t%s\n" passed good error "bad file" skipped slow >"$PL_TEST_REPORT"
    echo complete >>"$PL_TEST_REPORT"; exit'
  ralph "$feature"
  expect_refused "tests fail before the change: bad file"
  [[ $(last_line) != *slow* ]] || fail "no skipped test in the last line"
}

test_needs_a_test_report_that_changes_nothing() {
  project
  echo one >"src/my file"
  save
  on report 'echo formatted >"src/my file"'
  ralph "$feature"
  expect_refused "src/my file"
}

# Without this the loop would not see that a session changes it.
test_needs_a_committed_test_report() {
  project
  git rm -q --cached "$home/test-report.sh"
  git commit -qm "without the test report"
  ralph "$feature"
  expect_refused "$home/test-report.sh is not committed"
}


test_checks_the_findings_on_every_line() {
  project
  review R-001 APPROVED R-002 PENDING
  tasks FIX-001 $'Finding: R-001,\n    R-002'
  save
  ralph "$feature"
  expect_refused "R-002 is not APPROVED"
}

test_checks_the_dependencies_in_a_list() {
  project
  tasks T01 $'Depends on:\n  - T02\n  - T03' x:T02 T03
  save
  ralph "$feature"
  expect_refused "T01 depends on T03, which is open"
}


# Git then calls the branch heads/main.
test_a_tag_does_not_hide_the_base_branch() {
  project
  git switch -q main
  git merge -q --ff-only feature/x
  git tag main
  ralph "$feature"
  expect_refused "main is the base branch"
}

test_a_tag_does_not_hide_a_protected_branch() {
  project
  set_to "Protected branches: release/*"
  save
  git switch -qc release/1.0
  git tag release/1.0
  ralph "$feature"
  expect_refused "release/1.0 is a protected branch"
}

test_names_the_branch_of_a_detached_head_with_a_tag() {
  project
  git tag feature/x
  git switch -q --detach
  ralph "$feature"
  expect_refused "git switch feature/x"
}

test_names_the_task_that_cannot_start() {
  project
  tasks T01 T02 "Depends on: T03" T03
  save
  ralph "$feature"
  expect_failed "before T02" "T02 depends on T03, which is open"
  expect_sessions "T01 test,T01 build"
}

run_tests
