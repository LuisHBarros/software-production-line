#!/usr/bin/env bash
# The quality gates of this project.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v python3 >/dev/null || { echo "check: python3 is not installed" >&2; exit 1; }

python3 -m unittest discover
