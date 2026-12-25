# shellcheck shell=bash
# scripts/loop/prompt.sh
# The text of a session, and the commands that it may run.

# shellcheck source=tasks.sh
. "${BASH_SOURCE[0]%/*}/tasks.sh"

# The rules, the prompt and its skills as one text: a session may not be able to open the
# files of the framework.
session_text() { # <task> <stage>
  local top text skill
  top=$(cd "$here/.." && pwd)
  text=$(with_links "$top/production-line.md")
  text+=$'\n\n---\n\n'$(with_links "$top/prompts/$2.md")
  while read -r skill; do
    text+=$'\n\n---\n\n'$(with_links "$top/skills/$skill/SKILL.md")
  done < <(grep -oE '\]\([^)]*/SKILL\.md\)' "$top/prompts/$2.md" |
    sed -E 's|.*/([^/]+)/SKILL\.md\)|\1|' | awk '!seen[$0]++')
  text=${text//'[TASK_ID]'/"$1"}
  printf '%s\n' "${text//'[FEATURE_DIR]'/"$feature"}"
}

# The text of a file of the framework, without a header. Its links to skills point below, and
# its other links to files are absolute.
with_links() { # <file>
  local link='\[([^]]*)\]\(([^):#]+)\)' rest text='' path
  rest=$(awk 'NR == 1 && /^---$/ { header = 1; next }
    header { if (/^---$/) header = 0; next }
    { print }' "$1" | sed '/./,$!d')
  while [[ $rest =~ $link ]]; do
    path=${1%/*}/${BASH_REMATCH[2]}
    text+=${rest%%"${BASH_REMATCH[0]}"*}
    rest=${rest#*"${BASH_REMATCH[0]}"}
    if [[ $path == */SKILL.md ]]; then
      text+="${BASH_REMATCH[1]} (below)"
    else
      path=$(cd "${path%/*}" && pwd)/${path##*/}
      text+="[${BASH_REMATCH[1]}]($path)"
    fi
  done
  printf '%s\n' "$text$rest"
}

allowed_commands() {
  items "$(setting "Allowed commands")"
  echo "$here/check.sh"
  echo "$here/test-report.sh"
}
