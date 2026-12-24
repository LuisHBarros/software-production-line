#!/usr/bin/env bash
# The test report of this project: writes the result of each test to $PL_TEST_REPORT.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

command -v go >/dev/null || { echo "test-report: go is not installed" >&2; exit 1; }

# Only the lines with the result of a test or a package. The order of their keys is fixed.
line='^\{("Time":"[^"]*",)?"Action":"(pass|fail|skip)","Package":"([^"]*)"(,"Test":"([^"]*)")?.*'
{
  { go test -json -count=1 ./... || true; } | sed -nE "s/$line/\\2\\t\\3\\t\\5/p" |
    awk -F '\t' '
      BEGIN { result["pass"] = "passed"; result["fail"] = "failed"; result["skip"] = "skipped" }
      $3 != "" {
        print result[$1] "\t" $2 " " $3
        if ($1 == "fail") explained[$2] = 1
        next
      }
      # No test of the package failed, so it did not compile or could not start.
      $1 == "fail" && !($2 in explained) { print "error\t" $2 }'
  echo complete
} >"$PL_TEST_REPORT"
