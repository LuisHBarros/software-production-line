#!/usr/bin/env bash
# The quality gates of this project.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v go >/dev/null || { echo "check: go is not installed" >&2; exit 1; }

go vet ./...
go test ./...
