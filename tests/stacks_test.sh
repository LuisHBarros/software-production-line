#!/usr/bin/env bash
# The loop on a Go, a Python and a TypeScript project, with their real test runners. The
# agent of tests/fixtures/agent.sh applies prepared patches.
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

fixtures=$root/tests/fixtures
export GIT_CONFIG_GLOBAL=/dev/null

core() {
  (cd "$root" && find production-line.md prompts skills templates scripts adapters -type f \
    -print0 | sort -z | xargs -0 sha256sum)
}
core_before=$(core)

# A repository with the project of a stack, on a feature branch, and a copy of its patches.
stack() { # <go / python / typescript>
  case $1 in
    go) feature=.production-line/features/tips check=.production-line/check.sh
      runtime=go assertion='--- FAIL: Test' ;;
    python) feature=docs/unique-slugs check=scripts/check.sh
      runtime=python3 assertion='AssertionError: ' ;;
    typescript) feature=.production-line/features/format-duration
      check=.production-line/check.sh runtime=node assertion='[ERR_ASSERTION]' ;;
  esac
  cp -R "$fixtures/$1/patches" "$T/patches"
  cp -R "$fixtures/$1/project" "$T/project"
  cd "$T/project"
  git init -q -b main
  git config user.name test
  git config user.email test@example.com
  git add -A
  git commit -qm "start"
  git ls-files -z '*.md' | xargs -0 sed -i "s/@COMMIT@/$(git rev-parse HEAD)/"
  git commit -qam "docs: name the commit"
  git switch -qc feature/x
}

run_loop() {
  code=0
  out=$("$root/scripts/ralph.sh" --agent "$fixtures/agent.sh" "$feature" \
    -- "$T/patches" 2>&1) || code=$?
  echo "$out"
}

stages() {
  git log --reverse --format='%(trailers:key=Production-Line,valueonly,separator=)' main.. |
    paste -sd,
}

expect_stages() { # <task and stage>…
  local expected
  expected=$(printf "${feature##*/}/%s\n" "$@" | paste -sd,)
  [[ $(stages) == "$expected" ]] || fail "commits $expected, not $(stages)"
}

completes() { # <stack>
  local commits i
  stack "$1"
  run_loop
  expect_code 0
  [[ ${out##*$'\n'} == "ralph: DONE: no open tasks" ]] || fail "DONE in the last line"
  expect_stages "T01 test" "T01 build" "FIX-001 test" "FIX-001 fix"
  [[ -z $(git status --porcelain) ]] || fail "a clean tree"

  mapfile -t commits < <(git rev-list --reverse main..)
  for i in "${!commits[@]}"; do
    git switch -q --detach "${commits[i]}"
    code=0
    out=$("$check" 2>&1) || code=$?
    echo "== check of commit $((i + 1)): exit code $code"
    if ((i % 2)); then
      expect_code 0
    else
      ((code)) || fail "failing checks on a test commit"
      expect_out "$assertion"
    fi
  done
  [[ $(core) == "$core_before" ]] || fail "the same core as before the run"
}

test_go_completes() { completes go; }
test_python_completes() { completes python; }
test_typescript_completes() { completes typescript; }

# The agent ticks the box all the same, so only the real tests can tell.
stops_without_the_build() { # <stack>
  stack "$1"
  rm "$T/patches/T01-build.patch"
  run_loop
  expect_code 1
  expect_out "ralph: FAILED T01 3-build: the checks fail"
}

test_go_stops_without_the_build() { stops_without_the_build go; }
test_python_stops_without_the_build() { stops_without_the_build python; }
test_typescript_stops_without_the_build() { stops_without_the_build typescript; }

test_stops_without_the_tests() {
  stack go
  rm "$T/patches/T01-test.patch"
  run_loop
  expect_code 1
  expect_out "ralph: FAILED T01 2-test: nothing was committed"
}

test_stops_without_the_regression_test() {
  stack go
  rm "$T/patches/FIX-001-test.patch"
  run_loop
  expect_code 1
  expect_out "ralph: FAILED FIX-001 6-fix-execution: no commit with a regression test"
}

test_stops_without_the_fix() {
  stack go
  rm "$T/patches/FIX-001-fix.patch"
  run_loop
  expect_code 1
  expect_out "ralph: FAILED FIX-001 6-fix-execution: "
}

# Every command of PATH except the runtime.
stops_without_the_runtime() { # <stack>
  local dirs dir
  stack "$1"
  mkdir "$T/bin"
  IFS=: read -ra dirs <<<"$PATH"
  for dir in "${dirs[@]}"; do ln -s "$dir"/* "$T/bin/" 2>/dev/null || true; done
  rm "$T/bin/$runtime"
  PATH=$T/bin run_loop
  expect_code 1
  expect_out "check: $runtime is not installed"
  expect_out "ralph: FAILED before the first session: the checks fail"
  [[ -z $(stages) ]] || fail "no commits"
}

test_go_stops_without_the_runtime() { stops_without_the_runtime go; }
test_python_stops_without_the_runtime() { stops_without_the_runtime python; }
test_typescript_stops_without_the_runtime() { stops_without_the_runtime typescript; }

run_tests
