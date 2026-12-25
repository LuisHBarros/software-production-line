# shellcheck shell=bash
# scripts/loop/tasks.sh
# The tasks in TASKS.md, and the trailers that say which commit belongs to which task.

# shellcheck source=git.sh
. "${BASH_SOURCE[0]%/*}/git.sh"

# Both are relative to the root of the project, and set by read_arguments.
feature= # the directory of the feature
tasks=   # its TASKS.md

next_task() { sed -nE 's/^- \[ \] ((T|FIX-)[0-9]+) .*/\1/p' "$tasks" | sed -n 1p; }

box() { sed -nE "s/^- \[([ x])\] $1 .*/\1/p"; } # <task>, reads TASKS.md on stdin

is_ticked() { [[ $(box "$1" <"$tasks") == x ]]; } # <task>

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

needs_no_test() { [[ $(task_field "$1" "Regression test") == "none — "* ]]; } # <task>, reads TASKS.md
