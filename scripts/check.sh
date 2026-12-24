#!/usr/bin/env bash
# scripts/check.sh
# The quality gates of the project, for the checkout of the current directory.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

# make lint only prints a message without it, and that would pass as a success.
command -v golangci-lint >/dev/null || {
  echo "golangci-lint is not installed: go -C tools install github.com/golangci/golangci-lint/v2/cmd/golangci-lint" >&2
  exit 1
}

make lint
make cover-check
