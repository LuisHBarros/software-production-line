#!/usr/bin/env bash
# The quality gates of this project.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v node >/dev/null || { echo "check: node is not installed" >&2; exit 1; }

node --test 'test/*.test.ts'
