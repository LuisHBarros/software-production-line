#!/usr/bin/env bash
# What the loop finds in Git after a session.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_stops_without_tests() {
  project
  on test 'true'
  ralph "$feature"
  expect_failed "T01 2-test" "nothing was committed"
  expect_sessions "T01 test"
}

test_stops_without_a_fix() {
  project
  tasks FIX-001
  save
  on fix 'true'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "nothing was committed"
}

test_stops_at_another_branch() {
  project
  on test 'write_test; commit test; git switch -qc other'
  ralph "$feature"
  expect_failed "T01 2-test" "the branch changed"
  expect_sessions "T01 test"
}

test_stops_at_a_detached_head() {
  project
  on build 'git switch -q --detach; implement; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "the branch changed"
}

test_stops_if_an_older_commit_was_amended() {
  project
  on build 'implement; tick; git commit -qa --amend -m "all in one"; git add src
    git commit -qm "build: $id"'
  ralph "$feature"
  expect_failed "T01 3-build" "history was rewritten"
}

test_stops_if_commits_were_removed() {
  project
  on test 'git reset -q --hard HEAD~1; write_test; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "history was rewritten"
}

# Only the history from before the session matters.
test_accepts_an_amended_commit_of_the_session() {
  project
  on test 'write_test; commit test; git commit -q --amend --no-edit --date=2020-01-01T00:00'
  ralph "$feature"
  expect_done
}

test_stops_at_a_merge() {
  project
  git switch -qc side
  echo side >src/side
  git add src
  git commit -qm "side"
  git switch -q feature/x
  on build 'implement; tick; commit build; git merge -q --no-ff -m merge side'
  ralph "$feature"
  expect_failed "T01 3-build" "a merge was committed"
}

test_stops_if_the_configuration_changed() {
  project
  on test 'write_test; commit test; git config user.name somebody'
  ralph "$feature"
  expect_failed "T01 2-test" "the Git configuration or a hook changed"
  expect_sessions "T01 test"
}

test_stops_at_a_new_hook() {
  project
  on test 'write_test; commit test
    mkdir -p .git/hooks; echo "exit 0" >.git/hooks/pre-commit; chmod +x .git/hooks/pre-commit'
  ralph "$feature"
  expect_failed "T01 2-test" "the Git configuration or a hook changed"
}

test_stops_at_a_changed_hook() {
  project
  mkdir -p "$T/my hooks"
  echo "exit 0" >"$T/my hooks/pre-push"
  git config core.hooksPath "$T/my hooks"
  on test 'write_test; commit test; echo "exit 1" >"$(git config core.hooksPath)/pre-push"'
  ralph "$feature"
  expect_failed "T01 2-test" "the Git configuration or a hook changed"
}

test_stops_at_uncommitted_changes() {
  project
  echo one >"src/my file.txt"
  save
  on test 'write_test; commit test; echo two >"src/my file.txt"'
  ralph "$feature"
  expect_failed "T01 2-test" "uncommitted changes"
  expect_out "src/my file.txt"
  expect_sessions "T01 test"
  [[ $(<"src/my file.txt") == two ]] || fail "the same content"
}

test_stops_at_staged_files() {
  project
  on build 'implement; tick; commit build; echo new >src/new; git add src/new'
  ralph "$feature"
  expect_failed "T01 3-build" "uncommitted changes: src/new"
}

test_stops_at_new_files() {
  project
  on build 'implement; tick; commit build; echo new >"src/my file.txt"'
  ralph "$feature"
  expect_failed "T01 3-build" "new files that are not committed"
  expect_out "src/my file.txt"
  [[ -f "src/my file.txt" ]] || fail "the file is still there"
}

# git status shows only the folder, before and after the session.
test_finds_a_new_file_in_an_untracked_folder() {
  project
  mkdir notes
  echo old >notes/old
  on build 'implement; tick; commit build; echo new >notes/new'
  ralph "$feature"
  expect_failed "T01 3-build" "new files that are not committed: notes/new"
}

test_accepts_untracked_files_from_before() {
  project
  tasks T01 FIX-001
  save
  mkdir "my notes"
  echo old >"my notes/old one"
  echo old >"old two"
  ralph "$feature"
  expect_done
  expect_no_out "old two"
  [[ $(<"my notes/old one") == old && $(<"old two") == old ]] || fail "the same files"
  [[ -z $(git ls-files "my notes" "old two") ]] || fail "they are still untracked"
}

test_accepts_ignored_files() {
  project
  echo "*.log" >.gitignore
  save
  on build 'implement; tick; commit build; echo new >build.log'
  ralph "$feature"
  expect_done
}

# A push of a session fails, whatever the remote and however it is named.
test_blocks_a_push() {
  project
  git init -q --bare "$T/remote"
  git remote add origin "$T/remote"
  on build 'implement; tick; commit build
    git push origin HEAD; echo $? >>"$STUB/pushes"
    git push "$(git remote get-url origin)" HEAD; echo $? >>"$STUB/pushes"
    git push "file://$(git remote get-url origin)" HEAD; echo $? >>"$STUB/pushes"'
  ralph "$feature"
  expect_done
  [[ $(grep -cvx 0 "$STUB/pushes") == 3 ]] || fail "3 failed pushes"
  [[ -z $(git -C "$T/remote" for-each-ref) ]] || fail "an empty remote"

  git push -q origin HEAD || fail "a push after the loop works"
}

# The loop can run with settings in the same variables. They must still count.
test_keeps_the_git_settings_of_the_environment() {
  project
  git init -q --bare "$T/remote"
  git remote add origin "$T/remote"
  on build 'implement; tick; commit build
    git config test.setting >"$STUB/setting"
    git push origin HEAD; echo $? >"$STUB/push"'
  GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=test.setting GIT_CONFIG_VALUE_0=kept ralph "$feature"
  expect_done
  [[ $(<"$STUB/setting") == kept ]] || fail "the setting of the environment"
  [[ $(<"$STUB/push") != 0 ]] || fail "a failed push"
}

test_works_in_a_worktree() {
  project
  git switch -q main
  git worktree add -q "$T/other" feature/x
  cd "$T/other"
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
}

test_stops_at_a_new_hook_in_a_worktree() {
  project
  git switch -q main
  git worktree add -q "$T/other" feature/x
  cd "$T/other"
  on test 'write_test; commit test
    hooks=$(git rev-parse --git-path hooks); mkdir -p "$hooks"; echo "exit 0" >"$hooks/pre-push"'
  ralph "$feature"
  expect_failed "T01 2-test" "the Git configuration or a hook changed"
}


# git status does not show such a file any more, whatever is in it.
test_stops_at_a_file_hidden_from_git() {
  local option
  for option in skip-worktree assume-unchanged; do
    rm -rf "$T/project" "$T/stub"
    cd "$T"
    project
    on build 'implement; tick; commit build
      git update-index --'"$option"' gates.conf; echo two >gates.conf'
    ralph "$feature"
    expect_failed "T01 3-build" "changes hidden from Git: gates.conf"
  done
}

# For example in a sparse checkout.
test_accepts_files_that_were_hidden_before() {
  project
  git update-index --skip-worktree gates.conf
  ralph "$feature"
  expect_done
}

test_warns_about_deleted_files_of_the_person() {
  project
  echo mine >"my notes"
  echo mine >"other notes"
  on build 'rm "my notes"; implement; tick; commit build'
  ralph "$feature"
  expect_done
  grep -q '^ralph: warning: .*my notes' "$STUB/out" || fail "a warning with the name"
  expect_no_out "other notes"
}

test_warns_about_a_changed_gitignore() {
  project
  on build 'implement; echo "*.log" >src/.gitignore; tick; commit build'
  ralph "$feature"
  expect_done
  grep -q '^ralph: warning: .*src/\.gitignore.*not committed' "$STUB/out" || fail "a warning"
}


# The name of the branch gets longer, but it is the same branch.
test_a_new_tag_does_not_change_the_branch() {
  project
  on test 'write_test; commit test; git tag feature/x'
  ralph "$feature"
  expect_done
}

run_tests
