#!/usr/bin/env bash
# scripts/ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]
# Run it in the project to work on. Works through the open tasks of <feature-dir>/TASKS.md,
# each stage in a fresh session of the agent: T tasks with stages 2 and 3, FIX tasks with
# stage 6. It stops at the first task that is not finished. It never pushes, reviews or
# approves. The agent is adapters/<name>.sh or a path, by default $PRODUCTION_LINE_AGENT.
# The last line is the result: "ralph: DONE", "ralph: LIMIT" or "ralph: FAILED".
set -euo pipefail
shopt -s inherit_errexit

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

# Where the loop is, for the message about a failure.
step="before the first session"
tests=()    # Test paths
commits=()  # of the current task, the oldest first
finished=() # "T01: <commit> <commit>"
child=      # the command that has a time limit
marker=PL_LOOP_$$_$RANDOM # a variable that only the processes of this loop have
lock=       # the file descriptor of the lock
detached=   # set while the loop looks at an older commit
left=       # the last commit of the branch, while it is set
session=()  # what is known about a session that is not accepted yet, like "task=T01"
state=      # the file with the same, for the next run
ending=     # set at the end of the loop
report=     # the last test report
passing=    # the last commit that had a report without failures
passing_report=
tests_alone= # a commit without a branch, with only the changes of the tests of a task
judged=     # the task of an earlier session, if its red was judged in this run
scratch=    # a directory for reports, while they are needed as files
# The places where the scripts look for it. No session can add one.
project_files=(.production-line/PROJECT.md docs/PROJECT.md)
project_override=${PRODUCTION_LINE_DIR:-}
declare -A protected_commands=()

main() {
  local id
  read_arguments "$@"
  exec 2>&1
  trap 'fail "an unexpected error"' EXIT
  trap 'fail "interrupted"' INT TERM HUP

  command -v timeout >/dev/null || fail "timeout is not installed"
  lock_worktree
  require_branch
  require_approved_artifacts
  read_settings
  require_feature_branch
  require_no_changes
  require_current_sources

  state=$(state_file)
  check_last_session
  id=$(next_task)
  find_interrupted_work "$id"
  if ((${#commits[@]} == 0)); then
    checks_pass || fail_at_the_start
    require_passing_tests
  elif [[ $id == T* ]]; then
    [[ $judged == "$id" ]] || judge_earlier_red "$id"
  elif [[ $(trailer_of "${commits[-1]}") == "$id test" ]]; then
    if checks_pass; then fail "$id: the checks pass without the implementation"; fi
  fi # with a part of the implementation, both are possible

  while [[ -n $id ]]; do
    ((${#finished[@]} < max)) ||
      end 0 "LIMIT: ${#finished[@]} tasks finished, next is $id"
    ((${#finished[@]} == 0)) || step="before $id"
    require_ready "$id"
    run_task "$id"
    id=$(next_task)
  done
  end 0 "DONE: no open tasks"
}

fail_at_the_start() {
  list ls-files -z --others --exclude-standard
  ((${#files[@]} == 0)) || warn "files that are not committed, maybe left by an interrupted" \
    "session: $(joined "${files[@]}")"
  fail "the checks fail"
}

# With commits from an earlier run, the tests of the task are there already, and maybe a part
# of the implementation.
run_task() { # <task>
  if ((${#commits[@]} == 0)) && needs_red "$1"; then require_passing_tests; fi
  if [[ $1 == T* ]]; then
    if ((${#commits[@]} == 0)); then
      run_session "$1" 2-test
      judge_red "$1"
      accept_session
    fi
    run_session "$1" 3-build
    is_ticked "$1" || fail "not marked as completed"
  else
    run_session "$1" 6-fix-execution
    is_ticked "$1" || fail "not marked as completed"
    check_fix "$1"
  fi
  checks_pass || fail "the checks fail"
  accept_session
  finished+=("$1: $(git show -s --format=%h "${commits[@]}" | paste -sd' ' -)")
  commits=()
}

run_session() { # <task> <stage>
  local text count file
  step="$1 $2"
  text=$(session_text "$1" "$2")
  count=${GIT_CONFIG_COUNT:-0}

  session=("feature=$feature" "branch=$branch" "task=$1" "stage=$2" "project=$project")
  session+=("before=$(git rev-parse HEAD)" "settings=$(git_settings)")
  session+=("${commits[@]/#/earlier=}")
  list ls-files -z --others --exclude-standard
  session+=("${files[@]/#/untracked=}")
  list_hidden
  session+=("${files[@]/#/hidden=}")
  for file in "${project_files[@]}"; do [[ -e $file ]] || session+=("missing=$file"); done
  save_session || fail "cannot write $state"

  echo "== $step"
  # The last three make Git replace every URL that it pushes to.
  limited "$stage_timeout" \
    env PL_TASK="$1" PL_STAGE="$2" PL_ALLOWED_COMMANDS="$(allowed_commands)" \
    GIT_CONFIG_COUNT=$((count + 1)) \
    "GIT_CONFIG_KEY_$count=url.push-is-blocked://.pushInsteadOf" "GIT_CONFIG_VALUE_$count=" \
    "$adapter" "${agent_arguments[@]}" <<<"$text"
  ! took_too_long || fail "the session took longer than $stage_timeout"
  ((status == 0)) || fail "the session failed (exit $status)"
  check_branch
  [[ $(git rev-parse HEAD) != "$(recorded before)" ]] || fail "nothing was committed"
  check_session
}

# Everything that the session must not have done. Puts its commits in commits, after those of
# the task from earlier sessions.
check_session() {
  local task stage before new commit
  task=$(recorded task)
  stage=$(recorded stage)
  before=$(recorded before)
  check_branch
  git merge-base --is-ancestor "$before" HEAD || fail "history was rewritten"
  look_around
  [[ -z $problem ]] || fail "$problem"
  require_no_changes

  mapfile -t commits < <(recorded earlier)
  new=$(git rev-list --reverse "$before..$(ended)")
  for commit in $new; do
    check_commit "$commit" "$task" "$stage"
    warn_about "$commit" "$task"
    commits+=("$commit")
  done
}

check_branch() {
  [[ $(git symbolic-ref -q HEAD) == "refs/heads/$(recorded branch)" ]] || fail "the branch changed"
}

# What a session can change without a commit. Sets problem, or forgets how it was before: what
# changes from then on is not the work of the session.
look_around() {
  local entry before untracked missing=() rest=()
  problem=
  before=$(recorded settings)
  [[ -n $before ]] || return 0
  if [[ $(git_settings) != "$before" ]]; then
    problem="the Git configuration or a hook changed"
    return
  fi
  # Also if Git ignores it, because the next run would read it.
  list_recorded missing
  for entry in "${files[@]}"; do
    [[ ! -e $entry ]] || { problem="changed protected files: $entry"; return; }
  done
  list_recorded hidden
  rest=("${files[@]}")
  list_hidden
  except "${rest[@]}"
  ((${#files[@]} == 0)) || { problem="changes hidden from Git: $(joined "${files[@]}")"; return; }
  list_recorded untracked
  untracked=("${files[@]}")
  list ls-files -z --others --exclude-standard
  except "${untracked[@]}"
  ((${#files[@]} == 0)) ||
    { problem="new files that are not committed: $(joined "${files[@]}")"; return; }

  for entry in "${untracked[@]}"; do
    [[ -e $entry || -L $entry ]] || missing+=("$entry")
  done
  ((${#missing[@]} == 0)) ||
    warn "the session deleted files that were not in Git: $(joined "${missing[@]}")"

  rest=()
  for entry in "${session[@]}"; do
    [[ $entry == @(settings|untracked|hidden|missing)=* ]] || rest+=("$entry")
  done
  session=("${rest[@]}")
  save_session || fail "cannot write $state"
}

# What is allowed, but worth a look.
warn_about() { # <commit> <task>
  local id
  id=$(git rev-parse --short "$1")
  [[ " $2 test $2 build $2 fix " == *" $(trailer_of "$1") "* ]] ||
    warn "$id has no trailer, so a new run cannot continue there"
  list_committed "$1" ":(glob)**/.gitignore"
  ((${#files[@]} == 0)) ||
    warn "$id changes $(joined "${files[@]}"): look for files that are not committed"
  ((${#tests[@]})) || return 0
  # A test that only moved is not deleted.
  list diff-tree -r --name-only -M --diff-filter=D -z "$1^" "$1" -- "${tests[@]}"
  ((${#files[@]} == 0)) || warn "$id deletes tests: $(joined "${files[@]}")"
}

# False if the checks fail. Checks that take too long say nothing, so they are an error.
checks_pass() {
  require_same_command Check
  limited "$check_timeout" "$here/check.sh" </dev/null
  ! took_too_long || fail "the checks took longer than $check_timeout"
  list_changes
  ((${#files[@]} == 0)) || fail "the checks change tracked files: $(joined "${files[@]}")"
  ((status == 0))
}

# Puts the result of each test in report. In a variable, because a session could change a file.
make_report() {
  local reason
  require_same_command "Test report"
  scratch=$(mktemp -d)
  # The inner shell redirects, because a signal in limited prints the last line of the loop.
  # shellcheck disable=SC2016 # code for the inner shell
  limited "$check_timeout" bash -c '"$1" >"$2/report" 2>"$2/output"' - \
    "$here/test-report.sh" "$scratch" </dev/null
  cat "$scratch/output"
  ! took_too_long || fail "the test report took longer than $check_timeout"
  list_changes
  ((${#files[@]} == 0)) ||
    fail "the test report changes tracked files: $(joined "${files[@]}")"
  if ((status != 0)); then
    # The script ends with the reason. What the tests print is above it, or before it on the
    # same line.
    reason=$(tail -n 1 "$scratch/output")
    fail "the test report is not valid: ${reason#*test-report: }"
  fi
  report=$(<"$scratch/report")
  rm -rf "$scratch"
  scratch=
}

# Otherwise nobody could tell later if a test fails because of a task. Keeps the report of the
# commit, because the red of the task is compared with it.
require_passing_tests() {
  local commit ids failing
  commit=$(git rev-parse HEAD)
  [[ $commit != "$passing" ]] || return 0
  make_report
  ids=$(sed -nE $'s/^(failed|error)\t//p' <<<"$report")
  if [[ -n $ids ]]; then
    mapfile -t failing <<<"$ids"
    fail "tests fail before the change: $(joined "${failing[@]}")"
  fi
  passing=$commit
  passing_report=$report
}

# --- The red of a task

# Stage 3 starts, and a fix is accepted, only if the tests in commits ran and failed, twice with
# the same results. The verdict comes from the commits alone, so that a new run comes to the same
# one.
judge_red() { # <task>
  local tests=()
  local earlier_project PRODUCTION_LINE_DIR=$PRODUCTION_LINE_DIR
  local before after first second alone='' reasons evidence verdict="red is valid"
  local passed="the checks pass without the implementation"
  [[ $1 == T* ]] || passed="the checks pass on the test commit"
  read_earlier_test_paths "${commits[0]}"
  PRODUCTION_LINE_DIR=${earlier_project%/*}
  leave_out_commits_on_top "$1"
  require_a_test
  before=$(git rev-parse "${commits[0]}^")
  after=${commits[-1]}
  evidence=$(git rev-parse --absolute-git-dir)/production-line-red/${feature##*/}-$1
  # If there is no verdict now, nobody should take an old one for it.
  rm -f "$evidence" || fail "cannot write $evidence"

  if [[ $before != "$passing" ]]; then
    go_to "$before"
    require_passing_tests
  fi
  go_to "$after"
  if checks_pass; then fail "$passed"; fi
  make_report
  first=$report
  make_report
  second=$report
  if ((${#tests[@]})) && only_earlier_tests_failed "$passing_report" "$first"; then
    commit_tests_alone "$before" "$after"
    go_to "$tests_alone"
    make_report
    alone=$report
  fi
  back_to_branch || fail "git switch $branch failed"

  scratch=$(mktemp -d)
  printf '%s\n' "$passing_report" >"$scratch/before"
  printf '%s\n' "$first" >"$scratch/first"
  printf '%s\n' "$second" >"$scratch/second"
  # As they were before the session, so that it cannot give itself an exception.
  git show "$before:$tasks" | red_exceptions "$1" >"$scratch/exceptions"
  [[ -z $alone ]] || printf '%s\n' "$alone" >"$scratch/alone"
  reasons=$(red_reasons "$1")
  [[ -z $reasons ]] || verdict="red is not valid"
  save_evidence "$1" || fail "cannot write $evidence"
  rm -rf "$scratch"
  scratch=

  echo "ralph: $1: $verdict: ${evidence#"$PWD"/}"
  [[ -z $reasons ]] || fail "$verdict: ${reasons//$'\n'/; }"
}

# True if tests failed, and all of them were there before the change. Then only the report of
# the tests alone can show that the changes of the tests make one of them fail.
only_earlier_tests_failed() { # <report before> <report with the tests>
  local failed
  failed=$(sed -n $'s/^failed\t//p' <<<"$2")
  [[ -n $failed ]] && ! grep -qvxFf <(sed -n $'s/^[a-z]*\t//p' <<<"$1") <<<"$failed"
}

# Puts in tests_alone a commit without a branch: the first commit with the changes that the
# second one has under Test paths.
commit_tests_alone() { # <before> <with the tests>
  local meta path mode id tree index
  scratch=$(mktemp -d)
  index=$scratch/index
  GIT_INDEX_FILE=$index git read-tree "$1" || fail "cannot read the commit $1"
  git diff-tree -r -z --no-renames "$1" "$2" -- "${tests[@]}" |
    while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
      # ":<mode> <mode> <object> <object> <status>". The mode 0 takes a path out.
      read -r _ mode _ id _ <<<"$meta"
      printf '%s %s\t%s\0' "$mode" "$id" "$path"
    done | GIT_INDEX_FILE=$index git update-index -z --index-info ||
    fail "cannot apply the changes of the tests to $1"
  tree=$(GIT_INDEX_FILE=$index git write-tree) || fail "cannot write the changes of the tests"
  tests_alone=$(git commit-tree "$tree" -p "$1" -m "tests only") ||
    fail "cannot commit the changes of the tests"
  rm -rf "$scratch"
  scratch=
}

# Why red is not valid, with one reason on each line, or nothing if it is. Reads the files of
# judge_red.
red_reasons() { # <task>
  local found run commit
  # Later nobody could tell such a commit from one of a person.
  if [[ $1 == T* ]]; then
    for commit in "${commits[@]}"; do
      [[ $(trailer_of "$commit") == "$1 test" ]] ||
        echo "$(git rev-parse --short "$commit") does not have the trailer of stage 2"
    done
  fi
  local files=("$scratch"/{before,first,exceptions})
  [[ ! -f $scratch/alone ]] || files+=("$scratch/alone")
  found=$("$here/red.sh" "${files[@]}" 2>&1) ||
    printf '%s\n' "${found:-red.sh failed}"
  for run in first second; do LC_ALL=C sort "$scratch/$run" >"$scratch/$run.sorted"; done
  # comm puts a tab before the lines that only the second run has.
  LC_ALL=C comm -3 "$scratch/first.sorted" "$scratch/second.sorted" |
    LC_ALL=C sed -E $'s/^\t?[^\t]*\t/two runs had different results: /' | LC_ALL=C sort -u
}

# After a kill, the commits on top that have no trailer and change no test count as those of a
# person: they have no effect on the red of stage 2 below them. So every run judges the same
# commits.
leave_out_commits_on_top() { # <task>
  local count=${#commits[@]} commit
  [[ $1 == T* && -n $(recorded unsure) ]] || return 0
  ((${#tests[@]})) || return 0 # nothing shows that a commit changes no test
  while ((count)); do
    commit=${commits[count - 1]}
    [[ -z $(git show -s --format='%(trailers:key=Production-Line)' "$commit") ]] || break
    list_committed "$commit" "${tests[@]}"
    ((${#files[@]} == 0)) || break
    count=$((count - 1))
  done
  for commit in "${commits[@]:0:count}"; do
    [[ $(trailer_of "$commit") != "$1 test" ]] || { commits=("${commits[@]:0:count}"); return; }
  done
}

# For a person, with the variables and files of judge_red. It does not have the output of the
# tests, which can contain secrets.
save_evidence() { # <task>
  mkdir -p "${evidence%/*}" &&
    {
      printf '%s\n' "$feature $1: $verdict" "" "Before the tests: $before" \
        "With the tests: $after"
      [[ -z $reasons ]] || printf '\n%s\n' "Reasons:" "$reasons"
      printf '\n%s\n\n' "Report before the tests:"
      cat "$scratch/before"
      printf '\n%s\n\n' "Report with the tests, first run:"
      cat "$scratch/first"
      printf '\n%s\n\n' "Report with the tests, second run:"
      cat "$scratch/second"
      [[ ! -f $scratch/alone ]] || {
        printf '\n%s\n\n' "Report with only the changes of the tests:"
        cat "$scratch/alone"
      }
    } >"$evidence.new" &&
    mv -f "$evidence.new" "$evidence"
}

# For commits of an earlier run. Those of stage 2 end before the first one with another trailer.
judge_earlier_red() { # <task>
  local all=("${commits[@]}") commit
  step="$1 2-test"
  commits=()
  for commit in "${all[@]}"; do
    [[ $(trailer_of "$commit") == "$1 test" ]] || break
    commits+=("$commit")
  done
  judge_red "$1"
  commits=("${all[@]}")
  step="before the first session"
}

# --- What a session may commit

# The same rules after a session and at the start of the loop, one commit at a time.
check_commit() { # <commit> <task> <stage>
  ! git rev-parse -q --verify "$1^2" >/dev/null || fail "a merge was committed"
  check_protected_files "$1" "$2"
  check_box "$1" "$2" "$3"
  [[ $3 != 3-build ]] || check_tests_unchanged "$1"
}

check_protected_files() { # <commit> <task>
  local may_change changed
  list_committed "$1" "${artifacts[@]}"
  ((${#files[@]} == 0)) || fail "changed protected files: $(joined "${files[@]}")"

  # As it was before the commit, so that a session cannot give itself the permission.
  mapfile -t may_change < <(items "$(git show "$1^:$tasks" | task_field "$2" "May change")")
  list_committed "$1" "${may_change[@]}"
  changed=("${files[@]}")
  list_committed "$1" "${gates[@]}"
  except "${changed[@]}"
  ((${#files[@]} == 0)) || fail "changed protected files: $(joined "${files[@]}")"
}

check_box() { # <commit> <task> <stage>
  local before after open=$'\n'"- [ ] $2 " done=$'\n'"- [x] $2 "
  # The dot keeps the empty lines at the end, and the first line gets a line break too.
  before=$'\n'$(git show "$1^:$tasks"; echo .)
  after=$'\n'$(git show "$1:$tasks" || true; echo .)
  [[ $after != "$before" ]] || return 0
  [[ $after == "${before/"$open"/"$done"}" ]] ||
    fail "changed more than its box in TASKS.md"
  [[ $3 != 2-test ]] || fail "marked as completed before the implementation"
}

check_tests_unchanged() { # <commit>
  list_committed "$1" "${tests[@]}"
  ((${#files[@]} == 0)) || fail "changed tests: $(joined "${files[@]}")"
}

# Checks can also fail because of other changes.
require_a_test() {
  local commit
  ((${#tests[@]})) || return 0 # nothing tells a test from the code
  for commit in "${commits[@]}"; do
    list_committed "$commit" "${tests[@]}"
    ((${#files[@]} == 0)) || return 0
  done
  fail "no commit changes a test"
}

# The regression test must be committed before the fix, and its red must be valid. A later edit
# of TASKS.md or PROJECT.md does not change that: whether the fix needs a red, and which paths are
# tests, is read as it was before its first commit.
check_fix() { # <task>
  local old_tasks earlier_project
  local tests=() # also for a failure, because the end of the loop reads it
  read_earlier_test_paths "${commits[0]}"
  ((${#tests[@]})) || return 0
  old_tasks=$(git show "${commits[0]}^:$tasks") ||
    fail "red is not valid: cannot read $tasks as it was before the task"
  ! needs_no_test "$1" <<<"$old_tasks" || return 0
  check_red_of_fix "$1"
}

check_red_of_fix() { # <task>
  local all=("${commits[@]}") commit last_test='' after='' changed_tests

  for commit in "${commits[@]}"; do
    list_committed "$commit" "${tests[@]}"
    if ((${#files[@]})); then last_test=$commit after=; else after=$commit; fi
  done
  [[ -n $last_test ]] || fail "no commit with a regression test"

  commits=()
  for commit in "${all[@]}"; do
    list_committed "$commit" "${tests[@]}"
    changed_tests=("${files[@]}")
    list_committed "$commit" .
    except "${changed_tests[@]}"
    ((${#files[@]} == 0)) || fail "the test commit also changes: $(joined "${files[@]}")"
    commits+=("$commit")
    [[ $commit != "$last_test" ]] || break
  done
  [[ -n $after ]] || fail "no fix after the test commit"

  judge_red "$1"
  commits=("${all[@]}")
}

# Without test paths nothing tells the test of a fix from the fix.
needs_red() { # <task>
  [[ $1 == T* ]] || { ((${#tests[@]})) && ! needs_no_test "$1" <"$tasks"; }
}

needs_no_test() { [[ $(task_field "$1" "Regression test") == "none — "* ]]; } # <task>, reads TASKS.md

# As they were before the first commit of a task, so that a later edit of PROJECT.md does not
# change which commits are judged, or how.
read_earlier_test_paths() { # <first commit of the task>
  local old paths file
  # Keep refusing a replay if the current project file is missing in the old tree.
  git cat-file -e "$1^:$project" ||
    fail "red is not valid: cannot read $project as it was before the task"
  earlier_project=$(recorded project)
  if [[ -z $earlier_project ]]; then
    # Trailer-only recovery and state files from before the location was recorded.
    earlier_project=$project
    if [[ -z $project_override ]]; then
      for file in "${project_files[@]}"; do
        if git cat-file -e "$1^:$file" 2>/dev/null; then earlier_project=$file; break; fi
      done
    fi
  fi
  old=$(git show "$1^:$earlier_project") &&
    paths=$(setting_in /dev/stdin "Test paths" <<<"$old") && [[ -n $paths ]] ||
    fail "red is not valid: cannot read $earlier_project as it was before the task"
  read_test_paths "$paths"
}

# none means that nothing tells the tests from the code.
read_test_paths() { # <value of the setting Test paths>
  mapfile -t tests < <(items "$1")
  [[ ${tests[*]} != none ]] || tests=()
}

# By default Git replaces and removes ignored files to switch, and nothing has their content.
switch_keeping_files() { git switch -q --no-overwrite-ignore "$@"; }

go_to() { # <commit>
  [[ $(git rev-parse HEAD) != "$1" ]] || return 0
  # Where the branch was, for the case that the loop cannot go back.
  [[ -n $detached ]] || left=$(git rev-parse HEAD)
  detached=1
  switch_keeping_files --detach "$1" || fail "git switch failed"
}

back_to_branch() {
  [[ -n $detached ]] || return 0
  switch_keeping_files "$branch" || return 1
  detached=
}

# True if a stash could remove a file that Git does not track: one in a directory that stands
# where a tracked file was, or one that stands where a tracked directory was. A submodule, with
# the mode 160000, is a directory.
stash_removes_files() {
  local entry path
  while IFS= read -r -d '' entry; do
    path=${entry#*$'\t'}
    if [[ $entry == 160000* ]]; then
      [[ ! -L $path && (-d $path || ! -e $path) ]] || return 0
    elif [[ -d $path && ! -L $path ]]; then
      return 0
    fi
    while [[ $path == */* ]]; do
      path=${path%/*}
      [[ ! -L $path && (-d $path || ! -e $path) ]] || return 0
    done
  done < <(git ls-files -s -z; git ls-tree -r -z HEAD)
  return 1
}

# True if a file is at a path that the index does not have any more. Git does not track it, but a
# stash would take it and put the old file back.
stash_takes_new_files() {
  local path
  while IFS= read -r -d '' path; do
    [[ ! -e $path && ! -L $path ]] || return 0
  done < <(git diff-index --cached --no-renames --diff-filter=D --name-only -z HEAD)
  return 1
}

# The loop leaves the branch only without changes, so changes to tracked files on an older commit
# come from the check or the test report. A stash can take or remove a file that Git does not track
# to put a tracked file back: then there is no stash, and the status is 2.
stash_changes() {
  local changed id
  [[ -n $detached ]] || return 0
  changed=$(git status --porcelain --untracked-files=no) || return 1
  [[ -n $changed ]] || return 0
  ! stash_removes_files && ! stash_takes_new_files || return 2
  id=$(git rev-parse --short HEAD)
  git stash push -q -m "production line: changes on $id" || return 1
  id=$(git rev-parse --short refs/stash) || return 1
  warn "the check or the test report changed tracked files. They are in the stash $id:" \
    "git stash apply $id"
}

# --- What an earlier run left

# A session that the loop did not accept, because it failed or the loop was killed. It is
# judged again by what the loop wrote down, until a person commits on top. A red that is not
# valid stays also then.
check_last_session() {
  local id stage before after
  if ! find_session; then check_last_task; return; fi
  id=$(recorded task)
  stage=$(recorded stage)
  step="$id $stage"
  after=$(recorded ended)
  if [[ -z $after ]]; then
    # The loop was killed, so the last commits can also be those of a person.
    replace_recorded unsure 1
  elif ! git merge-base --is-ancestor "$after" HEAD; then
    # A person took commits of the session away or changed them.
    read -r before after <<<"$(rest_of_session)"
    replace_recorded before "$before"
    replace_recorded ended "$after"
  fi
  if [[ -n $after ]] && person_committed_since "$after"; then
    judge_red_below "$id" "$stage"
    accept_session
    step="before the first session"
    check_last_task
    return
  fi

  check_session
  if [[ $(recorded before) != "$(ended)" ]]; then
    if [[ $stage == 2-test ]]; then
      judge_red "$id"
      judged=$id
    elif [[ $id == FIX-* ]] && is_ticked "$id"; then
      check_fix "$id"
    fi
  fi
  accept_session
  step="before the first session"
}

# With commits of a person on top. After this nothing would show a red that is not valid: the box
# of a fix is ticked, and a commit of stage 2 without its trailer looks like one of a person. All
# commits are judged, so that the verdict is the same as before.
judge_red_below() { # <task> <stage>
  local on_top commit other trailer left='' earlier_project
  local -A stray=()
  local tests=()
  local -A reverted=()
  on_top=$(git rev-list "$(ended)..HEAD")
  for commit in $on_top; do # the newest first, so also a revert can be reverted
    [[ -z ${reverted[$commit]-} && -z $(trailer_of "$commit") ]] || continue
    for other in $(reverted_by "$commit"); do reverted[$other]=1; done
  done

  mapfile -t commits < <(recorded earlier; git rev-list --reverse "$(recorded before)..$(ended)")
  # A fully reverted attempt needs no historical settings. After a kill, an
  # untagged personal commit alone cannot keep the attempt alive.
  for commit in "${commits[@]}"; do
    [[ -z ${reverted[$commit]-} ]] || continue
    git merge-base --is-ancestor "$commit" HEAD || continue
    trailer=$(trailer_of "$commit")
    [[ ${trailer% *} != "$1" && -n $(recorded unsure) ]] || left=1
    [[ $trailer == "$1 test" ]] || stray[$commit]=1
  done
  [[ -n $left ]] || return 0

  if [[ $1 == FIX-* ]]; then
    [[ $(box "$1" < <(git show "$(ended):$tasks")) != x ]] || check_fix "$1"
  elif [[ $2 == 2-test ]]; then
    read_earlier_test_paths "${commits[0]}"
    leave_out_commits_on_top "$1"
    for commit in "${commits[@]}"; do
      [[ -n ${stray[$commit]-} ]] || continue
      judge_red "$1"
      break
    done
  fi
}

# Reads the state of this branch, or of the one that the session left for this one. False if
# there is none.
find_session() {
  local own=$state
  for state in "$own" "${own%.*}".*; do
    [[ -s $state && $state != *.new ]] || continue
    mapfile -d '' -t session <"$state"
    [[ $state != "$own" ]] || return 0
    [[ $(recorded feature) == "$feature" ]] || continue
    [[ $(recorded ended_on) != "$branch" || $(recorded branch) == "$branch" ]] || return 0
    [[ -n $(recorded ended) ]] || warn "$(recorded task) $(recorded stage) was interrupted on" \
      "$(recorded branch). Nobody checked what it did"
  done
  session=()
  state=$own
  return 1
}

# Commits of another feature on top are the work of its sessions.
person_committed_since() { # <commit>
  local commit commits trailer
  commits=$(git rev-list "$1..HEAD")
  for commit in $commits; do
    trailer=$(git show -s --format='%(trailers:key=Production-Line,valueonly)' "$commit")
    [[ -n $trailer && -z $(trailer_of "$commit") ]] || return 0
  done
  return 1
}

# The commit before the first one that still has the changes of a commit of the session, for
# example after a rebase, and the last one. Twice HEAD if there is none.
rest_of_session() {
  local before after id commit last='' first=''
  local -A changes=()
  before=$(recorded before)
  after=$(recorded ended)
  while read -r id _; do [[ -z $id ]] || changes[$id]=1; done <<<"$(patches "$before..$after")"
  while read -r id commit; do
    [[ -n $id && -n ${changes[$id]-} ]] || continue
    last=${last:-$commit}
    first=$commit
  done <<<"$(patches HEAD --not "$before" "${bases[@]}")"
  if [[ -n $first ]]; then
    echo "$(git rev-parse "$first^") $last"
  else
    echo "$(git rev-parse HEAD) $(git rev-parse HEAD)"
  fi
}

# An ID of the changes of each commit, and the commit. The newest first.
patches() { # <revisions>
  git rev-list "$@" | git diff-tree --stdin -r -p --root | git patch-id --stable
}

# The same without the state file, by the trailers. If a person committed something after the
# last session, they have seen it.
check_last_task() {
  local id stage commit
  read -r id stage <<<"$(trailer_of HEAD)"
  [[ -n $id ]] || return 0
  find_attempt "$id"
  for commit in "${commits[@]}"; do
    case $id-$(trailer_of "$commit") in
      FIX-*) stage=6-fix-execution ;;
      *" test") stage=2-test ;;
      *) stage=3-build ;;
    esac
    step="$id $stage"
    check_commit "$commit" "$id" "$stage"
  done
  if [[ $id == FIX-* && ${#commits[@]} -gt 0 ]] && is_ticked "$id"; then check_fix "$id"; fi
  step="before the first session"
}

# Puts the commits of an open task in commits if it was interrupted after its tests. Without
# tests, or if a person opened the box again, the task starts from the beginning.
find_interrupted_work() { # <task, or nothing>
  commits=()
  [[ -n $1 ]] || return 0
  find_attempt "$1"
  ((${#commits[@]})) || return 0
  [[ $(trailer_of "${commits[0]}") == "$1 test" ]] || needs_no_test "$1" <"$tasks" || commits=()
}

# Puts the commits of the last attempt at a task in commits, from its first test on. An older
# attempt ends where its box was ticked. Commits that were reverted do not count.
find_attempt() { # <task>
  local ticked='' tested='' history commit trailer other
  local -A reverted=()
  commits=()
  is_ticked "$1" || ticked=1
  history=$(git rev-list --first-parent HEAD --not "${bases[@]}")
  for commit in $history; do # the newest first, so also a revert can be reverted
    [[ -z ${reverted[$commit]-} ]] || continue
    trailer=$(trailer_of "$commit")
    if [[ -z $trailer ]]; then
      for other in $(reverted_by "$commit"); do reverted[$other]=1; done
    fi
    [[ ${trailer% *} == "$1" ]] || continue
    if ticks "$commit" "$1"; then
      [[ -z $ticked ]] || break
      ticked=1
    fi
    [[ $trailer != *" test" ]] || tested=1
    commits=("$commit" "${commits[@]}")
  done
  [[ -n $tested ]] || return 0
  while [[ $(trailer_of "${commits[0]}") != "$1 test" ]]; do commits=("${commits[@]:1}"); done
}

# The commits that git revert names in the message of this one.
reverted_by() { # <commit>
  local id
  git show -s --format=%B "$1" | sed -nE 's/.*This reverts commit ([0-9a-f]{7,64}).*/\1/p' |
    while read -r id; do git rev-parse -q --verify "$id^{commit}" || true; done
}

# Does this commit tick the box of the task?
ticks() { # <commit> <task>
  [[ $(box "$2" < <(git show "$1:$tasks" 2>/dev/null)) == x &&
    $(box "$2" < <(git show "$1^:$tasks" 2>/dev/null)) != x ]]
}

# "T01 test", or nothing if the commit has no trailer of this feature.
trailer_of() { # <commit>
  local value
  value=$(git show -s --format='%(trailers:key=Production-Line,valueonly)' "$1" | sed -n 1p)
  [[ $value =~ ^(.+)/((T|FIX-)[0-9]+\ (test|build|fix))$ ]] || return 0
  [[ ${BASH_REMATCH[1]} != "${feature##*/}" ]] || echo "${BASH_REMATCH[2]}"
}

# One file for each feature and branch, in the Git directory of the worktree.
state_file() {
  local id
  id=$(git hash-object --stdin <<<"$branch $feature")
  echo "$(git rev-parse --absolute-git-dir)/production-line.$id"
}

# In one step, so that a killed loop leaves the old file or the new one.
save_session() { printf '%s\0' "${session[@]}" >"$state.new" && mv -f "$state.new" "$state"; }

accept_session() {
  session=()
  rm -f "$state"
  state=$(state_file)
}

replace_recorded() { # <key> <value>
  local entry rest=()
  for entry in "${session[@]}"; do [[ $entry == "$1="* ]] || rest+=("$entry"); done
  session=("${rest[@]}" "$1=$2")
}

# The last commit of the session.
ended() {
  local commit
  commit=$(recorded ended)
  if [[ -n $commit ]]; then echo "$commit"; else git rev-parse HEAD; fi
}

list_recorded() { # <key>: puts its values in files
  local entry
  files=()
  for entry in "${session[@]}"; do [[ $entry != "$1="* ]] || files+=("${entry#*=}"); done
}

recorded() { # <key>: prints its values, which have no line breaks
  local files
  list_recorded "$1"
  ((${#files[@]} == 0)) || printf '%s\n' "${files[@]}"
}

# --- What the loop needs to start

require_branch() {
  local names
  # The short name of Git is longer if there is a tag with the same name.
  if branch=$(git symbolic-ref -q HEAD); then
    branch=${branch#refs/heads/}
    return
  fi
  names=$(git for-each-ref --format='%(refname:lstrip=2)' --contains HEAD refs/heads |
    paste -sd'|' -)
  fail "HEAD is detached. To go back: git switch ${names:-<branch>}"
}

require_approved_artifacts() {
  local home
  home=$(project_dir 2>&1) || fail "$home"
  project=$home/PROJECT.md
  export PRODUCTION_LINE_DIR=$home # for the check and the sessions, whatever they add
  require_committed "$project"
  require_committed "$feature/PLAN.md"
  require_committed "$tasks"
  "$here/artifacts.sh" "$feature" || fail "the artifacts are not valid"
  [[ $(setting_in "$project" Status) == APPROVED ]] || fail "$project is not APPROVED"
  [[ $(setting_in "$feature/PLAN.md" Status) == APPROVED ]] ||
    fail "$feature/PLAN.md is not APPROVED"
}

require_committed() { # <file>
  git cat-file -e "HEAD:$1" 2>/dev/null || fail "$1 is not committed"
}

# All at once, so that no session can change what the loop goes by.
read_settings() {
  local base ref setting selection path
  base=$(setting "Base branch")
  bases=()
  for ref in "refs/heads/$base" "refs/remotes/origin/$base"; do
    ! git rev-parse -q --verify "$ref^{commit}" >/dev/null || bases+=("$ref")
  done
  ((${#bases[@]})) || fail "there is no base branch $base, here or in origin"

  # Git prefers the longest URL that matches, so these win over the one that blocks a push.
  ! git config --get-regexp '^(url\..*\.pushinsteadof|remote\..*\.pushurl)$' ||
    warn "with these settings a session can push"

  read_test_paths "$(setting "Test paths")"
  mapfile -t gates < <(items "$(setting "Gate paths")")
  # What these commands run is always a gate, for example ./check.sh or bash check.sh. The
  # command itself is also the one that PATH finds, as project_command looks it up.
  for setting in Check "Test report"; do
    command_files "$setting" startup
    protected_commands[$setting]=$selection
    for path in "${files[@]}"; do
      require_committed "$path"
      gates+=(":(literal)$path")
    done
  done
  # So are hooks that are in the project. git_settings compares the others.
  hooks=$(git rev-parse --path-format=absolute --git-path hooks)
  hooks=${hooks#"$PWD"/}
  [[ $hooks == /* ]] || gates+=(":(literal)$hooks")
  artifacts=("$project" "${project_files[@]}" "$(setting Learnings)")
  artifacts+=("$feature"/{PLAN,REVIEW,VERIFICATION}.md)
  artifacts=("${artifacts[@]/#/:(literal)}")

  stage_timeout=$(optional_setting "Stage timeout" 60m)
  check_timeout=$(optional_setting "Check timeout" 30m)
  # timeout takes 0 for no limit.
  [[ $stage_timeout =~ ^[1-9][0-9]*[smhd]?$ && $check_timeout =~ ^[1-9][0-9]*[smhd]?$ ]] ||
    fail "Stage timeout and Check timeout must be like 60m"
}

# Resolve again in the checkout that will run the command. A new executable
# earlier on PATH can take over without a change to any of the original gates.
command_files() { # <setting> [startup], sets files and selection
  local words word path paths=()
  read -ra words <<<"$(setting "$1")"
  path=$(command_path "${words[0]:-}") || path=
  for word in "$path" "${words[@]:1}"; do
    [[ -f $word ]] || continue
    list_way "$word"
    paths+=("${files[@]}")
  done
  # Quote each path separately so embedded whitespace cannot merge entries.
  printf -v selection '%q ' "$path" "${paths[@]}"
  # Keep the literal first word gated too, even when PATH selects a different file.
  if [[ ${2:-} == startup && -f ${words[0]:-} && ${words[0]} != "$path" ]]; then
    list_way "${words[0]}"
    paths+=("${files[@]}")
  fi
  files=("${paths[@]}")
}

require_same_command() { # <setting>
  local selection
  command_files "$1"
  [[ $selection == "${protected_commands[$1]}" ]] ||
    fail "changed protected files: $(joined "${files[@]:-$1}")"
}

# Puts in files the paths of the project that a path to a file leads through: every link on the
# way and the file at the end. Git sees a change behind a link as a change of that other path only.
list_way() { # <path, from the root of the project or absolute>
  local way=$1 at=$PWD part target
  files=()
  [[ $way != /* ]] || at=
  while [[ -n $way ]]; do
    part=${way%%/*}
    way=${way:${#part}}
    way=${way#/}
    case $part in
      '' | .) continue ;;
      ..) at=${at%/*}; continue ;; # no link is left in at
    esac
    at+=/$part
    if [[ -L $at ]]; then
      [[ $at != "$PWD"/* ]] || files+=("${at#"$PWD"/}")
      # The dot keeps the line breaks at the end of the target.
      target=$(readlink -n -- "$at" && echo .) || fail "cannot read the link $at"
      target=${target%.}
      way=$target${way:+/$way}
      if [[ $target == /* ]]; then at=; else at=${at%/*}; fi
    fi
  done
  [[ $at != "$PWD"/* ]] || files+=("${at#"$PWD"/}")
}

require_feature_branch() {
  local pattern patterns
  [[ $branch != "$(setting "Base branch")" ]] || fail "$branch is the base branch"
  mapfile -t patterns < <(items "$(optional_setting "Protected branches" "")")
  for pattern in "${patterns[@]}"; do
    # shellcheck disable=SC2053 # it is a pattern
    [[ $branch != $pattern ]] || fail "$branch is a protected branch"
  done
}

require_no_changes() {
  list_changes
  ((${#files[@]} == 0)) || fail "uncommitted changes: $(joined "${files[@]}")"
}

require_current_sources() {
  local commit sources
  commit=$(setting "Discovered at")
  # Not a branch, which would always be up to date.
  [[ $commit =~ ^[0-9a-f]{7,64}$ ]] || fail "unknown commit in Discovered at: $commit"
  git cat-file -e "$commit^{commit}" || fail "unknown commit in Discovered at: $commit"
  mapfile -t sources < <(items "$(setting Sources)")
  list diff --name-only --no-renames -z "$commit" HEAD -- "${sources[@]}"
  ((${#files[@]} == 0)) ||
    fail "changed since PROJECT.md was written: $(joined "${files[@]}")"
}

require_ready() { # <task>
  local other finding review=$feature/REVIEW.md
  for other in $(task_field "$1" "Depends on" <"$tasks" | ids '(T|FIX-)[0-9]+'); do
    is_ticked "$other" || fail "$1 depends on $other, which is open"
  done
  [[ $1 == FIX-* ]] || return 0
  require_committed "$review"
  for finding in $(task_field "$1" Finding <"$tasks" | ids 'R-[0-9]+'); do
    [[ $(decision "$finding" <"$review") == APPROVED ]] || fail "$finding is not APPROVED"
  done
}

# --- Arguments, tasks and the text of a session

read_arguments() {
  local arguments=() top path
  adapter=${PRODUCTION_LINE_AGENT:-claude}
  agent_arguments=()
  while (($#)); do
    case $1 in
      --agent) (($# > 1)) || usage "--agent needs a name or a path"; adapter=$2; shift 2 ;;
      --) agent_arguments=("${@:2}"); break ;;
      -*) usage "unknown option $1" ;;
      *) arguments+=("$1"); shift ;;
    esac
  done
  ((${#arguments[@]} == 1 || ${#arguments[@]} == 2)) || usage "which feature?"
  max=${arguments[1]:-10}
  [[ $max =~ ^[1-9][0-9]*$ ]] || usage "max-tasks must be a positive number"

  [[ $adapter == */* ]] || adapter=$here/../adapters/$adapter.sh
  [[ -f $adapter && -x $adapter ]] || usage "there is no agent $adapter"
  adapter=$(cd "$(dirname "$adapter")" && pwd)/${adapter##*/}

  top=$(git rev-parse --show-toplevel)
  cd "$top"
  path=$(cd "${arguments[0]}" 2>/dev/null && pwd -P) || path=
  [[ $path == "$top"/* ]] ||
    usage "there is no directory ${arguments[0]} (path from the root of the repository)"
  feature=${path#"$top"/}
  tasks=$feature/TASKS.md
}

usage() { # <problem>
  echo "ralph: $1" >&2
  sed -n '2s/^# /usage: /p' "${BASH_SOURCE[0]}" >&2
  exit 1
}

next_task() { sed -nE 's/^- \[ \] ((T|FIX-)[0-9]+) .*/\1/p' "$tasks" | sed -n 1p; }

box() { sed -nE "s/^- \[([ x])\] $1 .*/\1/p"; } # <task>, reads TASKS.md on stdin

is_ticked() { [[ $(box "$1" <"$tasks") == x ]]; } # <task>

allowed_commands() {
  items "$(setting "Allowed commands")"
  echo "$here/check.sh"
  echo "$here/test-report.sh"
}

# The rules, the prompt and its skills as one text: a session may not be able to open the
# files of the framework.
session_text() { # <task> <stage>
  local top text skill
  top=$(cd "$here/.." && pwd)
  text=$(with_links "$top/production-line.md")
  text+=$'\n\n---\n\n'$(with_links "$top/prompts/$2.md")
  while read -r skill; do
    text+=$'\n\n---\n\n'$(with_links "$top/skills/$skill/SKILL.md")
  done < <(grep -oE '\]\([^)]*/SKILL\.md\)' "$top/prompts/$2.md" |
    sed -E 's|.*/([^/]+)/SKILL\.md\)|\1|' | awk '!seen[$0]++')
  text=${text//'[TASK_ID]'/"$1"}
  printf '%s\n' "${text//'[FEATURE_DIR]'/"$feature"}"
}

# The text of a file of the framework, without a header. Its links to skills point below, and
# its other links to files are absolute.
with_links() { # <file>
  local link='\[([^]]*)\]\(([^):#]+)\)' rest text='' path
  rest=$(awk 'NR == 1 && /^---$/ { header = 1; next }
    header { if (/^---$/) header = 0; next }
    { print }' "$1" | sed '/./,$!d')
  while [[ $rest =~ $link ]]; do
    path=${1%/*}/${BASH_REMATCH[2]}
    text+=${rest%%"${BASH_REMATCH[0]}"*}
    rest=${rest#*"${BASH_REMATCH[0]}"}
    if [[ $path == */SKILL.md ]]; then
      text+="${BASH_REMATCH[1]} (below)"
    else
      path=$(cd "${path%/*}" && pwd)/${path##*/}
      text+="[${BASH_REMATCH[1]}]($path)"
    fi
  done
  printf '%s\n' "$text$rest"
}

# --- Git. The functions list… put paths in the array files, whatever their names are.

list() { # <Git command that prints paths with -z>
  # The mark says that Git succeeded. Bash sometimes does not find the process to wait for it.
  mapfile -d '' -t files < <(git "$@" && printf 'complete\0')
  ((${#files[@]})) && [[ ${files[-1]} == complete ]] || fail "git $1 failed"
  unset 'files[-1]'
}

# Tracked files that are not as in the last commit.
list_changes() {
  list status --porcelain -z --no-renames --untracked-files=no
  files=("${files[@]#???}")
}

# Files that git status leaves out: tracked, but marked as unchanged or not checked out.
list_hidden() {
  local path hidden=()
  list ls-files -v -z
  for path in "${files[@]}"; do [[ $path != [[:lower:]S]\ * ]] || hidden+=("${path#??}"); done
  files=("${hidden[@]}")
}

# The files that a commit changes in these places.
list_committed() { # <commit> [<pathspec>…]
  files=()
  (($# == 1)) || list diff-tree -r --name-only --no-renames -z "$1^" "$1" -- "${@:2}"
}

except() { # <path>…: removes them from files
  local path rest=()
  local -A remove=()
  for path in "$@"; do remove[$path]=1; done
  for path in "${files[@]}"; do [[ -n ${remove[$path]-} ]] || rest+=("$path"); done
  files=("${rest[@]}")
}

# A hash of everything that changes how Git behaves here. The settings can have passwords.
git_settings() { print_git_settings | git hash-object --stdin; }

# Its configuration, excludes and hooks. Hooks that the project commits are gates instead.
print_git_settings() {
  local excludes file files committed
  git config --list -z | tr '\0' '\n'
  excludes=$(git rev-parse --git-path info/exclude)
  [[ ! -f $excludes ]] || cat "$excludes"
  [[ -d $hooks ]] || return 0
  mapfile -d '' -t files < <(find -L "$hooks" -type f -print0 | sort -z)
  if [[ $hooks != /* ]]; then
    mapfile -d '' -t committed < <(git ls-files -z -- ":(literal)$hooks")
    except "${committed[@]}"
  fi
  ((${#files[@]})) || return 0
  for file in "${files[@]}"; do [[ -x $file ]] && echo "$file runs" || echo "$file"; done
  git hash-object --no-filters -- "${files[@]}"
}

joined() { # <path>…
  local text
  text=$(printf '%s, ' "$@")
  echo "${text%, }"
}

# --- The lock, time limits and the end

# The sessions inherit the lock, so it also holds while one of them survives its loop. One
# that is just ending gets a second.
lock_worktree() {
  if ! command -v flock >/dev/null; then
    warn "flock is not installed, so make sure that no other loop runs here"
    return
  fi
  exec {lock}>"$(git rev-parse --absolute-git-dir)/production-line.lock"
  flock -w 1 "$lock" || fail "another loop or its session is still running"
}

# Sets status to the exit code. In the background, because a signal for the loop would wait
# for a command in the foreground. timeout ends the command and all its processes.
limited() { # <limit> <command>…
  status=0
  env "$marker=1" timeout -k 3 "$1" "${@:2}" <&0 & child=$!
  wait "$child" || status=$?
  stop_processes
}

took_too_long() { ((status == 124 || status == 137)); }

# timeout has its own process group, with the ID of its process.
stop_processes() {
  local pids try
  [[ -n $child ]] || return 0
  if kill -TERM "$child" 2>/dev/null; then wait "$child" || true; fi
  kill -KILL -- "-$child" 2>/dev/null || true
  # More than once, because a process may just be starting another one.
  for try in {1..20}; do
    mapfile -t pids < <(marked_processes)
    ((${#pids[@]})) || break
    kill -KILL "${pids[@]}" 2>/dev/null || true
    ((try == 1)) || sleep 0.05
  done
  child=
}

# Those that left the process group, for example with setsid. Only Linux can find them.
marked_processes() {
  [[ -r /proc/self/environ ]] || return 0
  grep -lzxF "$marker=1" /proc/[0-9]*/environ 2>/dev/null | cut -d/ -f3 || true
}

# Every end of the loop, also after Ctrl-C and after an error in this script.
end() { # <exit code> <result>
  trap '' INT TERM HUP
  trap - EXIT
  local task stashed=0
  stop_processes
  [[ -z $scratch ]] || rm -rf "$scratch"
  stash_changes || stashed=$?
  ((stashed == 0)) || warn "cannot stash the changes to tracked files"
  # With 2 the loop stays, because Git could remove the same files to switch.
  if ((stashed == 2)) || ! back_to_branch; then
    warn "HEAD is still on an older commit. To go back: git switch $branch"
  fi
  if ((${#finished[@]} && ${#tests[@]} == 0)); then
    warn "Test paths is none: test integrity was not checked"
  fi
  if ((${#session[@]})); then keep_failure || warn "cannot write $state"; fi
  # A process that a session left would keep the lock if it were only closed.
  [[ -z $lock ]] || flock -u "$lock"
  for task in "${finished[@]}"; do echo "ralph: finished $task"; done
  echo "ralph: $2"
  exit "$1"
}

# For the next run, with the last commit of the session. What the session left is looked at now,
# because later nobody can tell it from the work of a person.
keep_failure() {
  local problem commit on
  [[ -z $ending ]] || return 0
  ending=1
  if [[ -z $(recorded ended) ]]; then
    if [[ -n $detached ]]; then # HEAD is an older commit, not where the session ended
      commit=$left on=$branch
    else
      commit=$(git rev-parse HEAD)
      on=$(git symbolic-ref -q HEAD | sed 's|^refs/heads/||')
    fi
    replace_recorded ended "$commit"
    replace_recorded ended_on "$on"
  fi
  save_session && look_around
}

fail() { end 1 "FAILED $step: $1"; } # <reason>

warn() { echo "ralph: warning: $*"; }

# Bash has read the whole file before main starts, so a session can change this script.
main "$@"
