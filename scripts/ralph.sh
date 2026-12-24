#!/usr/bin/env bash
# scripts/ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]
# Run it in the project to work on. Works through the open tasks of <feature-dir>/TASKS.md,
# each stage in a fresh session of the agent: T tasks with stages 2 and 3, FIX tasks with
# stage 6. It stops at the first task that is not finished. It never pushes, reviews or
# approves. The agent is adapters/<name>.sh or a path, by default $PRODUCTION_LINE_AGENT.
set -euo pipefail
shopt -s inherit_errexit

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

# Where the loop is, for the message about a failure.
step="before the first session"

main() {
  local id
  read_arguments "$@"
  exec 2>&1
  [[ -f $feature/PLAN.md && -f $tasks ]] || fail "$feature needs PLAN.md and TASKS.md"
  [[ $(git branch --show-current) != master ]] || fail "create a feature branch first"
  require_no_changes

  for ((n = 0; n < max; n++)); do
    id=$(next_task)
    [[ -n $id ]] || { echo "ralph: no open tasks"; exit 0; }
    run_task "$id"
  done
  echo "ralph: stopped after $max tasks"
  exit 0
}

run_task() { # <task>
  if [[ $1 == T* ]]; then
    run_session "$1" 2-test
    run_session "$1" 3-build
  else
    run_session "$1" 6-fix-execution
  fi
  is_ticked "$1" || fail "not marked as completed"
  require_no_changes
  "$here/check.sh" || fail "the checks fail"
}

run_session() { # <task> <stage>
  local before status=0 text
  step="$1 $2"
  before=$(git rev-parse HEAD)
  text=$(session_text "$1" "$2")
  echo "== $step"
  PL_TASK=$1 PL_STAGE=$2 PL_ALLOWED_COMMANDS=$(allowed_commands) \
    "$adapter" "${agent_arguments[@]}" <<<"$text" || status=$?
  ((status == 0)) || fail "the session failed (exit $status)"
  [[ $(git rev-parse HEAD) != "$before" ]] || fail "nothing was committed"
}

require_no_changes() {
  list_changes
  ((${#files[@]} == 0)) || fail "uncommitted changes: $(joined "${files[@]}")"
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
}

session_text() { # <task> <stage>
  local text
  text=$(<"$here/../prompts/$2.md")
  text=${text//'[TASK_ID]'/"$1"}
  text=${text//'[FEATURE_DIR]'/"$feature"}
  # The session gets the text without its file, so ../ would mean nothing there.
  printf '%s\n' "${text//'../scripts/check.sh'/"$here/check.sh"}"
}

# --- Git. The functions list… put paths in the array files, whatever their names are.

list() { # <Git command that prints paths with -z>
  mapfile -d '' -t files < <(git "$@")
  wait "$!" || fail "git $1 failed"
}

# Tracked files that are not as in the last commit.
list_changes() {
  list status --porcelain -z --no-renames --untracked-files=no
  files=("${files[@]#???}")
}

joined() { # <path>…
  local text
  text=$(printf '%s, ' "$@")
  echo "${text%, }"
}

fail() { echo "ralph: $step: $1"; exit 1; } # <reason>

# Bash has read the whole file before main starts, so a session can change this script.
main "$@"
