#!/usr/bin/env bash
# scripts/session-text.sh <feature-dir> <task or -> <stage>
# scripts/session-text.sh - - project-discovery
# Prints the text that a session of a stage gets, and starts nothing: the same one as from the loop
# for its stages. In stage 0 the feature request is the REQUIREMENTS.md of the feature, and stage 9
# gets the learnings that are APPROVED and have no Enforcement commit yet. The skill
# project-discovery has no feature, and comes with the same rules.
set -euo pipefail
shopt -s inherit_errexit

die() { echo "session-text: $*" >&2; exit 1; }

# This only defines functions and variables. session_text reads feature, and box a TASKS.md.
# shellcheck source=loop/prompt.sh
. "$(dirname "${BASH_SOURCE[0]}")/loop/prompt.sh"

# waiting_learnings: the IDs in the LEARNINGS.md on stdin that stage 9 has to apply, in one line.
# The fields of a learning are above its first heading.
waiting_learnings() {
  awk '
    function value(text) {
      sub(/^[^:]*:/, "", text)
      gsub(/`/, "", text)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", text)
      return text
    }
    function end_learning() {
      if (id != "" && status == "APPROVED" && (tolower(commit) == "none" || commit ~ /^(<.*)?$/)) {
        printf "%s%s", separator, id
        separator = ", "
      }
      id = status = commit = ""
    }
    /^##? / { end_learning(); fields = 0 }
    /^## L-[0-9]+/ { id = $2; sub(/[^A-Z0-9-].*/, "", id); fields = 1 }
    /^### / { fields = 0 }
    fields && /^- Status:/ { status = value($0) }
    fields && /^- Enforcement commit:/ { commit = value($0) }
    END { end_learning() }'
}

(($# == 3)) || die "usage: session-text.sh <feature-dir> <task or -> <stage>"
task=$2 stage=$3
if [[ $stage == project-discovery ]]; then
  [[ $1 == - && $task == - ]] || die "$stage has no feature and no task: write - - $stage"
  framework=$(cd "$here/.." && pwd)
  text=$(with_links "$framework/production-line.md")
  text+=$'\n\n---\n\n'$(with_links "$framework/skills/$stage/SKILL.md")
  printf '%s\n' "$text"
  exit
fi
top=$(git rev-parse --show-toplevel)
cd "$top"
# As ralph.sh does it, because the path is in the text.
path=$(cd "$1" 2>/dev/null && pwd -P) || path=
[[ -n $1 && $path == "$top"/* ]] ||
  die "there is no directory $1 (path from the root of the repository)"
feature=${path#"$top"/}
tasks=$feature/TASKS.md

prompt=$here/../prompts/$stage.md
[[ $stage =~ ^[0-9]-[a-z-]+$ && -f $prompt ]] || die "there is no stage $stage"
if grep -qF '[TASK_ID]' "$prompt"; then
  [[ $task =~ ^(T|FIX-)[0-9]+$ && -f $tasks && -n $(box "$task" <"$tasks") ]] ||
    die "$stage needs a task of $tasks, not $task"
else
  [[ $task == - ]] || die "$stage has no task: write - instead of $task"
fi

text=$(session_text "$task" "$stage")
# The loop has no stage with one of these two.
if [[ $text == *'[description]'* ]]; then
  request=$feature/REQUIREMENTS.md
  [[ -f $request ]] || die "there is no feature request: $request does not exist"
  text=${text//'[description]'/"the one in \`$request\`"}
fi
if [[ $text == *'[LEARNING_IDS]'* ]]; then
  file=$(setting Learnings)
  [[ -f $file ]] || die "there is no $file"
  learnings=$(waiting_learnings <"$file")
  [[ -n $learnings ]] || die "no learning in $file is APPROVED and not applied yet"
  text=${text//'[LEARNING_IDS]'/"$learnings"}
fi
printf '%s\n' "$text"
