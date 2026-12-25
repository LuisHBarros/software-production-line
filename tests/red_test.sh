#!/usr/bin/env bash
# scripts/red.sh, with report files only. The tests run outside of a repository.
# shellcheck disable=SC2016 # IDs with a $ or a backtick
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# lines "<result> <ID>"…: a report with these tests.
lines() {
  local line
  for line in "$@"; do printf '%s\t%s\n' "${line%% *}" "${line#* }"; done
  echo complete
}
before() { lines "$@" >before; }
after() { lines "$@" >after; }
# exceptions <ID>…
exceptions() { printf '%s\n' "$@" >exceptions; }
# The report of the commit with only the changes of the tests.
alone() { lines "$@" >alone; }

# Compares before and after, with the files exceptions and alone if there are any. It changes no
# file.
red() {
  local file files=(before after)
  [[ ! -f alone || -f exceptions ]] || : >exceptions
  [[ ! -f exceptions ]] || files+=(exceptions)
  [[ ! -f alone ]] || files+=(alone)
  rm -rf "$T/copy"
  mkdir "$T/copy"
  cp "${files[@]}" "$T/copy"
  run bash "$root/scripts/red.sh" "${files[@]}"
  for file in "${files[@]}"; do
    cmp "$file" "$T/copy/$file" || fail "$file did not change"
  done
}

expect_valid() { expect_code 0; }

# Red is not valid, and one line has all of these texts.
expect_reason() { # <text>…
  local line text
  expect_code 1
  while IFS= read -r line; do
    for text in "$@"; do [[ $line == *"$text"* ]] || continue 2; done
    return 0
  done <<<"$out"
  fail "one line with: $*"
}

# Rule 1: both reports are valid, and nothing fails in the first one.

test_a_new_test_that_fails_is_valid() {
  before "passed old_a" "skipped old_b"
  after "passed old_a" "skipped old_b" "failed new_c"
  red
  expect_valid
}

test_the_order_of_the_tests_does_not_matter() {
  before "passed old_a" "passed old_b" "skipped old_c"
  after "failed new_d" "skipped old_c" "passed old_b" "passed old_a"
  red
  expect_valid
}

test_rejects_a_test_that_fails_before_the_change() {
  local result
  for result in failed error; do
    before "passed old_a" "$result old_b"
    after "passed old_a" "passed old_b" "failed new_c"
    red
    expect_reason old_b before
    expect_no_out old_a
  done
}

# invalid_reports <file> <line>…: the file is not valid in each of these ways. The lines are
# those of the valid report, without the end.
invalid_reports() {
  local file=$1 end
  shift
  local ends=('' 'broken\tother\ncomplete\n' 'passed\ncomplete\n' 'passed\t\ncomplete\n'
    'passed\told_a\ncomplete\n' 'passed\tx\ty\ncomplete\n' 'complete\npassed\tother\n')
  for end in "${ends[@]}"; do
    {
      lines "$@" | sed '$d'
      printf '%b' "$end"
    } >"$file"
    red
    expect_reason "$file" "not valid"
  done
  # Without any test, and without anything.
  echo complete >"$file"
  red
  expect_reason "$file" "not valid"
  : >"$file"
  red
  expect_reason "$file" "not valid"
}

test_rejects_an_invalid_report_before_the_change() {
  after "passed old_a" "failed new_b"
  invalid_reports before "passed old_a"
}

test_rejects_an_invalid_report_after_the_change() {
  before "passed old_a"
  invalid_reports after "passed old_a" "failed new_b"
}

# Rule 2: a test that is new, or that passed before, is failed.

test_an_earlier_test_that_fails_now_is_valid() {
  before "passed old_a" "passed old_b"
  after "passed old_a" "failed old_b"
  alone "passed old_a" "failed old_b"
  red
  expect_valid
}

# The change broke it in the code, so the changes of the tests alone do not make it fail.
test_rejects_an_earlier_test_that_the_changes_of_the_tests_do_not_make_fail() {
  local result
  before "passed old_a" "passed old_b"
  after "passed old_a" "failed old_b"
  for result in passed error skipped; do
    alone "passed old_a" "$result old_b"
    red
    expect_reason "do not make it fail" old_b
    expect_reason "no test failed"
    expect_no_out old_a
  done
  rm alone
  red
  expect_reason "do not make it fail" old_b
}

test_a_new_test_that_fails_needs_no_report_with_only_the_tests() {
  before "passed old_a"
  after "failed old_a" "failed new_b"
  red
  expect_valid
}

test_rejects_an_invalid_report_with_only_the_tests() {
  before "passed old_a"
  after "failed old_a"
  invalid_reports alone "failed old_a"
}

# For example, only lint failed.
test_rejects_red_if_no_test_fails() {
  before "passed old_a"
  after "passed old_a"
  red
  expect_reason failed
}

test_rejects_red_if_only_a_test_fails_that_was_skipped() {
  before "passed old_a" "skipped old_b"
  after "passed old_a" "failed old_b"
  red
  expect_reason failed
}

test_exceptions_do_not_replace_a_test_that_fails() {
  before "passed old_a"
  after "passed old_a" "passed new_b"
  exceptions new_b
  red
  expect_reason failed
}

# Rule 3: every new test is failed, unless an exception names it.

test_rejects_a_new_test_that_does_not_fail() {
  local result
  for result in passed skipped; do
    before "passed old_a"
    after "passed old_a" "failed new_b" "$result new_c"
    red
    expect_reason new_c "$result"
    expect_no_out new_b
  done
}

test_a_new_test_that_does_not_fail_can_be_an_exception() {
  local result
  for result in passed skipped; do
    before "passed old_a"
    after "passed old_a" "failed new_b" "$result new_c"
    exceptions new_c
    red
    expect_valid
  done
}

test_an_exception_is_only_for_the_test_that_it_names() {
  before "passed old_a"
  after "passed old_a" "failed new_b" "passed new_c" "passed new_d"
  exceptions new_c
  red
  expect_reason new_d passed
  expect_no_out new_c
}

test_a_file_without_exceptions_allows_nothing() {
  before "passed old_a"
  after "passed old_a" "failed new_b"
  : >exceptions
  red
  expect_valid
  after "passed old_a" "failed new_b" "passed new_c"
  red
  expect_reason new_c passed
}

# Rule 4: no test is error, and there is no exception from it.

test_rejects_a_test_that_could_not_run() {
  before "passed old_a" "passed old_b"
  after "passed old_a" "passed old_b" "failed new_c" "error new_d"
  red
  expect_reason new_d error
  after "passed old_a" "error old_b" "failed new_c"
  red
  expect_reason old_b error
}

test_a_test_that_could_not_run_cannot_be_an_exception() {
  before "passed old_a" "passed old_b"
  after "passed old_a" "error old_b" "failed new_c" "error new_d"
  exceptions old_b new_d
  red
  expect_reason old_b error
  expect_reason new_d error
}

# Rule 5: every earlier test is still there and did not become skipped, unless an exception
# names it.

test_rejects_an_earlier_test_that_is_gone() {
  local result
  for result in passed skipped; do
    before "passed old_a" "$result old_b"
    after "passed old_a" "failed new_c"
    red
    expect_reason old_b
    expect_no_out old_a
  done
}

test_rejects_an_earlier_test_that_became_skipped() {
  before "passed old_a" "passed old_b"
  after "passed old_a" "skipped old_b" "failed new_c"
  red
  expect_reason old_b skipped
  expect_no_out old_a
}

test_an_earlier_test_that_is_gone_or_skipped_can_be_an_exception() {
  before "passed old_a" "passed old_b" "passed old_c"
  after "passed old_a" "skipped old_b" "failed new_d"
  exceptions old_b old_c
  red
  expect_valid
}

# All rules.

test_names_every_reason_on_its_own_line() {
  before "passed old_a" "passed old_b" "passed old_c" "failed old_d"
  after "passed old_a" "skipped old_b" "passed old_d" "failed new_e" "passed new_f" \
    "skipped new_g" "error new_h"
  red
  expect_reason old_b skipped
  expect_reason old_c
  expect_reason old_d before
  expect_reason new_f passed
  expect_reason new_g skipped
  expect_reason new_h error
  ! grep -E '(old|new)_.*(old|new)_' <<<"$out" || fail "one test on each line"
}

# IDs are texts, not words, lists or patterns.
ids=('pkg/a_test.x::Test (1, 2) "é" * [a-z]+ $HOME `b`' 'a, b' 'a.c' '^a|b$' 'a\nb' '-n' '%s'
  "it's 100% / & done" 'complete')

test_ids_can_have_any_characters() {
  local id
  for id in "${ids[@]}"; do
    rm -f exceptions
    before "passed old_a"
    after "passed old_a" "failed $id"
    red
    expect_valid
    after "passed old_a" "failed new_b" "passed $id"
    red
    expect_reason "$id" passed
    exceptions "$id"
    red
    expect_valid
    before "passed old_a" "passed $id"
    after "passed old_a" "failed new_b"
    red
    expect_valid
    rm exceptions
    red
    expect_reason "$id"
  done
}

test_an_exception_names_the_whole_id() {
  local pair
  # <exception>=<another test>
  for pair in 'a.c=abc' 'a=a b' 'a b=a' 'a, b=a' 'a, b=b' '.*=abc' '[ab]=a' 'Test=test' 'a*=aa'; do
    before "passed old_x"
    after "passed old_x" "failed new_y" "passed ${pair#*=}"
    exceptions "${pair%%=*}"
    red
    expect_reason "${pair#*=}" passed
  done
}

run_tests
