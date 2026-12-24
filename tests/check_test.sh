#!/usr/bin/env bash
# scripts/check.sh, which runs the project's own check, and templates/check.sh.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

check() { run "$root/scripts/check.sh"; }

# A repository whose Check is $1. check.sh there tells where and how it was called.
checked() {
  repository
  project_md .production-line "Check: $1"
  cat >check.sh <<'SH'
#!/usr/bin/env bash
echo "ran in $PWD with $#: $*"
exit "$(cat code 2>/dev/null || echo 0)"
SH
  chmod +x check.sh
}

expect_code_not_0() { [[ $code != 0 ]] || fail "an exit code that is not 0"; }

test_returns_the_exit_code() {
  local n
  checked ./check.sh
  for n in 0 1 7; do
    echo "$n" >code
    check
    expect_code "$n"
    expect_out "ran in $T/repo with 0:"
  done
}

test_passes_the_arguments() {
  checked './check.sh --all  src'
  check
  expect_code 0
  expect_out "with 2: --all src"
}

test_finds_the_command_in_path() {
  checked 'project-tool verify'
  mkdir "$T/bin"
  printf '#!/usr/bin/env bash\necho "tool $*"\nexit 7\n' >"$T/bin/project-tool"
  chmod +x "$T/bin/project-tool"
  export PATH=$T/bin:$PATH
  check
  expect_code 7
  expect_out "tool verify"
}

test_runs_from_the_root() {
  checked ./check.sh
  mkdir -p a/b
  cd a/b
  check
  expect_code 0
  expect_out "ran in $T/repo with"
}

test_works_with_docs() {
  checked ./unused.sh
  rm -r .production-line
  project_md docs
  check
  expect_code 0
  expect_out "ran in"
}

test_fails_without_a_project_file() {
  repository
  check
  expect_code_not_0
  expect_out "no PROJECT.md in .production-line/ or docs/"
}

test_fails_without_a_command() {
  checked "<command>"
  check
  expect_code_not_0
  expect_out "the setting Check is missing"
  sed -i '/^- Check:/d' .production-line/PROJECT.md
  check
  expect_code_not_0
  expect_out "the setting Check is missing"
}

test_fails_if_the_command_does_not_exist() {
  checked "no-such-command --all"
  check
  expect_code_not_0
  expect_out no-such-command
  project_md .production-line "Check: ./missing/check.sh"
  check
  expect_code_not_0
  expect_out ./missing/check.sh
}

test_fails_if_the_file_is_not_executable() {
  checked ./check.sh
  chmod -x check.sh
  check
  expect_code_not_0
  expect_out ./check.sh
  [[ $out != *"ran in"* ]] || fail "the check does not run"
}

# Each of these would run something else than the person reads. check.sh must not start.
test_refuses_shell_syntax() {
  local command
  checked ./check.sh
  for command in './check.sh; true' './check.sh && true' './check.sh || true' \
    './check.sh & true' './check.sh | cat' './check.sh < code' './check.sh > log' \
    './check.sh $HOME' './check.sh (a)' './check.sh a)' './check.sh "a b"' \
    "./check.sh 'a b'"; do
    project_md .production-line "Check: $command"
    check
    expect_code_not_0
    expect_out script
    [[ $out != *"ran in"* && ! -e log ]] || fail "the check does not run: $command"
  done
}

test_the_template_fails_until_it_is_configured() {
  checked .production-line/check.sh
  cp "$root/templates/check.sh" .production-line/check.sh
  chmod +x .production-line/check.sh
  check
  expect_code_not_0
  [[ -n $out ]] || fail "a message that says why"
}

# The name of the function is free: this calls the first one that the template defines.
test_the_template_can_require_a_tool() {
  repository
  [[ -f $root/templates/check.sh ]] || fail "templates/check.sh"
  cat >call.sh <<'SH'
call() {
  local name
  name=$(declare -F | sed 's/^declare -f //' | grep -vx call | head -n 1)
  [[ -n $name ]] || { echo "the template has no function"; exit 1; }
  "$name" bash
  echo "bash is there"
  "$name" no-such-tool
  echo "went on"
}
trap call EXIT
. "$1"
SH
  run bash call.sh "$root/templates/check.sh"
  expect_code_not_0
  expect_out "bash is there"
  expect_out no-such-tool
  [[ $out != *"went on"* ]] || fail "it stops at the missing tool"
}

test_this_repository_has_its_settings() {
  local key
  cd "$root"
  [[ -f .production-line/PROJECT.md ]] || fail ".production-line/PROJECT.md"
  for key in Status "Discovered at" Check "Base branch" "Test paths" "Gate paths" \
    "Allowed commands" Sources Features Learnings; do
    run bash -c '. scripts/lib.sh; setting "$0"' "$key"
    expect_code 0
  done
  run bash -c '. scripts/lib.sh; setting Check'
  [[ $out == .production-line/check.sh ]] || fail "Check is .production-line/check.sh"
}

run_tests
