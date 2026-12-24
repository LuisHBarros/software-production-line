#!/usr/bin/env bash
# The quality gates of this repository.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v shellcheck >/dev/null || { echo "check: shellcheck is not installed" >&2; exit 1; }

mapfile -t scripts < <(git ls-files --cached --others --exclude-standard '*.sh')
for script in "${scripts[@]}"; do bash -n "$script"; done
shellcheck "${scripts[@]}"
tests/run.sh
