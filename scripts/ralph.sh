#!/usr/bin/env bash
# scripts/ralph.sh <feature-dir> [max-tasks]
# Run it in the project to work on, not here. Works through the open tasks of
# <feature-dir>/TASKS.md, each stage in a fresh Claude session: T tasks with stages 2 and
# 3, FIX tasks with stage 6. It stops at the first task that is not finished. It never
# pushes, reviews or approves.
set -euo pipefail

die() { echo "ralph: $*" >&2; exit 1; }

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
stages="$here/../prompts"

feature=${1:?usage: ralph.sh <feature-dir> [max-tasks]}
max=${2:-10}
[[ $max =~ ^[1-9][0-9]*$ ]] || die "max-tasks must be a positive number"

cd "$(git rev-parse --show-toplevel)"
tasks="$feature/TASKS.md"
[[ -f $feature/PLAN.md && -f $tasks ]] || die "$feature needs PLAN.md and TASKS.md (path from the repository root)"
[[ $(git branch --show-current) != master ]] || die "create a feature branch first"

require_clean() {
  git diff --quiet HEAD -- || die "$1: there are uncommitted changes"
}

run_stage() { # <stage file> <task id>
  echo "== $2: $1"
  local prompt
  prompt=$(<"$stages/$1")
  prompt=${prompt//'[TASK_ID]'/"$2"}
  prompt=${prompt//'[FEATURE_DIR]'/"$feature"}
  # The session gets the text without its file, so ../ would mean nothing there.
  prompt=${prompt//'../scripts/check.sh'/"$here/check.sh"}
  claude -p --permission-mode acceptEdits --allowedTools \
    "Bash(go:*)" "Bash(gofmt:*)" "Bash(make:*)" "Bash(golangci-lint:*)" "Bash($here/check.sh:*)" \
    "Bash(git status:*)" "Bash(git diff:*)" "Bash(git log:*)" "Bash(git show:*)" \
    "Bash(git add:*)" "Bash(git commit:*)" <<< "$prompt"
}

require_clean "before starting"

for ((n = 0; n < max; n++)); do
  id=$(sed -nE 's/^- \[ \] ((T|FIX-)[0-9]+) .*/\1/p' "$tasks" | head -n 1)
  [[ -n $id ]] || { echo "ralph: no open tasks"; exit 0; }

  if [[ $id == T* ]]; then
    before=$(git rev-parse HEAD)
    run_stage 2-test.md "$id"
    [[ $(git rev-parse HEAD) != "$before" ]] || die "$id: stage 2 committed no tests"
    stage=3-build.md
  else
    stage=6-fix-execution.md
  fi

  before=$(git rev-parse HEAD)
  run_stage "$stage" "$id"
  [[ $(git rev-parse HEAD) != "$before" ]] || die "$id: nothing was committed"
  grep -qE "^- \[x\] $id " "$tasks" || die "$id: not marked as completed"
  require_clean "$id"
  "$here/check.sh" || die "$id: the checks fail"
done

echo "ralph: stopped after $max tasks"
