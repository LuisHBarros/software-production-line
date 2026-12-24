#!/usr/bin/env bash
# adapters/claude.sh [arguments for claude]
# One session of Claude Code. The prompt comes on stdin. $PL_ALLOWED_COMMANDS has the commands
# that it may run without asking, one per line. Nobody is there to allow anything else.
set -euo pipefail

allowed=()
while read -r command; do
  [[ -z $command ]] || allowed+=("Bash($command:*)")
done <<<"$PL_ALLOWED_COMMANDS"
for command in status diff log show add commit; do
  allowed+=("Bash(git $command:*)")
done

# The arguments come first, because --allowedTools takes every word after it.
exec claude -p "$@" --permission-mode acceptEdits --allowedTools "${allowed[@]}"
