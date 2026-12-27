#!/usr/bin/env bash
# tests/report.sh
# The Test report of this repository: runs every test and writes the results to
# $PL_TEST_REPORT. The ID of a test is its file and its function. A file that does not get to
# the end of run_tests, for example because of a syntax error, is one error. The Go tests of spl/
# follow, once it has a Go file: the ID is the package and the test, and a package that does not
# compile is one error.
set -euo pipefail
shopt -s nullglob

: "${PL_TEST_REPORT:?is not set: run scripts/test-report.sh}"
tests=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
spl=$tests/../spl
results=$(mktemp -d)
trap 'rm -rf "$results"' EXIT

# Its exit code says nothing more than the results.
PL_TEST_RESULTS=$results "$tests/run.sh" || true

# The results of go test -json, one line for each test. Only the lines with the result of a test
# or a package are read, and the order of their keys is fixed. The name of a test stays as JSON has
# it, where a backslash stands before a quote.
go_results() {
  local line='^\{("Time":"[^"]*",)?"Action":"(pass|fail|skip)","Package":"([^"]*)"(,"Test":"(([^"\\]|\\.)*)")?.*'
  if ! command -v go >/dev/null; then
    printf 'error\tspl: go is not installed\n'
    return
  fi
  { (cd "$spl" && go test -json -count=1 ./...) || true; } | sed -nE "s/$line/\\2\\t\\3\\t\\5/p" |
    awk -F '\t' '
      BEGIN { result["pass"] = "passed"; result["fail"] = "failed"; result["skip"] = "skipped" }
      $3 != "" {
        print result[$1] "\t" $2 " " $3
        if ($1 == "fail") explained[$2] = 1
        next
      }
      # No test of the package failed, so it did not compile or could not start.
      $1 == "fail" && !($2 in explained) { print "error\t" $2 }'
}

{
  for file in "$tests"/*_test.sh; do
    name=${file##*/}
    if [[ -f $results/$name ]]; then
      cat "$results/$name"
    else
      printf 'error\t%s\n' "$name"
    fi
  done
  if [[ -n $(git -C "$tests/.." ls-files --cached --others --exclude-standard 'spl/*.go') ]]; then
    go_results
  fi
  echo complete
} >"$PL_TEST_REPORT"
