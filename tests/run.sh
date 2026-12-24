#!/usr/bin/env bash
# tests/run.sh [file…]
# Runs the test files at the same time, by default every tests/*_test.sh. It fails if one
# fails or if there are none.
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")" || exit 1

files=("$@")
(($#)) || files=(*_test.sh)
[[ -f ${files[0]} ]] || { echo "tests: there are no tests" >&2; exit 1; }

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
pids=()
for i in "${!files[@]}"; do
  bash "${files[i]}" >"$logs/$i" 2>&1 &
  pids+=($!)
done

failed=0
for i in "${!files[@]}"; do
  wait "${pids[i]}" || failed=1
  cat "$logs/$i"
done
exit "$failed"
