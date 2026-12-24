#!/usr/bin/env bash
# What the loop does after it was killed. kill_loop kills it like kill -9, or like a computer
# that stops: no trap runs.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test=$'write_test; commit test\n'
build=$'implement; tick; commit build\n'
fix=$'fails || { write_test; commit test; }; implement; tick; commit fix\n'

# first <stage> <code>: what the agent does the first time. Later it behaves as always.
first() {
  on "$1" "if [[ ! -e \$STUB/later ]]; then touch \"\$STUB/later\"
    $2
  else
    $(<"$STUB/$1")
  fi"
}

# Kills the loop in its check with this number.
kill_in_check() { on check "! check_number $1 || kill_loop"; }

expect_killed() {
  expect_code 137
  echo "--- killed"
}

# The second run completes the work, and these are the sessions of both.
expect_resumed() { # <sessions>
  expect_killed
  on check ''
  ralph "$feature"
  expect_done
  expect_sessions "$1"
}

resume_project() { # <tasks>…
  project
  tasks "$@"
  save
}

test_after_a_kill_in_the_first_check() {
  resume_project T01
  kill_in_check 1
  ralph "$feature"
  expect_resumed "T01 test,T01 build"
}

test_after_a_kill_at_the_start_of_the_tests() {
  resume_project T01
  first test 'kill_loop'
  ralph "$feature"
  expect_resumed "T01 test,T01 test,T01 build"
}

test_after_a_kill_at_the_end_of_the_tests() {
  resume_project T01
  first test "$test kill_loop"
  ralph "$feature"
  expect_resumed "T01 test,T01 build"
}

test_after_a_kill_in_the_check_of_the_tests() {
  resume_project T01
  kill_in_check 2
  ralph "$feature"
  expect_resumed "T01 test,T01 build"
}

test_after_a_kill_at_the_start_of_the_build() {
  resume_project T01
  first build 'kill_loop'
  ralph "$feature"
  expect_resumed "T01 test,T01 build,T01 build"
}

test_after_a_kill_at_the_end_of_the_build() {
  resume_project T01
  first build "$build kill_loop"
  ralph "$feature"
  expect_resumed "T01 test,T01 build"
}

test_after_a_kill_in_the_last_check() {
  resume_project T01
  kill_in_check 3
  ralph "$feature"
  expect_resumed "T01 test,T01 build"
}

test_after_a_kill_in_a_later_task() {
  resume_project T01 T02 FIX-001
  kill_in_check 4
  ralph "$feature"
  expect_resumed "T01 test,T01 build,T02 test,T02 build,FIX-001 fix"
}

test_after_a_kill_at_the_start_of_a_fix() {
  resume_project FIX-001
  first fix 'kill_loop'
  ralph "$feature"
  expect_resumed "FIX-001 fix,FIX-001 fix"
}

# The session of the second run only commits the fix. The test commit still counts.
test_after_a_kill_between_test_and_fix() {
  resume_project FIX-001
  first fix "$test kill_loop"
  ralph "$feature"
  expect_resumed "FIX-001 fix,FIX-001 fix"
  [[ $(git log --format=%s | grep -c FIX-001) == 2 ]] || fail "one test and one fix commit"
}

test_after_a_kill_at_the_end_of_a_fix() {
  resume_project FIX-001 T02
  first fix "$fix kill_loop"
  ralph "$feature"
  expect_resumed "FIX-001 fix,T02 test,T02 build"
}

test_after_a_kill_in_the_last_check_of_a_fix() {
  resume_project FIX-001
  kill_in_check 3
  ralph "$feature"
  expect_resumed "FIX-001 fix"
}

# The loop was on the test commit. It does not guess: it says how to go back.
test_after_a_kill_on_the_test_commit() {
  local commit
  resume_project FIX-001
  kill_in_check 2
  ralph "$feature"
  expect_killed
  on check ''
  commit=$(git rev-parse HEAD)
  : >"$STUB/sessions"
  ralph "$feature"
  expect_refused "HEAD is detached"
  expect_out "git switch feature/x"
  [[ -z $(git branch --show-current) && $(git rev-parse HEAD) == "$commit" ]] ||
    fail "the same commit"

  git switch -q feature/x
  ralph "$feature"
  expect_done
  expect_sessions ""
}

# A commit of a person on top does not hide where the loop was.
continues_below_a_commit_of_a_person() { # <task> <stage>
  resume_project "$1"
  first "$2" "$test kill_loop"
  ralph "$feature"
  expect_killed
  echo note >README.md
  git add README.md
  git commit -qm "docs: a note"
  ralph "$feature"
  expect_done
  [[ $(git log --format=%s | grep -c "^test: $1") == 1 ]] || fail "one test commit"
}

test_after_a_commit_of_a_person() { continues_below_a_commit_of_a_person T01 test; }
test_after_a_commit_of_a_person_in_a_fix() {
  continues_below_a_commit_of_a_person FIX-001 fix
}

test_keeps_uncommitted_work() {
  resume_project T01
  first build 'implement; echo more >>src/.keep; echo new >"src/my file"; git add src/T01
    kill_loop'
  ralph "$feature"
  expect_killed
  git status --porcelain >"$T/before"
  sha256sum src/* src/.keep >>"$T/before"
  : >"$STUB/sessions"
  ralph "$feature"
  expect_refused "uncommitted changes"
  expect_out "src/.keep"
  { git status --porcelain; sha256sum src/* src/.keep; } | diff "$T/before" - ||
    fail "the same files"
}

# Tests that never failed do not become better because the loop was killed.
test_checks_the_tests_again() {
  resume_project T01
  first test 'useless_test; commit test; kill_loop'
  ralph "$feature"
  expect_killed
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED "
  [[ $(last_line) == *"the checks pass without the implementation" ]] || fail "the reason"
  expect_sessions "T01 test"
}

# The loop was killed before it saw what the session did.
expect_found() { # <reason>
  expect_killed
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED "
  [[ $(last_line) == *"$1"* ]] || fail "the reason in the last line: $1"
}

test_finds_a_weaker_test_after_a_kill() {
  resume_project T01 T02
  first build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build; kill_loop'
  ralph "$feature"
  expect_found "changed tests: tests/T01"
  expect_sessions "T01 test,T01 build"
}

test_finds_a_changed_gate_after_a_kill() {
  resume_project T01
  first build 'implement; tick; echo two >gates.conf; commit build; kill_loop'
  ralph "$feature"
  expect_found "changed protected files: gates.conf"
}

test_finds_a_gate_changed_by_the_tests_after_a_kill() {
  resume_project T01
  first test 'write_test; echo two >gates.conf; commit test; kill_loop'
  ralph "$feature"
  expect_found "changed protected files: gates.conf"
}

test_finds_another_completed_task_after_a_kill() {
  resume_project T01 T02
  first build 'implement; tick; tick T02; commit build; kill_loop'
  ralph "$feature"
  expect_found "changed more than its box in TASKS.md"
}

test_finds_a_fix_without_a_proof_after_a_kill() {
  resume_project FIX-001
  first fix 'write_test; implement; tick; commit fix; kill_loop'
  ralph "$feature"
  expect_found "the test commit also changes"
}

test_finds_a_useless_regression_test_after_a_kill() {
  resume_project FIX-001 T02
  first fix 'useless_test; commit test; implement() { echo fixed >src/fixed; }
    implement; tick; commit fix; kill_loop'
  ralph "$feature"
  expect_found "the checks pass on the test commit"
  [[ $(git branch --show-current) == feature/x ]] || fail "the branch feature/x again"
}

test_a_failure_does_not_go_away_by_itself() {
  resume_project T01
  on build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
  ralph "$feature"
  expect_code 1
  [[ $(last_line) == "ralph: FAILED "*"changed tests: tests/T01" ]] || fail "the same reason"
}

test_runs_again_after_done() {
  resume_project T01 FIX-001
  ralph "$feature"
  expect_done
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,FIX-001 fix"
}

# A person opened the box again: the task starts from the beginning. The run after it looks
# at the commits of the last time only.
repeats() { # <task> <its sessions>
  resume_project "$1"
  ralph "$feature"
  expect_done
  sed -i 's/^- \[x\]/- [ ]/' "$feature/TASKS.md"
  git commit -qam "again: $1"
  ralph "$feature"
  expect_done
  expect_sessions "$2,$2"
  ralph "$feature"
  expect_done
  expect_sessions "$2,$2"
}

test_repeats_a_task_with_an_open_box() { repeats T01 "T01 test,T01 build"; }
test_repeats_a_fix_with_an_open_box() { repeats FIX-001 "FIX-001 fix"; }

# Commits of T10, of other features and of an older feature f on the base branch.
test_does_not_confuse_the_trailers() {
  local trailer
  resume_project T1 x:T10
  git switch -q main
  git merge -q --ff-only feature/x
  git commit -q --allow-empty -m "test: T1" -m "Production-Line: f/T1 test"
  git switch -q feature/x
  git merge -q --ff-only main
  for trailer in "f/T10 test" "g/T1 test" "ff/T1 test"; do
    git commit -q --allow-empty -m "test" -m "Production-Line: $trailer"
  done
  git commit -q --allow-empty -m "docs: nothing"
  ralph "$feature"
  expect_done
  expect_sessions "T1 test,T1 build"
}

test_warns_about_a_commit_without_a_trailer() {
  resume_project T01
  on build 'implement; tick; git add src; git commit -qam "build: $id"'
  ralph "$feature"
  expect_done
  grep -q '^ralph: warning: .*no trailer' "$STUB/out" || fail "a warning"
}

test_does_not_warn_about_commits_with_a_trailer() {
  resume_project T01 FIX-001
  ralph "$feature"
  expect_done
  expect_no_out "trailer"
}

test_the_stages_ask_for_the_trailer() {
  resume_project T01 FIX-001
  ralph "$feature"
  expect_done
  grep -q 'Production-Line: .*/T01 test' "$STUB/prompt-test" || fail "it in stage 2"
  grep -q 'Production-Line: .*/T01 build' "$STUB/prompt-build" || fail "it in stage 3"
  grep -q 'Production-Line: .*/FIX-001 test' "$STUB/prompt-fix" || fail "it in stage 6"
  grep -q 'Production-Line: .*/FIX-001 fix' "$STUB/prompt-fix" || fail "both in stage 6"
}


# The session was killed after a part of its work, or did not tick its box.
goes_on() { # <task> <stage> <first code> <later code> <sessions>
  resume_project "$1"
  first "$2" "$3"
  sed -i "/^  else/,/^  fi/{/^    /c\\    $4
}" "$STUB/$2"
  ralph "$feature"
  ralph "$feature"
  expect_done
  expect_sessions "$5"
  ralph "$feature"
  expect_done
}

test_goes_on_after_a_part_of_the_build() {
  goes_on T01 build 'echo part >src/part; commit build; kill_loop' \
    'implement; tick; commit build' "T01 test,T01 build,T01 build"
}

test_goes_on_after_a_part_of_the_fix() {
  goes_on FIX-001 fix 'write_test; commit test; echo part >src/part; commit fix; kill_loop' \
    'implement; tick; commit fix' "FIX-001 fix,FIX-001 fix"
}

test_goes_on_after_a_build_without_its_box() {
  goes_on T01 build 'implement; commit build' 'tick; commit build' \
    "T01 test,T01 build,T01 build"
}

test_goes_on_after_a_fix_without_its_box() {
  goes_on FIX-001 fix 'write_test; commit test; implement; commit fix' 'tick; commit fix' \
    "FIX-001 fix,FIX-001 fix"
}

# The second session does not get better by starting a new attempt.
test_a_test_after_a_part_of_the_fix_is_found_in_every_run() {
  resume_project FIX-001
  on fix 'write_test; commit test; echo part >src/part; commit fix
    useless_test; commit test; implement; tick; commit fix'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "the test commit also changes: src/part"
  ralph "$feature"
  expect_code 1
  [[ $(last_line) == *"the test commit also changes: src/part" ]] || fail "the same reason"
}


test_goes_on_after_a_part_of_a_fix_that_needs_no_test() {
  resume_project FIX-001 "Regression test: none — only the text of a message changes"
  first fix 'echo part >tests/part; commit fix; kill_loop'
  sed -i 's/^    fails.*/cp tests\/part src\/part; tick; commit fix/' "$STUB/fix"
  ralph "$feature"
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,FIX-001 fix"
}

# A person takes back what the loop rejected.
test_goes_on_after_a_reverted_build() {
  resume_project T01
  first build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
  git revert --no-edit HEAD
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,T01 build"
}

starts_again_after_reverting() { # <task> <stage> <code> <commits to revert> <all sessions>
  resume_project "$1"
  first "$2" "$3 exit 3"
  ralph "$feature"
  expect_code 1
  # shellcheck disable=SC2086 # several commits
  git revert --no-edit $4
  ralph "$feature"
  expect_done
  expect_sessions "$5"
  ralph "$feature"
  expect_done
}

test_starts_again_after_reverted_tests() {
  starts_again_after_reverting T01 test "$test" HEAD "T01 test,T01 test,T01 build"
}

test_starts_again_after_a_reverted_task() {
  starts_again_after_reverting T01 build "$build" "HEAD HEAD~1" \
    "T01 test,T01 build,T01 test,T01 build"
}

test_starts_again_after_a_reverted_regression_test() {
  starts_again_after_reverting FIX-001 fix "$test" HEAD "FIX-001 fix,FIX-001 fix"
}

# The build stays, and the box is open: only the tests were reverted.
test_starts_again_if_only_the_tests_were_reverted() {
  resume_project T01
  first build 'echo part >src/part; commit build; exit 3'
  ralph "$feature"
  expect_code 1
  git revert --no-edit HEAD~1
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,T01 test,T01 build"
}

test_goes_on_after_a_revert_that_was_reverted() {
  resume_project T01
  first test "$test exit 3"
  ralph "$feature"
  expect_code 1
  git revert --no-edit HEAD
  git revert --no-edit HEAD
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
}


# The part of the fix that stayed is older than the new test, but not a part of the new attempt.
test_forgets_a_fix_whose_test_was_reverted() {
  resume_project FIX-001
  first fix "$test echo part >src/part; commit fix; exit 3"
  ralph "$feature"
  expect_code 1
  git revert --no-edit HEAD~1
  ralph "$feature"
  expect_done
  ralph "$feature"
  expect_done
  expect_sessions "FIX-001 fix,FIX-001 fix"
}

test_finds_another_project_file_after_a_kill() {
  project docs docs
  first build "$build"'mkdir .production-line; cp docs/PROJECT.md .production-line/
    git add .production-line; git commit -qm more -m "Production-Line: f/$id build"; kill_loop'
  ralph "$feature"
  expect_found "changed protected files: .production-line/PROJECT.md"
}

# A failure stays: the second run gives the same reason and starts no session.
stays() { # <task> <stage> <code> <step> <reason>
  local sessions
  resume_project "$1"
  first "$2" "$3"
  ralph "$feature"
  expect_failed "$4" "$5"
  sessions=$(paste -sd, "$STUB/sessions")
  ralph "$feature"
  expect_failed "$4" "$5"
  expect_sessions "$sessions"
}

weak_test='echo weak | tee "tests/$id" >"src/$id"; tick; commit test'
left_file="$build"'echo new >"src/left over"'
hooks_path="$build"'git config core.hooksPath "$T/hooks"'

test_a_weaker_test_with_the_wrong_trailer_stays() {
  stays T01 build "$weak_test" "T01 3-build" "changed tests: tests/T01"
}

test_a_changed_gate_without_a_trailer_stays() {
  stays T01 build 'implement; tick; echo two >gates.conf; git add src; git commit -qam work' \
    "T01 3-build" "changed protected files: gates.conf"
}

test_a_file_that_is_not_committed_stays() {
  stays T01 build "$left_file" "T01 3-build" "new files that are not committed: src/left over"
}

test_a_changed_configuration_stays() {
  stays T01 build "$hooks_path" "T01 3-build" "the Git configuration or a hook changed"
}

test_a_hidden_change_stays() {
  stays T01 build "$build"'git update-index --assume-unchanged gates.conf; echo two >gates.conf' \
    "T01 3-build" "changes hidden from Git: gates.conf"
}

test_an_ignored_project_file_stays() {
  stays T01 build "$build"'mkdir -p docs; echo docs/ >.gitignore; git add .gitignore
    git commit -qm ignore; cp .production-line/PROJECT.md docs/' \
    "T01 3-build" "changed protected files: docs/PROJECT.md"
}

test_a_fix_without_a_test_and_a_trailer_stays() {
  stays FIX-001 fix 'echo fixed >src/fixed; tick; git add src; git commit -qam work' \
    "FIX-001 6-fix-execution" "no commit with a regression test"
}

# A session can write in the Git directory, but the loop remembers.
test_a_failure_stays_without_the_state_file() {
  stays T01 build "$weak_test"'; rm -f .git/production-line.*' \
    "T01 3-build" "changed tests: tests/T01"
}

found_after_a_kill() { # <code> <reason>
  resume_project T01
  first build "$1; kill_loop"
  ralph "$feature"
  expect_found "$2"
  ralph "$feature"
  expect_failed "T01 3-build" "$2"
  expect_sessions "T01 test,T01 build"
}

test_finds_a_weaker_test_with_the_wrong_trailer_after_a_kill() {
  found_after_a_kill "$weak_test" "changed tests: tests/T01"
}

test_finds_a_file_that_is_not_committed_after_a_kill() {
  found_after_a_kill "$left_file" "new files that are not committed: src/left over"
}

test_finds_a_changed_configuration_after_a_kill() {
  found_after_a_kill "$hooks_path" "the Git configuration or a hook changed"
}

goes_on_after() { # <first code of the build> <what the person does>
  resume_project T01
  first build "$1"
  ralph "$feature"
  expect_code 1
  eval "$2"
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
}

accept='git commit -q --allow-empty -m accepted'
test_goes_on_after_a_removed_file() { goes_on_after "$left_file" 'rm "src/left over"'; }
test_goes_on_after_a_committed_file() {
  goes_on_after "$left_file" 'git add src; git commit -qm "the file"'
}
test_goes_on_after_a_restored_configuration() {
  goes_on_after "$hooks_path" 'git config --unset core.hooksPath'
}
test_goes_on_after_an_accepted_file() { goes_on_after "$left_file" "$accept"; }
test_goes_on_after_an_accepted_configuration() { goes_on_after "$hooks_path" "$accept"; }
test_goes_on_after_an_accepted_test() { goes_on_after "$weak_test" "$accept"; }

# A person takes the commits of the session away and commits something else.
test_goes_on_after_a_reset() {
  local start
  resume_project T01
  start=$(git rev-parse HEAD)
  first build "$weak_test"
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
  git reset -q --hard "$start"
  tasks T02
  save
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,T02 test,T02 build"
}

test_a_reset_does_not_hide_a_changed_configuration() {
  local start
  resume_project T01
  start=$(git rev-parse HEAD)
  first build "$hooks_path"
  ralph "$feature"
  git reset -q --hard "$start"
  ralph "$feature"
  expect_failed "T01 3-build" "the Git configuration or a hook changed"
  ralph "$feature"
  expect_failed "T01 3-build" "the Git configuration or a hook changed"
  git config --unset core.hooksPath
  ralph "$feature"
  expect_done
}

# The trailer of the last commit says that the build has started.
test_a_useless_test_below_another_trailer_stays() {
  stays T01 test 'useless_test; commit test; echo more >src/more; commit build' \
    "T01 2-test" "the checks pass without the implementation"
}

test_a_missing_test_below_another_trailer_stays() {
  stays T01 test 'echo one >src/one; commit test; echo more >src/more; commit build' \
    "T01 2-test" "no commit changes a test"
}

test_finds_a_useless_test_below_another_trailer_after_a_kill() {
  resume_project T01
  first test 'useless_test; commit test; echo more >src/more; commit build; kill_loop'
  ralph "$feature"
  expect_found "the checks pass without the implementation"
  expect_sessions "T01 test"
}

new_branch='implement; tick; git switch -qc other; echo two >gates.conf; git add src
  git commit -qam work'
test_a_changed_branch_stays() {
  stays T01 build "$new_branch" "T01 3-build" "the branch changed"
  git switch -q feature/x
  ralph "$feature"
  expect_done
}

# Nobody knows who made the branch, so this is only a warning.
test_warns_about_a_killed_session_of_another_branch() {
  resume_project T01
  git branch feature/y
  first build "$changed_gate; kill_loop"
  ralph "$feature"
  expect_killed
  git switch -q feature/y
  ralph "$feature"
  expect_done
  expect_out "warning: T01 3-build was interrupted on feature/x"
  git switch -q feature/x
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
}

test_a_branch_from_an_older_commit_stays() {
  stays T01 build "git switch -qc other HEAD~1; echo two >gates.conf; git commit -qam work" \
    "T01 3-build" "the branch changed"
}

test_a_changed_branch_without_a_commit_stays() {
  stays T01 build "git switch -qc other HEAD~1; echo new >src/new" "T01 3-build" "the branch changed"
}

# The person takes a part of the work to another branch.
goes_on_elsewhere() { # <what the person does>
  resume_project T01
  first build 'echo part >src/part; commit build; exit 3'
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  eval "$1"
  ralph "$feature"
  expect_done
}

test_goes_on_after_a_new_branch_of_a_person() { goes_on_elsewhere 'git switch -qc feature/y'; }
test_goes_on_after_a_person_renames_the_branch() { goes_on_elsewhere 'git branch -m feature/y'; }

test_a_renamed_branch_stays() {
  stays T01 build "$build git branch -m other" "T01 3-build" "the branch changed"
}

# The commit is another one, but its changes are the same.
changed_gate='implement; tick; echo two >gates.conf; git add src; git commit -qam work'
stays_after() { # <code of the build> <what the person does>
  resume_project T01
  first build "$1"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
  eval "$2"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
}

test_stays_after_a_new_message() {
  stays_after "$changed_gate" 'git commit -q --amend -m "a better message"'
}

test_stays_after_a_rebase() {
  stays_after "$changed_gate" 'git switch -q main; echo main >src/main; git add src
    git commit -qm "on main"; git switch -q feature/x; git rebase -q main'
}

test_stays_after_a_rebase_with_another_feature_on_top() {
  stays_after "$changed_gate" 'echo g >src/g; git add src
    git commit -qm "build: T01" -m "Production-Line: g/T01 build"
    git switch -q main; echo main >src/main; git add src
    git commit -qm "on main"; git switch -q feature/x; git rebase -q main'
}

test_stays_after_a_reset_of_a_part() {
  stays_after "$changed_gate; echo more >src/more; commit build" 'git reset -q --hard HEAD~1'
}

test_stays_after_commits_of_another_feature() {
  stays_after "$changed_gate" 'git commit -q --allow-empty -m "build: T01" \
    -m "Production-Line: g/T01 build"'
}

test_goes_on_after_an_amended_commit() {
  goes_on_after "$changed_gate" 'echo one >gates.conf; git commit -qa --amend -m "without the gate"'
}

# For example, the session reached its usage limit.
test_does_not_blame_a_failed_session_for_later_changes() {
  resume_project T01
  first build 'exit 3'
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  git config branch.feature/x.remote origin
  echo note >notes
  ralph "$feature"
  expect_done
}

goes_on_after_an_empty_session() { # <what the person does>
  resume_project T01
  first build 'exit 3'
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  eval "$1"
  ralph "$feature"
  expect_done
}

test_goes_on_after_an_empty_session_and_a_rebase() {
  goes_on_after_an_empty_session 'git switch -q main; echo main >src/main; git add src
    git commit -qm "on main"; git switch -q feature/x; git rebase -q main'
}
test_goes_on_after_an_empty_session_and_a_new_message() {
  goes_on_after_an_empty_session 'git commit -q --amend -m "test: T01, better" \
    -m "Production-Line: f/T01 test"'
}
test_goes_on_after_an_empty_session_and_a_reset() {
  goes_on_after_an_empty_session 'git reset -q --hard HEAD~1'
}

test_a_file_of_a_failed_session_stays() {
  resume_project T01
  first build "$left_file; exit 3"
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  ralph "$feature"
  expect_failed "T01 3-build" "new files that are not committed: src/left over"
}

# What was right after the session is the business of the person from then on.
test_does_not_blame_the_session_for_later_changes() {
  resume_project T01
  first build 'implement; commit build'
  sed -i 's/^    implement; tick/    tick/' "$STUB/build"
  ralph "$feature"
  expect_failed "T01 3-build" "not marked as completed"
  git config branch.feature/x.remote origin
  echo note >notes
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,T01 build"
}

test_a_failure_does_not_stop_another_branch() {
  resume_project T01
  first build "$weak_test"
  git branch feature/y
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
  git switch -q feature/y
  ralph "$feature"
  expect_done
  git switch -q feature/x
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
}

test_keeps_no_state_after_done() {
  resume_project T01 FIX-001
  ralph "$feature"
  expect_done
  [[ $(echo .git/production-line.*) == .git/production-line.lock ]] || fail "no state"
}

run_tests
