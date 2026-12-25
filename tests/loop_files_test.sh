#!/usr/bin/env bash
# The files of the loop in scripts/loop/: how they load, and some of their functions alone.
# shellcheck disable=SC2016 # code for the stubs and the inner shells, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Without this a test of a missing file could end like one that cannot run.
need() { # <file of the loop>…
  local file
  for file in "$@"; do
    [[ -f $root/scripts/loop/$file ]] || fail "the file scripts/loop/$file"
  done
}

# Runs code in a new shell that has loaded only this file and those below it.
with() { # <file of the loop> <code> [<argument>…]
  need "$1"
  run bash -c 'set -euo pipefail
    shopt -s inherit_errexit
    . "$1"
    code=$2
    shift 2
    eval "$code"' - "$root/scripts/loop/$1" "${@:2}"
}

# A copy of the framework that a test can change. The loop then runs from there.
copy_framework() {
  local copy="$T/frame & work"
  mkdir "$copy"
  cp -R "$root"/{adapters,prompts,scripts,skills,production-line.md} "$copy"
  root=$copy
}

test_each_file_loads_alone() {
  local file bash
  need end.sh process.sh
  bash=$(command -v bash)
  mkdir "$T/empty"
  cd "$T/empty"
  for file in "$root"/scripts/loop/*.sh; do
    run env PATH=/nonexistent "$bash" -c 'set -euo pipefail
      before=$PWD$-$(trap)
      . "$1"
      [[ $PWD$-$(trap) == "$before" ]]' - "$file"
    expect_code 0
    [[ -z $out ]] || fail "no output from ${file##*/}"
    [[ -z $(ls -A) ]] || fail "no new file from ${file##*/}"
  done
}

test_a_missing_file_stops_the_loop() {
  local file
  need end.sh process.sh
  project
  copy_framework
  for file in "$root"/scripts/loop/*.sh; do
    mv "$file" "$T/away"
    ralph "$feature"
    [[ $code != 0 ]] || fail "an error without ${file##*/}"
    expect_out "loop/${file##*/}"
    expect_sessions ""
    mv "$T/away" "$file"
  done
  ralph "$feature"
  expect_done
}

test_a_session_can_delete_the_files() {
  need end.sh process.sh
  project
  tasks T01 FIX-001
  save
  copy_framework
  export framework=$root
  on test 'rm -r "$framework/scripts/loop"; write_test; commit test'
  ralph "$feature"
  expect_done
  expect_sessions "T01 test,T01 build,FIX-001 fix"
  [[ ! -e $root/scripts/loop ]] || fail "the session deleted scripts/loop"
}

test_each_function_is_defined_once() {
  local twice
  need end.sh process.sh
  twice=$(cat "$root/scripts/ralph.sh" "$root"/scripts/loop/*.sh |
    sed -nE 's/^[[:space:]]*(function )?([a-z_]+) ?\(\).*/\2/p' | sort | uniq -d)
  [[ -z $twice ]] || fail "one definition of: $twice"
}

test_each_file_and_variable_is_explained() {
  local file missing
  need end.sh process.sh
  for file in "$root"/scripts/loop/*.sh; do
    missing=$(awk '
      # The purpose is in the comment at the top, which also has a line for shellcheck.
      !top && /^# / && !/^# shellcheck / { purpose = 1 }
      !/^#/ { top = 1 }
      /^(declare (-[a-zA-Z]+ )?)?[a-z_]+=/ || /^declare / {
        if ($0 !~ / # ./ && (last !~ /^# / || last ~ /^# shellcheck /))
          print "a comment for: " $0
      }
      { last = $0 }
      END { if (!purpose) print "the purpose at the top" }' "$file")
    [[ -z $missing ]] || fail "in ${file##*/}, $missing"
  done
}

test_limited_gives_the_exit_code() {
  with process.sh 'limited 10s bash -c "exit 3"
    echo "status $status"
    ! took_too_long'
  expect_code 0
  expect_out "status 3"
}

test_limited_ends_a_command_that_takes_too_long() {
  with process.sh 'limited 0.2s sleep 10
    took_too_long
    [[ -z $child ]]'
  expect_code 0
}

run_tests
