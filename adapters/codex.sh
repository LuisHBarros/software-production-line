#!/usr/bin/env bash
# adapters/codex.sh [arguments for codex exec]
# One session of Codex. The prompt comes on stdin. Codex has no list of allowed commands, so
# $PL_ALLOWED_COMMANDS is not used: its sandbox is the limit.
set -euo pipefail

# The sandbox protects the Git directory, but a stage commits. A worktree has two: its own
# and the one of the repository.
roots=()
while read -r directory; do
  directory=${directory//\\/\\\\}
  roots+=("\"${directory//\"/\\\"}\"")
done < <(git rev-parse --path-format=absolute --git-dir --git-common-dir | sort -u)
writable=$(IFS=,; echo "${roots[*]}")

exec codex exec --sandbox workspace-write \
  -c "sandbox_workspace_write.writable_roots=[$writable]" "$@" -
