#!/usr/bin/env bash
# adapters/claude.sh [arguments for claude]
# One session of Claude Code. The prompt comes on stdin. $PL_ALLOWED_COMMANDS has the commands
# that it may run without asking, one per line. Nobody is there to allow anything else.
# With $PL_USAGE_FILE it appends a line there with the tokens and the cost, which spl reads.
set -euo pipefail

allowed=()
while read -r command; do
  [[ -z $command ]] || allowed+=("Bash($command:*)")
done <<<"$PL_ALLOWED_COMMANDS"
for command in status diff log show add commit; do
  allowed+=("Bash(git $command:*)")
done

# The arguments come first, because --allowedTools takes every word after it.
session=(claude -p "$@" --permission-mode acceptEdits --allowedTools "${allowed[@]}")
if [[ -n ${PL_USAGE_FILE:-} ]]; then
  # spl starts the session then, shows what it says and appends the line.
  [[ ! -x ${PL_USAGE_READER:-} ]] || exec "$PL_USAGE_READER" usage claude "${session[@]}"
  # Without spl nothing is known. The session does not learn of the file.
  { printf '{"task":"%s","stage":"%s","tool":"claude","model":null,"tokens_in":null,"tokens_out":null,%s}\n' \
    "${PL_TASK:-}" "${PL_STAGE:-}" '"cost_usd":null,"cost_source":null' >>"$PL_USAGE_FILE"; } 2>/dev/null || true
  unset PL_USAGE_FILE PL_USAGE_READER
fi
exec "${session[@]}"
