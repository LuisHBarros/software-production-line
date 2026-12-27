# shellcheck shell=bash
# scripts/loop/start.sh
# The settings, and what must be true before the first session and before each task.

# shellcheck source=recovery.sh
. "${BASH_SOURCE[0]%/*}/recovery.sh"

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

  # Git prefers the longest URL that matches, so these win over the one that blocks a push. In a
  # terminal git config opens a pager, which could wait for a key.
  ! git --no-pager config --get-regexp '^(url\..*\.pushinsteadof|remote\..*\.pushurl)$' ||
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
  # The last one says which agent the next session gets.
  artifacts+=("$feature"/{REQUIREMENTS,PLAN,REVIEW,VERIFICATION}.md .production-line/RUN.md)
  artifacts=("${artifacts[@]/#/:(literal)}")

  stage_timeout=$(optional_setting "Stage timeout" 60m)
  check_timeout=$(optional_setting "Check timeout" 30m)
  # timeout takes 0 for no limit.
  [[ $stage_timeout =~ ^[1-9][0-9]*[smhd]?$ && $check_timeout =~ ^[1-9][0-9]*[smhd]?$ ]] ||
    fail "Stage timeout and Check timeout must be like 60m"
}

# Puts them in tests, also if that is a local variable of a caller. none means that nothing tells
# the tests from the code.
read_test_paths() { # <value of the setting Test paths>
  mapfile -t tests < <(items "$1")
  [[ ${tests[*]} != none ]] || tests=()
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

fail_at_the_start() {
  list ls-files -z --others --exclude-standard
  ((${#files[@]} == 0)) || warn "files that are not committed, maybe left by an interrupted" \
    "session: $(joined "${files[@]}")"
  fail "the checks fail"
}
