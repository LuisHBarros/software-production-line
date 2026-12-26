#!/usr/bin/env bash
# adapters/codex.sh [arguments for codex exec]
# One session of Codex. The prompt comes on stdin. Codex has no list of allowed commands, so
# $PL_ALLOWED_COMMANDS is not used: its sandbox is the limit.
# With $PL_USAGE_FILE it appends a line there with the tokens, which spl reads.
set -euo pipefail

# The sandbox protects the Git directory, but a stage commits. A worktree has two: its own
# and the one of the repository.
roots=()
while read -r directory; do
  directory=${directory//\\/\\\\}
  roots+=("\"${directory//\"/\\\"}\"")
done < <(git rev-parse --path-format=absolute --git-dir --git-common-dir | sort -u)
writable=$(IFS=,; echo "${roots[*]}")

session=(codex exec --sandbox workspace-write
  -c "sandbox_workspace_write.writable_roots=[$writable]" "$@" -)
if [[ -n ${PL_USAGE_FILE:-} ]]; then
  # spl starts the session then, shows what it says and appends the line.
  [[ ! -x ${PL_USAGE_READER:-} ]] || exec "$PL_USAGE_READER" usage codex "${session[@]}"
  # Without spl nothing is known. The session does not learn of the file.
  { printf '{"task":"%s","stage":"%s","tool":"codex","model":null,"tokens_in":null,"tokens_out":null,%s}\n' \
    "${PL_TASK:-}" "${PL_STAGE:-}" '"cost_usd":null,"cost_source":null' >>"$PL_USAGE_FILE"; } 2>/dev/null || true
  unset PL_USAGE_FILE PL_USAGE_READER
fi
exec "${session[@]}"
