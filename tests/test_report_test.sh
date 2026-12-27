#!/usr/bin/env bash
# scripts/test-report.sh, templates/test-report.sh and tests/report.sh.
# shellcheck disable=SC2016 # code for the reports, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Sets $code, $out and $err.
report() {
  code=0
  out=$(bash "$root/scripts/test-report.sh" 2>"$T/err") || code=$?
  err=$(<"$T/err")
  printf 'code: %s\nout: %s\nerr: %s\n' "$code" "$out" "$err"
}

# A repository whose Test report is $1, by default report.sh with the code $2.
reported() { # [command] [code]
  repository
  project_md .production-line "Test report: ${1:-./report.sh}"
  printf '#!/usr/bin/env bash\n%s\n' "${2:-}" >report.sh
  chmod +x report.sh
}

# writes <line>…: report.sh writes these lines and nothing else. They can have \t and \r.
writes() {
  printf '%b\n' "$@" >lines
  printf '#!/usr/bin/env bash\ncat lines >"$PL_TEST_REPORT"\n' >report.sh
}

expect_report() { # <line>…
  expect_code 0
  [[ $out == "$(printf '%b\n' "$@")" ]] || fail "this report on stdout: $*"
}

expect_invalid() { # <reason>
  expect_code 1
  [[ -z $out ]] || fail "nothing on stdout"
  [[ $err == *"$1"* ]] || fail "the reason on stderr: $1"
}

test_prints_a_valid_report() {
  reported
  writes 'passed\ta' 'skipped\tb' complete
  report
  expect_report 'passed\ta' 'skipped\tb' complete
}

test_a_report_with_failures_is_valid() {
  reported
  writes 'passed\ta' 'failed\tb' 'error\tc' complete
  report
  expect_report 'passed\ta' 'failed\tb' 'error\tc' complete
}

# The runner of the tests fails if a test does.
test_the_exit_code_of_the_command_does_not_matter() {
  local n
  for n in 0 1 7; do
    [[ ! -d $T/repo ]] || rm -r "$T/repo"
    cd "$T"
    reported ./report.sh 'printf "failed\ta\ncomplete\n" >"$PL_TEST_REPORT"; exit '"$n"
    report
    expect_report 'failed\ta' complete
  done
}

test_the_output_of_the_tests_goes_to_stderr() {
  reported ./report.sh 'echo "from stdout"; echo "from stderr" >&2
    printf "passed\ta\ncomplete\n" >"$PL_TEST_REPORT"'
  report
  expect_report 'passed\ta' complete
  [[ $err == *"from stdout"* && $err == *"from stderr"* ]] || fail "both on stderr"
}

test_ids_stay_as_they_are() {
  local id='pkg/a_test.x::Test (1, 2) "é" * [a-z]+ $HOME `b`'
  reported
  writes "passed\t  $id" 'passed\ta\\nb' complete
  report
  expect_code 0
  [[ $out == *$'passed\t  '"$id"$'\n'* ]] || fail "the ID: $id"
  [[ $out == *$'passed\ta\\nb\n'* ]] || fail 'the ID: a\nb'
}

test_runs_the_command_at_the_root_with_its_arguments() {
  reported './report.sh --all  src' 'echo "ran in $PWD with $#: $*"
    printf "passed\ta\ncomplete\n" >"$PL_TEST_REPORT"'
  mkdir -p a/b
  cd a/b
  report
  expect_report 'passed\ta' complete
  [[ $err == *"ran in $T/repo with 2: --all src"* ]] || fail "the root and two arguments"
}

test_a_report_without_an_end_is_not_valid() {
  reported
  writes 'passed\ta' 'passed\tb'
  report
  expect_invalid complete
  writes complete 'passed\ta'
  report
  expect_invalid complete
}

test_no_report_is_not_valid() {
  reported ./report.sh 'exit 0'
  report
  expect_invalid complete
  # The process ends before its first test.
  printf '#!/usr/bin/env bash\nkill -9 $$\n' >report.sh
  report
  expect_invalid complete
}

test_a_report_without_tests_is_not_valid() {
  reported
  writes complete
  report
  expect_invalid "no test"
}

test_an_unknown_result_is_not_valid() {
  local line
  reported
  for line in 'broken\tb' 'PASSED\tb' ' passed\tb' '\tb' 'some text'; do
    writes 'passed\ta' "$line" complete
    report
    expect_invalid "unknown result"
  done
}

test_an_id_twice_is_not_valid() {
  reported
  writes 'passed\tthe test' 'passed\tb' 'failed\tthe test' complete
  report
  expect_invalid twice
  [[ $err == *"the test"* ]] || fail "the ID"
}

test_an_empty_id_is_not_valid() {
  local line
  reported
  for line in 'passed\t' passed; do
    writes 'passed\ta' "$line" complete
    report
    expect_invalid empty
  done
}

test_an_id_with_control_characters_is_not_valid() {
  local id
  reported
  for id in 'b\tc' 'b\r' 'b\x1b[31m'; do
    writes 'passed\ta' "passed\t$id" complete
    report
    expect_invalid "control character"
  done
}

# check.sh and test-report.sh have the same rules, and check.sh says the same as always.
expect_both_refuse() { # <command> <reason of check.sh> <reason of test-report.sh>
  project_md .production-line "Check: $1" "Test report: $1"
  run "$root/scripts/check.sh"
  expect_code 1
  [[ $out == "check: $2" ]] || fail "check.sh says: check: $2"
  report
  expect_invalid "$3"
  [[ $err != *"it ran"* ]] || fail "the command does not run: $1"
}

test_refuses_shell_syntax() {
  local command
  reported ./report.sh 'echo "it ran"'
  for command in './report.sh; true' './report.sh && true' './report.sh | cat' \
    './report.sh > log' './report.sh $HOME' './report.sh (a)' './report.sh "a b"' \
    "./report.sh 'a b'"; do
    expect_both_refuse "$command" \
      "Check has shell operators or quotes: $command. Put them in a script and run that" \
      "Test report has shell operators or quotes: $command. Put them in a script and run that"
  done
}

test_refuses_a_command_that_cannot_run() {
  local command
  reported ./report.sh 'echo "it ran"'
  chmod -x report.sh
  for command in no-such-command ./missing/report.sh; do
    expect_both_refuse "$command --all" "$command was not found or is not executable" \
      "$command was not found or is not executable"
  done
  project_md .production-line "Test report: ./report.sh"
  report
  expect_invalid ./report.sh
  [[ $err != *"it ran"* ]] || fail "the command does not run"
}

test_refuses_a_missing_setting() {
  reported
  sed -i '/^- Test report:/d' .production-line/PROJECT.md
  report
  expect_invalid "the setting Test report is missing"
}

# The report of an outer run is neither read nor changed.
test_does_not_use_the_report_of_an_outer_run() {
  printf 'passed\touter\ncomplete\n' >"$T/outer"
  export PL_TEST_REPORT=$T/outer
  reported ./report.sh 'exit 0'
  report
  expect_invalid complete
  writes 'passed\tinner' complete
  report
  expect_report 'passed\tinner' complete
  [[ $(<"$T/outer") == $'passed\touter\ncomplete' ]] || fail "the outer report did not change"
}

test_the_template_fails_until_it_is_configured() {
  local template=$root/templates/test-report.sh
  [[ -f $template ]] || fail "templates/test-report.sh"
  reported
  cp "$template" report.sh
  chmod +x report.sh
  report
  expect_invalid complete
  [[ $err == *"report.sh"* ]] || fail "a message that says which file to fill in"
}

# A repository with the scripts of these tests and other test files.
test_reports_the_tests_of_this_repository() {
  reported tests/report.sh
  mkdir tests
  cp "$root/tests/helpers.sh" "$root/tests/run.sh" "$root/tests/report.sh" tests/
  chmod +x tests/report.sh
  cat >tests/some_test.sh <<'SH'
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"
test_passes() { true; }
test_fails() { false; }
test_has_no_variable_of_the_outer_run() { [[ -z $(env | grep '^PL_') ]]; }
run_tests
SH
  # It does not parse, so none of its tests runs.
  printf '%s\n' '. "$(dirname "$0")/helpers.sh"' 'test_a() { true; }' 'if' 'run_tests' \
    >tests/broken_test.sh
  # It ends without an error, but without running its tests.
  printf '%s\n' 'test_a() { true; }' 'exit 0' >tests/silent_test.sh
  report
  expect_code 0
  out=$(sort <<<"$out")
  [[ $out == "$(sort <<'REPORT'
complete
error	broken_test.sh
error	silent_test.sh
failed	some_test.sh test_fails
passed	some_test.sh test_has_no_variable_of_the_outer_run
passed	some_test.sh test_passes
REPORT
  )" ]] || fail "the result of each test, not: $out"
}

# The shell ends with 127 if it does not find a command, and with 126 if it cannot execute it.
test_a_test_without_its_command_is_an_error() {
  reported tests/report.sh
  mkdir tests
  cp "$root/tests/helpers.sh" "$root/tests/run.sh" "$root/tests/report.sh" tests/
  chmod +x tests/report.sh
  cat >tests/some_test.sh <<'SH'
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"
test_is_false() { false; }
test_has_no_command() { no-such-command; }
test_cannot_execute() { touch tool; ./tool; }
test_passes() { true; }
run_tests
SH
  report
  expect_code 0
  [[ $(sort <<<"$out") == "$(sort <<'REPORT'
complete
error	some_test.sh test_cannot_execute
error	some_test.sh test_has_no_command
failed	some_test.sh test_is_false
passed	some_test.sh test_passes
REPORT
  )" ]] || fail "both as errors and the assertion as failed, not: $out"
  # All three still count as failed.
  [[ $err == *"some_test.sh: 1 of 4 passed"* ]] || fail "three failed tests in the output"
  printf '%s\n' "$out" >"$T/after"
  sed 's/^[a-z]*\t/passed\t/' "$T/after" >"$T/before"
  run bash "$root/scripts/red.sh" "$T/before" "$T/after"
  expect_code 1
  expect_out "some_test.sh test_cannot_execute"
  expect_out "some_test.sh test_has_no_command"
  expect_no_out "some_test.sh test_is_false"
  run bash tests/some_test.sh
  expect_code 1
}

# go test prints JSON, where a quote or a backslash in the name of a subtest has a backslash before it.
test_go_tests_with_quotes_in_their_names_have_their_own_ids() {
  reported tests/report.sh
  mkdir tests spl
  cp "$root/tests/helpers.sh" "$root/tests/run.sh" "$root/tests/report.sh" tests/
  chmod +x tests/report.sh
  cat >tests/some_test.sh <<'SH'
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"
test_passes() { true; }
run_tests
SH
  printf 'module example.com/quotes\n\ngo 1.21\n' >spl/go.mod
  cat >spl/quotes_test.go <<'GO'
package quotes

import "testing"

func TestTexts(t *testing.T) {
	for _, name := range []string{`"a"`, `"b"`, `c\`, `c\"d`} {
		t.Run(name, func(t *testing.T) {
			if name == `"b"` {
				t.Fail()
			}
		})
	}
}
GO
  report
  expect_code 0
  [[ $(sort <<<"$out") == "$(sort <<'REPORT'
complete
failed	example.com/quotes TestTexts
failed	example.com/quotes TestTexts/\"b\"
passed	example.com/quotes TestTexts/\"a\"
passed	example.com/quotes TestTexts/c\\
passed	example.com/quotes TestTexts/c\\\"d
passed	some_test.sh test_passes
REPORT
  )" ]] || fail "each Go test with its whole name, not: $out"
}

run_tests
