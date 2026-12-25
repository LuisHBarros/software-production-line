# shellcheck shell=bash
# scripts/loop/checks.sh
# Runs Check and Test report, and stops if a session changed what these commands run.

# shellcheck source=verdict.sh
. "${BASH_SOURCE[0]%/*}/verdict.sh"

check_timeout= # the setting Check timeout, set by read_settings
# For each of the two settings what it ran at the start, set by read_settings.
declare -A protected_commands=()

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

# Puts them in files, and the selection in the variable selection, which the caller has as local.
# Resolve again in the checkout that will run the command. A new executable
# earlier on PATH can take over without a change to any of the original gates.
command_files() { # <setting> [startup]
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
