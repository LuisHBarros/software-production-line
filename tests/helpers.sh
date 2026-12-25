# shellcheck shell=bash
# shellcheck disable=SC2016 # code for the stubs, expanded there
# Sourced by every tests/*_test.sh, which defines functions called test_* and ends with
# run_tests. Each one runs in its own subshell and in its own temporary directory, $T.

# shellcheck disable=SC2034 # the test files use it
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# Where tests/report.sh wants the results of this file, if it runs the tests.
results_dir=${PL_TEST_RESULTS:-}
# The tests may run inside a session of the loop, which sets some of these.
unset "${!GIT_@}" "${!PL_@}" "${!PRODUCTION_LINE_@}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
timeout=$(command -v timeout)

run_tests() {
  local name=${0##*/} tests t work result failed=0
  mapfile -t tests < <(declare -F | sed -n 's/^declare -f \(test_.*\)/\1/p')
  ((${#tests[@]})) || { echo "$name: there are no tests"; return 1; }
  work=$(mktemp -d)
  # shellcheck disable=SC2064 # $work is local
  trap "rm -rf '$work'" EXIT
  # No test can start a real session, whatever the loop does.
  mkdir "$work/bin"
  printf '#!/bin/sh\necho "the tests have no real $0" >&2\nexit 99\n' >"$work/bin/claude"
  chmod +x "$work/bin/claude"
  cp "$work/bin/claude" "$work/bin/codex"
  PATH=$work/bin:$PATH
  for t in "${tests[@]}"; do
    while (($(jobs -rp | wc -l) >= 6)); do wait -n; done
    mkdir "$work/$t"
    {
      set +e
      (
        set -euo pipefail
        T=$work/$t
        cd "$T"
        "$t"
      ) >"$work/$t.log" 2>&1
      echo $? >"$work/$t.code"
    } &
  done
  wait
  for t in "${tests[@]}"; do
    case $(<"$work/$t.code") in
      0)
        printf 'passed\t%s %s\n' "$name" "$t" >>"$work/results"
        continue ;;
      # The test could not run a command: it was not executable, or not found.
      126 | 127) result=error ;;
      *) result=failed ;;
    esac
    printf '%s\t%s %s\n' "$result" "$name" "$t" >>"$work/results"
    failed=$((failed + 1))
    echo "--- FAIL $name $t"
    sed 's/^/    /' "$work/$t.log"
  done
  # All results at once, so that a file that stops earlier has none.
  [[ -z $results_dir ]] || mv "$work/results" "$results_dir/$name"
  echo "$name: $((${#tests[@]} - failed)) of ${#tests[@]} passed"
  ((failed == 0))
}

# A project with an approved plan, on the branch feature/x. Its check passes if every
# tests/<id> has the same content in src/<id>, so a test can fail and pass without any
# language. $home has PROJECT.md, $feature is the directory of the feature, called f.
project() { # [home] [directory with the features]
  home=${1:-.production-line}
  export feature=${2:-$home/features}/f
  git init -q -b main "$T/project"
  cd "$T/project"
  git config user.name test
  git config user.email test@example.com
  git config commit.gpgsign false
  mkdir -p src tests "$feature"
  touch src/.keep tests/.keep
  echo one >gates.conf
  cat >"$home/check.sh" <<'SH'
#!/usr/bin/env bash
. "$STUB/functions"
. "$STUB/check"
for t in tests/*; do
  [[ -f $t ]] || continue
  cmp -s "$t" "src/${t##*/}" || { event "check fails"; echo "check: $t fails"; exit 1; }
done
event "check passes"
SH
  # The same tests for the report, and one that always passes: a report needs a test.
  cat >"$home/test-report.sh" <<'SH'
#!/usr/bin/env bash
. "$STUB/functions"
. "$STUB/report"
{
  printf 'passed\talways passes\n'
  for t in tests/*; do
    [[ -f $t ]] || continue
    if cmp -s "$t" "src/${t##*/}"; then result=passed; else result=failed; fi
    printf '%s\t%s\n' "$result" "$t"
  done
  echo complete
} >"$PL_TEST_REPORT"
SH
  chmod +x "$home/check.sh" "$home/test-report.sh"
  project_md "$home" "Check: $home/check.sh" "Test report: $home/test-report.sh" \
    "Gate paths: gates.conf, gates/" \
    "Allowed commands: make, go test" "Sources: $home/check.sh" "Features: ${feature%/f}"
  printf '%s\n' "# Plan" "" "- Status: APPROVED" "" "## Acceptance Criteria" "" \
    "- AC-01: It works." >"$feature/PLAN.md"
  review R-001 APPROVED
  tasks T01
  stubs
  save
  git switch -qc feature/x
  save
}

# set_to "Key: value"…: changes or adds settings in PROJECT.md.
set_to() {
  local change key
  for change in "$@"; do
    key="- ${change%%:*}:"
    grep -q "^$key" "$home/PROJECT.md" || sed -i "/^- Learnings:/a $key" "$home/PROJECT.md"
    sed -i "s|^$key.*|- $change|" "$home/PROJECT.md"
  done
}

# review <finding> <decision>…
review() {
  printf '# Review — f\n\n## Findings\n' >"$feature/REVIEW.md"
  while (($#)); do
    printf '\n### %s — Problem of %s\n\n- Severity: P1\n- Decision: %s\n' "$1" "$1" "$2"
    shift 2
  done >>"$feature/REVIEW.md"
}

# tasks T01 "Depends on: T02" x:T02 FIX-001: writes TASKS.md. x: is a completed task. The
# fields of a task follow it. Those that it needs and does not have get a default.
tasks() {
  local arg id='' fields=''
  echo "# Tasks — f" >"$feature/TASKS.md"
  for arg in "$@" end; do
    case $arg in
      T[0-9]* | FIX-* | x:* | end)
        [[ -z $id ]] || task "$id" "$fields" >>"$feature/TASKS.md"
        id=$arg fields='' ;;
      *) fields+="  $arg"$'\n' ;;
    esac
  done
}

task() { # <id> <fields>
  local id=${1#x:} box=' ' defaults field
  [[ $1 != x:* ]] || box=x
  defaults=("Requirements: AC-01" "Depends on: none" "Risk: Low")
  [[ $id == T* ]] || defaults=("Finding: R-001" "Severity: P1" "Risk: Low"
    "Regression test: it fails before the fix")
  printf '\n- [%s] %s — Title of %s\n\n%s' "$box" "$id" "$id" "$2"
  for field in "${defaults[@]}"; do
    [[ $2 == *"${field%%:*}:"* ]] || echo "  $field"
  done
}

# Commits what the test prepared, and says in PROJECT.md that it describes this commit.
save() {
  git add -A
  git commit -q --allow-empty -m "setup"
  set_to "Discovered at: $(git rev-parse HEAD)"
  git commit -qam "setup: PROJECT.md"
}

# The adapter $STUB/agent. on <stage> <code> replaces what the agent does in the stage test,
# build or fix. on check <code> runs before the check of the project, and on report <code> before
# its test report. The code can use $id and the functions below.
stubs() {
  export STUB=$T/stub
  mkdir "$STUB"
  touch "$STUB/sessions" "$STUB/events"
  on test 'write_test; commit test'
  on build 'implement; tick; commit build'
  on fix 'fails || { write_test; commit test; }; implement; tick; commit fix'
  on check ''
  on report ''
  cat >"$STUB/functions" <<'SH'
event() { echo "$1" >>"$STUB/events"; }
# True in the check with this number, counted over all runs of the loop.
check_number() { (($(grep -c '^check' "$STUB/events") + 1 == $1)); }
fails() { [[ -f tests/$id ]] && ! cmp -s "tests/$id" "src/$id"; }
# The content is new each time, so that a repeated task has something to commit.
write_test() { echo "$id $(wc -l <"$STUB/sessions")" >"tests/$id"; }
# A change to the tests that no check notices.
useless_test() { echo "$id" >>tests/.keep; }
implement() { cp "tests/$id" "src/$id"; }
tick() { sed -i "s/^- \[ \] ${1:-$id} /- [x] ${1:-$id} /" "$feature/TASKS.md"; }
# Commits every tracked file, and new files only in src/ and tests/.
commit() {
  git add -u
  git add src tests
  git commit -qm "$1: $id" -m "Production-Line: f/$id $1"
}
kill_loop() { kill -9 "$(<"$STUB/pid")"; exit 1; }
SH
  cat >"$STUB/agent" <<'SH'
#!/usr/bin/env bash
id=$PL_TASK
case $PL_STAGE in
  2-test) stage=test ;;
  3-build) stage=build ;;
  6-fix-execution) stage=fix ;;
  *) echo "stub: unknown stage $PL_STAGE" >&2; exit 9 ;;
esac
cat >"$STUB/prompt-$stage"
printf '%s\n' "$@" >"$STUB/arguments"
. "$STUB/functions"
echo "$id $stage" >>"$STUB/sessions"
event "$id $stage"
. "$STUB/$stage"
SH
  chmod +x "$STUB/agent"
}

# An empty repository, for the tests that need no loop. Goes to its root.
repository() {
  git init -q -b main "$T/repo"
  cd "$T/repo"
}

# project_md <directory> ["Key: value"…]: a complete PROJECT.md, with these settings changed.
project_md() {
  local file=$1/PROJECT.md change
  mkdir -p "$1"
  cat >"$file" <<MD
# Project

- Status: APPROVED
- Discovered at: 0123456789abcdef0123456789abcdef01234567

## Settings

- Check: ./check.sh
- Base branch: main
- Test paths: tests/
- Gate paths: check.sh
- Allowed commands: bash
- Sources: check.sh
- Features: $1/features
- Learnings: $1/LEARNINGS.md
- Test report: ./report.sh

## Tests

- Conventions: one file for each function (check.sh:1)
MD
  for change in "${@:2}"; do
    change=$change awk '
      BEGIN { new = ENVIRON["change"]; key = "- " substr(new, 1, index(new, ":")) }
      index($0, key) == 1 { $0 = "- " new } { print }' "$file" >"$file.new"
    mv "$file.new" "$file"
  done
}

on() { printf '%s\n' "$2" >"$STUB/$1"; }

# Runs the loop with the stub. Afterwards $code is its exit code and $out all that it printed.
ralph() { loop --agent "$STUB/agent" "$@"; }

# The same, but without an agent. Nothing waits for processes that the loop leaves behind,
# and a loop that hangs ends with the exit code 124.
loop() {
  code=0
  # shellcheck disable=SC2016 # expanded by the inner shell, which becomes the loop
  "$timeout" -k 1 20 bash -c 'echo $$ >"$STUB/pid"; exec "$@"' loop \
    "$root/scripts/ralph.sh" "$@" </dev/null >"$STUB/out" 2>&1 || code=$?
  out=$(<"$STUB/out")
  echo "$out"
}

# The same for any other command.
run() {
  code=0
  out=$("$@" 2>&1) || code=$?
  echo "$out"
}

fail() { echo "expected: $*"; exit 1; }
expect_code() { [[ $code == "$1" ]] || fail "exit code $1, not $code"; }
expect_out() { [[ $out == *"$1"* ]] || fail "the output has: $1"; }
expect_no_out() { [[ $out != *"$1"* ]] || fail "the output does not have: $1"; }
expect_sessions() {
  [[ $(paste -sd, "$STUB/sessions") == "$1" ]] ||
    fail "sessions '$1', not '$(paste -sd, "$STUB/sessions")'"
}
last_line() { tail -n 1 "$STUB/out"; }
expect_last_line() { # <start of the line>
  [[ $(last_line) == "$1"* ]] || fail "a last line that starts with: $1"
}
expect_done() {
  expect_code 0
  [[ $(last_line) == "ralph: DONE: no open tasks" ]] || fail "DONE in the last line"
}
# expect_failed "<task> <stage>" "<reason>"
expect_failed() {
  expect_code 1
  expect_last_line "ralph: FAILED $1: "
  [[ $(last_line) == *"$2"* ]] || fail "the reason in the last line: $2"
}
# The loop started no session.
expect_refused() { # <reason>
  expect_failed "before the first session" "$1"
  expect_sessions ""
}
