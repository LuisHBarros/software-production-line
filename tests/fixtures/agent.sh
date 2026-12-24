#!/usr/bin/env bash
# An adapter that plays the agent: agent.sh <folder with patches>
# It applies the prepared patches of the stage. One that is left out is skipped, like a
# session that says that it did the work: the loop has to notice.
set -euo pipefail

patches=${1:?usage: agent.sh <folder with patches>}
cat >/dev/null

tasks=$(git grep -lE "^- \[ \] $PL_TASK " -- '*TASKS.md')
feature=$(basename "$(dirname "$tasks")")

apply() { # <name of the patch>
  local patch="$patches/$PL_TASK-$1.patch"
  [[ ! -f $patch ]] || git apply --index "$patch"
}
tick() {
  sed -i "s/^- \[ \] $PL_TASK /- [x] $PL_TASK /" "$tasks"
  git add "$tasks"
}
commit() { # <stage>
  git diff --cached --quiet ||
    git commit -qm "$1: $PL_TASK" -m "Production-Line: $feature/$PL_TASK $1"
}

case $PL_STAGE in
  2-test) apply test; commit test ;;
  3-build) apply build; tick; commit build ;;
  6-fix-execution) apply test; commit test; apply fix; tick; commit fix ;;
  *) echo "agent: unknown stage $PL_STAGE" >&2; exit 2 ;;
esac
