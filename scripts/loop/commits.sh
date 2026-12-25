# shellcheck shell=bash
# scripts/loop/commits.sh
# What a commit of a session may change.

# shellcheck source=prompt.sh
. "${BASH_SOURCE[0]%/*}/prompt.sh"

# Both are lists of pathspecs, set by read_settings.
gates=()     # Gate paths, with what Check and Test report run and the hooks of the project
artifacts=() # the files with decisions of a person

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
