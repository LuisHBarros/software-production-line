#!/usr/bin/env bash
# scripts/check.sh
# Runs the quality gates of the project in the current directory: the command that its
# PROJECT.md has as Check. Returns the exit code of that command.
set -euo pipefail

die() { echo "check: $*" >&2; exit 1; }

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
cd "$(git rev-parse --show-toplevel)"

check=$(setting Check)
# No shell reads the command, so these would not do what the person who approved it expects.
[[ $check != *[\;\&\|\<\>\$\(\)\"\']* ]] ||
  die "Check has shell operators or quotes: $check. Put them in a script and run that"
read -ra command <<<"$check"

path=$(type -P -- "${command[0]}") || die "${command[0]} was not found or is not executable"
[[ -f $path && -x $path ]] || die "${command[0]} is not an executable file"
exec "${command[@]}"
