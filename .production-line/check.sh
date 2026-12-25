#!/usr/bin/env bash
# The quality gates of this repository.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v shellcheck >/dev/null || { echo "check: shellcheck is not installed" >&2; exit 1; }

mapfile -t scripts < <(git ls-files --cached --others --exclude-standard '*.sh')
for script in "${scripts[@]}"; do bash -n "$script"; done
shellcheck "${scripts[@]}"

# spl/ is a Go module of its own. Until it has a Go file, go vet and go test find no package and
# fail, so they start with the first one.
mapfile -t sources < <(git ls-files --cached --others --exclude-standard 'spl/*.go')
if ((${#sources[@]})); then
  command -v go >/dev/null || { echo "check: go is not installed" >&2; exit 1; }
  unformatted=$(cd spl && gofmt -l .)
  [[ -z $unformatted ]] || { printf 'check: not formatted with gofmt:\n%s\n' "$unformatted" >&2; exit 1; }
  (cd spl && go vet ./... && go test ./...)
fi

tests/run.sh
