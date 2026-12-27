#!/usr/bin/env bash
# scripts/ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]
# Run it in the project to work on. Works through the open tasks of <feature-dir>/TASKS.md,
# each stage in a fresh session of the agent: T tasks with stages 2 and 3, FIX tasks with
# stage 6. It stops at the first task that is not finished. It never pushes, reviews or
# approves. The agent is adapters/<name>.sh or a path, by default $PRODUCTION_LINE_AGENT.
# The last line is the result: "ralph: DONE", "ralph: LIMIT" or "ralph: FAILED".
# With $PL_EVENTS_FILE it appends what happens to that file, one line of JSON for each event.
set -euo pipefail
shopt -s inherit_errexit

# This file has only the arguments and the order of the loop. The rest is in loop/, in a chain: each
# file loads the one below it. From top to bottom: start, recovery, checks, verdict, session, commits,
# prompt, tasks, git, process and end, which loads lib.sh. The first lines of each say what it is for.
# A shared variable is declared in the lowest file that reads it, and a file uses only those that it
# or a file below declares. shellcheck notices a variable that is used too low, and
# .production-line/check-loop-variables.sh one that is declared too high. Functions have no such
# rule, because all files are loaded before main starts.
# The files in loop/ name each other without a directory.
# shellcheck source-path=SCRIPTDIR/loop source=loop/start.sh
. "$(dirname "${BASH_SOURCE[0]}")/loop/start.sh"

max= # tasks to finish at most, set by read_arguments

main() {
  local id
  take_events_file
  read_arguments "$@"
  exec 2>&1
  trap 'fail "an unexpected error"' EXIT
  trap 'end CANCELLED "interrupted"' INT TERM HUP
  write_event start feature "$feature" sha "$(git rev-parse -q --verify HEAD)"

  command -v timeout >/dev/null || fail "timeout is not installed"
  lock_worktree
  require_branch
  require_approved_artifacts
  read_settings
  require_feature_branch
  require_no_changes
  require_current_sources
  take_session_file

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
      end LIMIT "${#finished[@]} tasks finished, next is $id"
    ((${#finished[@]} == 0)) || step="before $id"
    require_ready "$id"
    run_task "$id"
    id=$(next_task)
  done
  end DONE "no open tasks"
}

# With commits from an earlier run, the tests of the task are there already, and maybe a part
# of the implementation.
run_task() { # <task>
  if ((${#commits[@]} == 0)) && needs_red "$1"; then require_passing_tests; fi
  if [[ $1 == T* ]]; then
    if ((${#commits[@]} == 0)); then
      run_session "$1" 2-test
      judge_red "$1"
      accept_work
    fi
    run_session "$1" 3-build
    is_ticked "$1" || fail "not marked as completed"
  else
    run_session "$1" 6-fix-execution
    is_ticked "$1" || fail "not marked as completed"
    check_fix "$1"
  fi
  checks_pass || fail "the checks fail"
  accept_work
  finished+=("$1: $(git show -s --format=%h "${commits[@]}" | paste -sd' ' -)")
  commits=()
}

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
  write_event end outcome USAGE reason "$1"
  echo "ralph: $1" >&2
  sed -n '2s/^# /usage: /p' "${BASH_SOURCE[0]}" >&2
  exit 1
}

# Bash has read this file and those in loop/ before main starts, so a session can change them.
main "$@"
