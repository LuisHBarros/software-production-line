#!/usr/bin/env bash
# scripts/ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]
# Run it in the project to work on. Works through the open tasks of <feature-dir>/TASKS.md,
# each stage in a fresh session of the agent: T tasks with stages 2 and 3, FIX tasks with
# stage 6. It stops at the first task that is not finished. It never pushes, reviews or
# approves. The agent is adapters/<name>.sh or a path, by default $PRODUCTION_LINE_AGENT.
# The last line is the result: "ralph: DONE", "ralph: LIMIT" or "ralph: FAILED".
set -euo pipefail
shopt -s inherit_errexit

# The files in loop/ name each other without a directory.
# shellcheck source-path=SCRIPTDIR/loop source=loop/checks.sh
. "$(dirname "${BASH_SOURCE[0]}")/loop/checks.sh"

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
    judge_earlier_red "$id"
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

# none means that nothing tells the tests from the code.
read_test_paths() { # <value of the setting Test paths>
  mapfile -t tests < <(items "$1")
  [[ ${tests[*]} != none ]] || tests=()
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

# --- Arguments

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

# Bash has read this file and those in loop/ before main starts, so a session can change them.
main "$@"
