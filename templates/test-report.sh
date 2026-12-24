#!/usr/bin/env bash
# The test report of this project: runs all its tests and writes one result for each to the file
# $PL_TEST_REPORT, which the caller sets. The exit code does not matter.
#
# The file has one line for each test: the result, a tab and the ID of the test. An ID is always
# the same for the same test, is there only once and has no control characters. The results are:
#   passed
#   failed    the test started and did not pass
#   error     a test, or a file or package with tests, could not load or start
#   skipped
# The last line is: complete. Write it only after every test has its result, so that a run that
# ends too early is noticed.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

: "${PL_TEST_REPORT:?is not set}"

# Replace the two lines below: run the tests, and write their results and then complete.
echo "test-report: no tests yet: run them in ${BASH_SOURCE[0]}" >&2
exit 1
