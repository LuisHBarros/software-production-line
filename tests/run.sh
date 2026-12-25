#!/usr/bin/env bash
# tests/run.sh [file…]
# Runs the test files at the same time, by default every tests/*_test.sh. It fails if one
# fails or if there are none. TEST_FILES_AT_ONCE limits how many run at the same time, for a
# machine where all of them together are so slow that the loops in the tests hit their time limit.
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")" || exit 1

files=("$@")
(($#)) || files=(*_test.sh)
[[ -f ${files[0]} ]] || { echo "tests: there are no tests" >&2; exit 1; }

at_once=${TEST_FILES_AT_ONCE:-${#files[@]}}
[[ $at_once =~ ^[1-9][0-9]*$ ]] || { echo "tests: TEST_FILES_AT_ONCE is not a number: $at_once" >&2; exit 1; }

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
for i in "${!files[@]}"; do
  while (($(jobs -rp | wc -l) >= at_once)); do sleep 0.1; done
  { bash "${files[i]}" >"$logs/$i" 2>&1; echo $? >"$logs/$i.code"; } &
done
wait

failed=0
for i in "${!files[@]}"; do
  [[ $(<"$logs/$i.code") == 0 ]] || failed=1
  cat "$logs/$i"
done
exit "$failed"
