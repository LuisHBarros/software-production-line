#!/usr/bin/env bash
# scripts/test-report.sh
# Runs the tests of the project in the current directory with the command that its PROJECT.md
# has as Test report. The command writes the result of each test to $PL_TEST_REPORT. Prints this
# report on stdout, and the output of the tests on stderr. The exit code is 0 if the report is
# valid, also with failed tests, and 1 with the reason if it is not.
# templates/test-report.sh describes the format.
set -euo pipefail

die() { echo "test-report: $*" >&2; exit 1; }

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
cd "$(git rev-parse --show-toplevel)"

# invalid_reason: why the report on stdin is not valid, or nothing if it is. Without a locale,
# so that the same report gets the same answer everywhere.
invalid_reason() {
  LC_ALL=C awk '
    function invalid(text) { if (reason == "") reason = "line " (NR - 1) " " text }
    function check(line,   tab, result, id) {
      tab = index(line, "\t")
      result = tab ? substr(line, 1, tab - 1) : line
      id = tab ? substr(line, tab + 1) : ""
      if (result !~ /^(passed|failed|error|skipped)$/) {
        gsub(/[[:cntrl:]]/, "?", result)
        invalid("has an unknown result: " result)
      } else if (id == "") invalid("has an empty ID")
      else if (id ~ /[[:cntrl:]]/) invalid("has an ID with a control character")
      else if (id in seen) invalid("has an ID that is there twice: " id)
      seen[id] = 1
    }
    # The last line is no test.
    NR > 1 { check(last) }
    { last = $0 }
    END {
      if (last != "complete") reason = "the last line of the report is not: complete"
      else if (NR == 1) reason = "the report has no test"
      if (reason != "") print reason
    }'
}

words=$(project_command "Test report")
mapfile -t command <<<"$words"

directory=$(mktemp -d)
trap 'rm -rf "$directory"' EXIT
export PL_TEST_REPORT=$directory/report
# Failing tests are normal here, so only the report counts.
"${command[@]}" >&2 || true

[[ -f $PL_TEST_REPORT ]] ||
  die "the command wrote no report to \$PL_TEST_REPORT, with the last line: complete"
reason=$(invalid_reason <"$PL_TEST_REPORT")
[[ -z $reason ]] || die "$reason"
cat "$PL_TEST_REPORT"
