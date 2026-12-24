#!/usr/bin/env bash
# The settings in PROJECT.md: scripts/lib.sh and templates/PROJECT.md.
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Calls one function of lib.sh, as a script does. Sets $code, $out and $err.
lib() {
  code=0
  # shellcheck disable=SC2016 # expanded by the inner shell
  out=$(bash -c 'set -euo pipefail; . "$0"; "$@"' "$root/scripts/lib.sh" "$@" 2>"$T/err") ||
    code=$?
  err=$(<"$T/err")
  printf 'code: %s\nout: %s\nerr: %s\n' "$code" "$out" "$err"
}

expect_value() {
  expect_code 0
  [[ $out == "$1" ]] || fail "the value: $1"
}

expect_error() {
  expect_code 1
  [[ -z $out ]] || fail "nothing on stdout"
  [[ $err == *"$1"* ]] || fail "the error has: $1"
}

test_finds_the_project_in_production_line() {
  repository
  project_md .production-line
  lib project_dir
  expect_value .production-line
}

test_finds_the_project_in_docs() {
  repository
  project_md docs
  mkdir .production-line
  lib project_dir
  expect_value docs
  lib setting Learnings
  expect_value docs/LEARNINGS.md
}

test_prefers_production_line_to_docs() {
  repository
  project_md docs
  project_md .production-line
  lib project_dir
  expect_value .production-line
}

test_the_environment_wins() {
  repository
  project_md .production-line
  project_md tools/line "Check: make verify"
  export PRODUCTION_LINE_DIR=tools/line
  lib project_dir
  expect_value tools/line
  lib setting Check
  expect_value "make verify"
}

test_the_environment_needs_a_project_file() {
  repository
  project_md .production-line
  mkdir empty
  export PRODUCTION_LINE_DIR=empty
  lib project_dir
  expect_error PROJECT.md
}

test_no_project_file_is_an_error() {
  repository
  mkdir .production-line docs
  lib project_dir
  expect_error "no PROJECT.md in .production-line/ or docs/: run project-discovery first"
  lib setting Check
  expect_error "no PROJECT.md"
}

test_reads_a_value_with_spaces() {
  repository
  project_md .production-line "Check:   ./check.sh --all  src   "
  lib setting Check
  expect_value "./check.sh --all  src"
}

test_removes_backticks() {
  repository
  # shellcheck disable=SC2016 # literal backticks
  project_md .production-line 'Check: `make check`' 'Sources: `Makefile`, `ci/*.yml`'
  lib setting Check
  expect_value "make check"
  lib setting Sources
  expect_value "Makefile, ci/*.yml"
}

test_keeps_other_characters() {
  repository
  project_md .production-line 'Check: tool --url=http://host:80/a#b --x=\n&1'
  lib setting Check
  expect_value 'tool --url=http://host:80/a#b --x=\n&1'
}

test_does_not_confuse_similar_keys() {
  repository
  project_md .production-line
  sed -i '/^- Check:/i - Check timeout: 5m' .production-line/PROJECT.md
  lib setting Check
  expect_value ./check.sh
  lib setting "Check timeout"
  expect_value 5m
}

test_the_first_line_of_a_setting_counts() {
  repository
  project_md .production-line
  echo "- Check: another" >>.production-line/PROJECT.md
  lib setting Check
  expect_value ./check.sh
}

test_a_missing_setting_is_an_error() {
  repository
  project_md .production-line
  sed -i '/^- Check:/d' .production-line/PROJECT.md
  lib setting Check
  expect_error ".production-line/PROJECT.md: the setting Check is missing"
}

test_an_empty_setting_is_an_error() {
  repository
  project_md docs "Base branch: "
  lib setting "Base branch"
  expect_error "docs/PROJECT.md: the setting Base branch is missing"
}

test_a_placeholder_is_an_error() {
  repository
  # shellcheck disable=SC2016 # literal backticks
  project_md .production-line "Check: <command>" 'Sources: `<files, separated by commas>`'
  lib setting Check
  expect_error ".production-line/PROJECT.md: the setting Check is missing"
  lib setting Sources
  expect_error ".production-line/PROJECT.md: the setting Sources is missing"
}

test_errors_return_to_the_caller() {
  repository
  # shellcheck disable=SC2016 # expanded by the inner shell
  run bash -c '. "$0"; project_dir || echo "first: $?."; setting Check || echo "second: $?."' \
    "$root/scripts/lib.sh"
  expect_out "first: 1."
  expect_out "second: 1."
}

test_an_optional_setting_has_a_default() {
  repository
  project_md .production-line
  lib optional_setting "Stage timeout" 60m
  expect_value 60m
  echo "- Stage timeout: <duration>" >>.production-line/PROJECT.md
  lib optional_setting "Stage timeout" 60m
  expect_value 60m
}

test_an_optional_setting_can_be_set() {
  repository
  project_md .production-line
  # shellcheck disable=SC2016 # literal backticks
  echo '- Stage timeout: `90s`' >>.production-line/PROJECT.md
  lib optional_setting "Stage timeout" 60m
  expect_value 90s
}

# The files match the patterns, which must not be expanded.
test_items_are_one_per_line() {
  repository
  touch a_test.go b_test.go
  lib items "*_test.go,testdata/ ,  my files/*"
  expect_value $'*_test.go\ntestdata/\nmy files/*'
  lib items "make"
  expect_value make
}

# The files match the pattern, which must not be expanded.
test_a_command_is_one_word_per_line() {
  repository
  touch a_test.go b_test.go
  project_md .production-line "Test report: bash  report.sh --all *_test.go"
  lib project_command "Test report"
  expect_value $'bash\nreport.sh\n--all\n*_test.go'
}

test_a_command_that_cannot_run_is_an_error() {
  repository
  project_md .production-line "Check: ./missing.sh --all"
  lib project_command Check
  expect_error "./missing.sh was not found or is not executable"
  project_md .production-line "Check: ./check.sh | cat"
  lib project_command Check
  expect_error "Check has shell operators or quotes: ./check.sh | cat"
  sed -i '/^- Test report:/d' .production-line/PROJECT.md
  lib project_command "Test report"
  expect_error ".production-line/PROJECT.md: the setting Test report is missing"
}

test_the_template_has_every_setting() {
  local file=$root/templates/PROJECT.md key head settings
  [[ -f $file ]] || fail "templates/PROJECT.md"
  head=$(sed '/^## /,$d' "$file")
  settings=$(sed -e '1,/^## Settings$/d' -e '/^## /,$d' "$file")
  for key in Status "Discovered at"; do
    grep -q "^- $key: " <<<"$head" || fail "$key at the top"
  done
  for key in Check "Test report" "Base branch" "Protected branches" "Test paths" "Gate paths" \
    "Allowed commands" Sources Features Learnings "Stage timeout" "Check timeout"; do
    grep -q "^- $key: " <<<"$settings" || fail "$key under Settings"
  done
}

test_the_template_has_every_section() {
  local file=$root/templates/PROJECT.md section
  [[ -f $file ]] || fail "templates/PROJECT.md"
  for section in "Languages and frameworks" "Architecture and boundaries" Dependencies \
    Commands "Quality gates" Tests CI "External services" "Git conventions" \
    "Agent instructions" "Change together" "Prevention mechanisms" Assumptions; do
    grep -qx "## $section" "$file" || fail "## $section"
  done
  grep -qiE '^\| *purpose *\| *command *\| *source *\|$' "$file" ||
    fail "the table of commands"
}

test_the_template_is_not_ready_to_use() {
  repository
  mkdir .production-line
  cp "$root/templates/PROJECT.md" .production-line/
  lib setting Status
  expect_value PROPOSED
  lib setting "Discovered at"
  expect_error "the setting Discovered at is missing"
  lib setting Check
  expect_error "the setting Check is missing"
}

run_tests
