#!/usr/bin/env bash
# scripts/check.sh
# Runs the quality gates of the project in the current directory: the command that its
# PROJECT.md has as Check. Returns the exit code of that command.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
cd "$(git rev-parse --show-toplevel)"

words=$(project_command Check)
mapfile -t command <<<"$words"
exec "${command[@]}"
