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
