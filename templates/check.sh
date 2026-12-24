#!/usr/bin/env bash
# The quality gates of this project. It must fail if one of them fails or cannot run.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

# need <tool>…: stops if one is not installed, so that no gate is skipped silently.
need() {
  local tool
  for tool in "$@"; do
    command -v "$tool" >/dev/null || { echo "check: $tool is not installed" >&2; exit 1; }
  done
}

need git # and every other tool that the gates use

# Replace the two lines below with one command for each gate.
echo "check: no gates yet: write them in ${BASH_SOURCE[0]}" >&2
exit 1
