#!/usr/bin/env bash
# tests/report.sh
# The Test report of this repository: runs every test and writes the results to
# $PL_TEST_REPORT. The ID of a test is its file and its function. A file that does not get to
# the end of run_tests, for example because of a syntax error, is one error.
set -euo pipefail
shopt -s nullglob

: "${PL_TEST_REPORT:?is not set: run scripts/test-report.sh}"
tests=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
results=$(mktemp -d)
trap 'rm -rf "$results"' EXIT

# Its exit code says nothing more than the results.
PL_TEST_RESULTS=$results "$tests/run.sh" || true

{
  for file in "$tests"/*_test.sh; do
    name=${file##*/}
    if [[ -f $results/$name ]]; then
      cat "$results/$name"
    else
      printf 'error\t%s\n' "$name"
    fi
  done
  echo complete
} >"$PL_TEST_REPORT"
