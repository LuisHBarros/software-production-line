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
  local commits i id
  stack "$1"
  run_loop
  expect_code 0
  [[ ${out##*$'\n'} == "ralph: DONE: no open tasks" ]] || fail "DONE in the last line"
  expect_stages "T01 test" "T01 build" "FIX-001 test" "FIX-001 fix"
  [[ -z $(git status --porcelain) ]] || fail "a clean tree"
  for id in T01 FIX-001; do
    grep -q $'^failed\t' ".git/production-line-red/${feature##*/}-$id" || fail "the evidence of $id"
  done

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

# Adds a file to what the session of the tests of T01 commits.
add_to_the_tests() { # <file> <text>
  git apply --index "$T/patches/T01-test.patch"
  printf '%s\n' "$2" >"$1"
  git add "$1"
  git diff --cached >"$T/patches/T01-test.patch"
  git reset -q --hard
}

# The tests of T01 fail as they should, but the session adds one more that does not. The check
# fails all the same, so only the report can tell.
rejects_another_test() { # <stack> <does not load / skipped / passes> <text in the last line>
  local file text
  stack "$1"
  case $1 in
    go) file=more_test.go text=$'package bill\n\nimport "testing"\n\nfunc TestMore(t *testing.T) ' ;;
    python) file=tests/test_more.py text=$'import unittest\n\nimport slugs\n' ;;
    typescript) file=test/more.test.ts text=$'import { test } from \'node:test\';\n' ;;
  esac
  case "$1 $2" in
    "go does not load") text+='{ missing() }' ;;
    "go skipped") text+='{ t.Skip("later") }' ;;
    "go passes") text+='{ Split(900, 3) }' ;;
    "python does not load") text+='from slugs import missing' ;;
    "python skipped") text+='@unittest.skip("later")' ;;
    "typescript does not load") text+='import { missing } from "../src/duration.ts"; missing();' ;;
    "typescript skipped") text+='test("more", { skip: true }, () => {});' ;;
    "typescript passes") text+='test("more", () => {});' ;;
  esac
  [[ $1 != python ]] || text+=$'\nclass MoreTest(unittest.TestCase):
    def test_more(self):
        self.assertEqual(slugs.slugify("a"), "a")'
  add_to_the_tests "$file" "$text"

  run_loop
  expect_code 1
  [[ ${out##*$'\n'} == "ralph: FAILED T01 2-test: red is not valid: "*"$3"* ]] ||
    fail "red is not valid because of: $3"
  expect_stages "T01 test"
}

test_go_rejects_a_test_that_does_not_load() { rejects_another_test go "does not load" error; }
test_go_rejects_a_skipped_test() { rejects_another_test go skipped TestMore; }
test_go_rejects_a_test_that_passes() { rejects_another_test go passes TestMore; }
test_python_rejects_a_test_that_does_not_load() {
  rejects_another_test python "does not load" test_more
}
test_python_rejects_a_skipped_test() { rejects_another_test python skipped test_more; }
test_python_rejects_a_test_that_passes() { rejects_another_test python passes test_more; }
test_typescript_rejects_a_test_that_does_not_load() {
  rejects_another_test typescript "does not load" test/more.test.ts
}
test_typescript_rejects_a_skipped_test() {
  rejects_another_test typescript skipped "test/more.test.ts more"
}
test_typescript_rejects_a_test_that_passes() {
  rejects_another_test typescript passes "test/more.test.ts more"
}

# Replace the prepared test patch so no other new failure can supply red.
only_test_patch() {
  git add -- "$@"
  git diff --cached >"$T/patches/T01-test.patch"
  git restore --staged --worktree -- "$@"
}

# A single new test. Look at the row as well as the verdict, since a malformed
# report or an unrelated check failure can stop the loop for a different reason.
expect_execution_error() { # <ID>
  run_loop
  expect_code 1
  expect_no_out "== T01 3-build"
  expect_out "ralph: FAILED T01 2-test: red is not valid:"
  expect_stages "T01 test"
  expect_out "error, the test could not run: $1"
  grep -Fxq $'error\t'"$1" ".git/production-line-red/${feature##*/}-T01" || fail "error for $1"
}

python_failure() { # <setup / subtest / body / teardown>
  local id=tests.test_more.More.test_more
  stack python
  export BODY=$T/body
  "$root/scripts/test-report.sh" >"$T/before"
  cat >tests/test_more.py <<PY
import os
from pathlib import Path
import unittest


class More(unittest.TestCase):
    def setUp(self):
        if "$1" in ("setup", "subtest"):
            self.addCleanup(self.fail, "cleanup")
            self.addCleanup(self.skipTest, "skip first")
            if "$1" == "subtest":
                with self.subTest("setup"):
                    self.fail("setup")
            else:
                self.fail("setup")

    def test_more(self):
        Path(os.environ["BODY"]).touch()
        if "$1" == "body":
            self.fail("body")

    def tearDown(self):
        if "$1" == "teardown":
            self.fail("teardown")
PY
  if [[ $1 == setup || $1 == subtest ]]; then
    only_test_patch tests/test_more.py
    expect_execution_error "$id"
    [[ ! -e $BODY ]] || fail "the body never ran"
  else
    "$root/scripts/test-report.sh" >"$T/after"
    [[ -e $BODY ]] || fail "the body ran"
    grep -Fxq $'failed\t'"$id" "$T/after" || fail "failed for $id"
    "$root/scripts/red.sh" "$T/before" "$T/after"
  fi
}

test_python_cleanup_skip_after_setup_error() { python_failure setup; }
test_python_cleanup_skip_after_setup_subtest_error() { python_failure subtest; }
test_python_body_failure_qualifies_alone() { python_failure body; }
test_python_teardown_failure_qualifies_alone() { python_failure teardown; }

test_typescript_timeout_after_start_is_an_error() {
  stack typescript
  export BODY=$T/body
  cat >test/more.test.ts <<'TS'
import { writeFileSync } from 'node:fs';
import { test } from 'node:test';
import { setTimeout } from 'node:timers/promises';

test('slow', { timeout: 30 }, async ({ signal }) => {
  writeFileSync(process.env.BODY!, 'ran');
  await setTimeout(5000, undefined, { signal });
});
TS
  only_test_patch test/more.test.ts
  expect_execution_error "test/more.test.ts slow"
  [[ -e $BODY ]] || fail "the test started"
}

# The runner starts a test before its setUp, but the test itself does not run if that raises.
# Exceptions in the test or in tearDown are failures.
test_python_reports_a_failed_setup_as_an_error() {
  local case evidence
  stack python
  add_to_the_tests tests/test_more.py 'import unittest


class MissingFileTest(unittest.TestCase):
    def setUp(self):
        open("no such file")

    def test_more(self):
        pass


class AssertingSetupTest(MissingFileTest):
    def setUp(self):
        self.fail("in setUp")


class FailingCleanupTest(MissingFileTest):
    def setUp(self):
        self.addCleanup(self.fail, "in a cleanup")
        super().setUp()


class FailingTest(unittest.TestCase):
    def test_more(self):
        open("no such file")


class FailingTearDownTest(unittest.TestCase):
    def tearDown(self):
        open("no such file")

    def test_more(self):
        pass'
  run_loop
  expect_code 1
  [[ ${out##*$'\n'} == "ralph: FAILED T01 2-test: red is not valid: "* ]] || fail "red is not valid"
  for case in MissingFileTest AssertingSetupTest FailingCleanupTest; do
    expect_out "error, the test could not run: tests.test_more.$case.test_more"
  done
  evidence=".git/production-line-red/${feature##*/}-T01"
  for case in FailingTest FailingTearDownTest; do
    grep -qx $'failed\t'"tests.test_more.$case.test_more" "$evidence" || fail "$case is failed"
  done
  expect_stages "T01 test"
}

test_python_reports_a_failed_sub_test_of_a_setup_as_an_error() {
  local case evidence
  stack python
  add_to_the_tests tests/test_more.py 'import unittest


class AssertingSetupTest(unittest.TestCase):
    def setUp(self):
        with self.subTest("a"):
            self.fail("in setUp")

    def test_more(self):
        pass


class RaisingSetupTest(AssertingSetupTest):
    def setUp(self):
        with self.subTest("a"):
            open("no such file")


class FailingCleanupTest(AssertingSetupTest):
    def clean(self):
        with self.subTest("b"):
            self.fail("in a cleanup")

    def setUp(self):
        self.addCleanup(self.fail, "in a cleanup")
        self.addCleanup(self.clean)
        super().setUp()


class SubTestInTest(unittest.TestCase):
    def test_more(self):
        with self.subTest("a"):
            self.fail("in the test")


class SubTestInTearDownTest(unittest.TestCase):
    def tearDown(self):
        with self.subTest("a"):
            self.fail("in tearDown")

    def test_more(self):
        pass


class SubTestInCleanupTest(unittest.TestCase):
    def clean(self):
        with self.subTest("a"):
            self.fail("in a cleanup")

    def setUp(self):
        self.addCleanup(self.clean)

    def test_more(self):
        pass'
  run_loop
  expect_code 1
  [[ ${out##*$'\n'} == "ralph: FAILED T01 2-test: red is not valid: "* ]] || fail "red is not valid"
  for case in AssertingSetupTest RaisingSetupTest FailingCleanupTest; do
    expect_out "error, the test could not run: tests.test_more.$case.test_more"
  done
  evidence=".git/production-line-red/${feature##*/}-T01"
  for case in SubTestInTest SubTestInTearDownTest SubTestInCleanupTest; do
    grep -qx $'failed\t'"tests.test_more.$case.test_more" "$evidence" || fail "$case is failed"
  done
  expect_stages "T01 test"
}

# Adds a file of tests to those of T01, and expects the loop to reject red.
rejects_typescript_tests() { # <the text of test/more.test.ts>
  stack typescript
  add_to_the_tests test/more.test.ts \
    "import { after, before, describe, it } from 'node:test';
$1"
  run_loop
  expect_code 1
  [[ ${out##*$'\n'} == "ralph: FAILED T01 2-test: red is not valid: "* ]] || fail "red is not valid"
  expect_stages "T01 test"
}

test_typescript_reports_each_test_of_a_suite() {
  rejects_typescript_tests "describe('suite', () => {
  it('passes', () => {});
  it.skip('is skipped', () => {});
  it('fails', () => { throw new Error('no'); });
});"
  expect_out "a new test did not fail, it is passed: test/more.test.ts::[\"suite\",\"passes\"]"
  expect_out "a new test did not fail, it is skipped: test/more.test.ts::[\"suite\",\"is skipped\"]"
  grep -qxF $'failed\ttest/more.test.ts::["suite","fails"]' \
    ".git/production-line-red/${feature##*/}-T01" || fail "the failed test"
}

test_typescript_names_the_suites_around_a_test() {
  rejects_typescript_tests "describe('first', () => {
  it('same', () => {});
});
describe('second', () => {
  describe('inner', () => {
    it('same', () => {});
  });
  it('same', () => {});
});"
  expect_out "it is passed: test/more.test.ts::[\"first\",\"same\"]"
  expect_out "it is passed: test/more.test.ts::[\"second\",\"inner\",\"same\"]"
  expect_out "it is passed: test/more.test.ts::[\"second\",\"same\"]"
}

test_typescript_reports_a_failed_suite_hook_as_an_error() {
  rejects_typescript_tests "describe('setup', () => {
  before(() => { throw new Error('no'); });
  it('never runs', () => {});
});
describe('cleanup', () => {
  after(() => { throw new Error('no'); });
  it('passes', () => {});
});"
  expect_out "error, the test could not run: test/more.test.ts::[\"setup\",\"never runs\"]"
  expect_out "error, the test could not run: test/more.test.ts cleanup"
}

test_typescript_reports_a_skipped_suite() {
  rejects_typescript_tests "describe.skip('later', () => {
  it('waits', () => {});
});"
  expect_out "a new test did not fail, it is skipped: test/more.test.ts later"
}

test_typescript_gives_each_combination_of_names_its_own_id() {
  rejects_typescript_tests "describe('a b', () => { it('c', () => {}); });
describe('a', () => { it('b c', () => {}); });
it('a b c', () => {});"
  expect_out 'it is passed: test/more.test.ts::["a b","c"]'
  expect_out 'it is passed: test/more.test.ts::["a","b c"]'
  expect_out 'it is passed: test/more.test.ts a b c'
  expect_no_out "an ID that is there twice"
}

# A test outside a suite is replaced by one in a suite with the same words.
test_typescript_misses_a_test_that_moved_into_a_suite() {
  local import="import { describe, it } from 'node:test';"
  stack typescript
  printf '%s\n' "$import" "it('a b c', () => {});" >test/old.test.ts
  git add test/old.test.ts
  git commit -qm "test: an earlier test"
  add_to_the_tests test/old.test.ts "$import
describe('a', () => { it('b c', () => {}); });"
  run_loop
  expect_code 1
  expect_out "an earlier test is gone: test/old.test.ts a b c"
  [[ $(stages) == ",${feature##*/}/T01 test" ]] || fail "no build after the test commit"
}

test_typescript_reports_tests_of_a_helper_file_in_the_test_file() {
  stack typescript
  add_to_the_tests test/util.ts "import { it } from 'node:test';
export function inSuite() { it('inner', () => {}); }
export function outside() { it('from a helper', () => {}); }"
  add_to_the_tests test/more.test.ts "import { describe } from 'node:test';
import { inSuite, outside } from './util.ts';
describe('outer', inSuite);
outside();"
  run_loop
  expect_code 1
  expect_out 'it is passed: test/more.test.ts::["outer","inner"]'
  expect_out 'it is passed: test/more.test.ts from a helper'
  expect_stages "T01 test"
}

test_typescript_reports_a_failed_before_each_as_an_error() {
  stack typescript
  add_to_the_tests test/more.test.ts "import { afterEach, beforeEach, describe, it } from 'node:test';
const broken = () => { throw new Error('no'); };
describe('before', () => { beforeEach(broken); it('never runs', () => {}); });
describe('after', () => { afterEach(broken); it('runs', () => {}); });"
  run_loop
  expect_code 1
  expect_out 'error, the test could not run: test/more.test.ts::["before","never runs"]'
  grep -qxF $'failed\ttest/more.test.ts::["after","runs"]' \
    ".git/production-line-red/${feature##*/}-T01" || fail "a test that ran is failed"
  expect_stages "T01 test"
}

# Check every row of both reports. The runner also emits events for files and suites.
expect_leaf_rows() {
  local which evidence=".git/production-line-red/${feature##*/}-T01"
  {
    printf 'passed\ttest/duration.test.ts parse adds hours, minutes and seconds\n'
    printf '%s\n' "$@"
  } | sort >"$T/expected"
  for which in first second; do
    awk -v which="$which" '
      $0 == "Report with the tests, " which " run:" { inside = 1; next }
      inside && $0 == "complete" { exit }
      inside && NF { print }
    ' "$evidence" | sort >"$T/actual"
    diff -u "$T/expected" "$T/actual" || fail "the leaves of the $which run"
  done
}

test_typescript_keeps_children_named_after_their_file() {
  local file rows=()
  stack typescript
  cat >test/util.ts <<'TS'
import { it } from 'node:test';

export function register(file: string) {
  it(file, () => {});
  it('bad', () => { throw new Error('bad'); });
}
TS
  for file in test/one.test.ts test/two.test.ts; do
    cat >"$file" <<TS
import { describe } from 'node:test';
import { register } from './util.ts';
describe('outer', () => register('$file'));
TS
    rows+=($'passed\t'"$file::[\"outer\",\"$file\"]" $'failed\t'"$file::[\"outer\",\"bad\"]")
  done
  only_test_patch test/util.ts test/one.test.ts test/two.test.ts
  run_loop
  expect_leaf_rows "${rows[@]}"
  expect_code 1
  expect_no_out "== T01 3-build"
  for file in test/one.test.ts test/two.test.ts; do
    expect_out "a new test did not fail, it is passed: $file::[\"outer\",\"$file\"]"
  done
}

test_typescript_helper_hook_failures_follow_the_body() {
  stack typescript
  export BODY=$T/body
  cat >test/util.ts <<'TS'
import { it } from 'node:test';
import { appendFileSync } from 'node:fs';

export function register(name: string) {
  it('child', () => appendFileSync(process.env.BODY!, name + '\n'));
}
TS
  cat >test/more.test.ts <<'TS'
import { afterEach, beforeEach, describe } from 'node:test';
import { register } from './util.ts';
const broken = () => { throw new Error('broken'); };
describe('before', () => { beforeEach(broken); register('before'); });
describe('after', () => { afterEach(broken); register('after'); });
TS
  only_test_patch test/util.ts test/more.test.ts
  expect_execution_error 'test/more.test.ts::["before","child"]'
  expect_leaf_rows $'error\ttest/more.test.ts::["before","child"]' \
    $'failed\ttest/more.test.ts::["after","child"]'
  grep -qx after "$BODY" || fail "afterEach followed the body"
  ! grep -qx before "$BODY" || fail "beforeEach prevented the body"
}

test_typescript_distinguishes_a_file_from_a_test_with_its_name() {
  stack typescript
  cat >test/more.test.ts <<'TS'
import { it } from 'node:test';
it('test/more.test.ts', () => {});
TS
  echo 'export {};' >test/empty.test.ts
  "$root/scripts/test-report.sh" >"$T/report"
  grep -Fxq $'passed\ttest/more.test.ts test/more.test.ts' "$T/report" || fail "the test ran"
  ! grep -Fq 'test/empty.test.ts' "$T/report" || fail "no test for the empty file"
}

test_typescript_failing_child_qualifies_alone() {
  stack typescript
  "$root/scripts/test-report.sh" >"$T/before"
  cat >test/more.test.ts <<'TS'
import { describe, it } from 'node:test';
describe('outer', () => {
  it('test/more.test.ts', () => { throw new Error('bad'); });
});
TS
  "$root/scripts/test-report.sh" >"$T/after"
  grep -Fxq $'failed\ttest/more.test.ts::["outer","test/more.test.ts"]' "$T/after" ||
    fail "the failing child"
  "$root/scripts/red.sh" "$T/before" "$T/after"
}

# These two distinct passing tests used to produce the same ID. A duplicate is
# visible in a single report, but a replacement can only be seen across reports.
typescript_file_boundary() { # <both / replace / keep>
  local first=test/more.test.ts second='test/more.test.ts second.test.ts'
  local top='test/more.test.ts second.test.ts::["a","b"]'
  local nested='["test/more.test.ts second.test.ts","a","b"]'
  stack typescript
  cat >"$first" <<'TS'
import { it } from 'node:test';
it('second.test.ts::["a","b"]', () => {});
TS
  git add "$first"
  git commit -qm "test: a passing top-level test"
  "$root/scripts/test-report.sh" >"$T/before"
  grep -Fxq $'passed\t'"$top" "$T/before" || fail "the original top-level ID"

  if [[ $1 == keep ]]; then
    echo "it('bad', () => { throw new Error('bad'); });" >>"$first"
    "$root/scripts/test-report.sh" >"$T/after"
    "$root/scripts/red.sh" "$T/before" "$T/after"
    return
  fi
  cat >"$second" <<'TS'
import { describe, it } from 'node:test';
describe('a', () => { it('b', () => {}); });
TS
  if [[ $1 == both ]]; then
    "$root/scripts/test-report.sh" >"$T/both"
    grep -Fxq $'passed\t'"$top" "$T/both" || fail "the top-level test"
    grep -Fxq $'passed\t'"$nested" "$T/both" || fail "the nested test"
    return
  fi
  cat >"$first" <<'TS'
import { it } from 'node:test';
it('bad', () => { throw new Error('bad'); });
TS
  only_test_patch "$first" "$second"
  run_loop
  expect_code 1
  expect_no_out "== T01 3-build"
  expect_out "an earlier test is gone: $top"
  expect_out "a new test did not fail, it is passed: $nested"
  expect_leaf_rows $'failed\t'"$first bad" $'passed\t'"$nested"
}

test_typescript_file_boundary_in_one_report() { typescript_file_boundary both; }
test_typescript_file_boundary_after_replacement() { typescript_file_boundary replace; }
test_typescript_file_boundary_without_replacement() { typescript_file_boundary keep; }

test_typescript_reports_a_skipped_suite_in_a_suite() {
  rejects_typescript_tests "describe('outer', () => {
  describe.skip('later', () => { it('waits', () => {}); });
  it('passes', () => {});
});"
  expect_out 'it is skipped: test/more.test.ts::["outer","later"]'
}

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
