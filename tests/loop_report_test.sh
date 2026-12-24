#!/usr/bin/env bash
# What the loop prints. How the last line looks after a failure is part of every test that
# uses expect_failed or expect_refused.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# The short IDs of the last commits, the oldest first.
commits() { # <how many> [<how many to skip>]
  git log -"$1" --skip="${2:-0}" --format=%h | tac | paste -sd' '
}

# One result, in the last line, after exactly these finished tasks.
expect_report() { # <result> <finished task>…
  expect_last_line "$1"
  [[ $(grep -cE '^ralph: (DONE|LIMIT|FAILED)' <<<"$out") == 1 ]] || fail "one result"
  shift
  diff <(printf 'ralph: finished %s\n' "$@") <(tail -n $(($# + 1)) <<<"$out" | head -n $#) ||
    fail "these tasks before the last line"
  [[ $(grep -c '^ralph: finished' <<<"$out") == "$#" ]] || fail "$# finished tasks"
}

test_names_each_session() {
  project
  tasks T01 FIX-001
  save
  ralph "$feature"
  expect_done
  grep '^== ' <<<"$out" |
    diff <(printf '== %s\n' "T01 2-test" "T01 3-build" "FIX-001 6-fix-execution") - ||
    fail "a line for each session"
}

test_reports_the_finished_tasks() {
  project
  tasks T01 FIX-001 FIX-002 "Regression test: none — only the text of a message changes"
  save
  on fix '[[ $id == FIX-001 ]] && { write_test; commit test; implement; } ||
    echo fixed >src/fixed; tick; commit fix'
  ralph "$feature"
  expect_done
  expect_report "ralph: DONE: no open tasks" \
    "T01: $(commits 2 3)" "FIX-001: $(commits 2 1)" "FIX-002: $(commits 1)"
}

test_reports_nothing_to_do() {
  project
  tasks x:T01
  save
  ralph "$feature"
  expect_done
  expect_no_out "ralph: finished"
  expect_sessions ""
}

test_reports_the_limit() {
  project
  tasks T01 T02 FIX-001
  save
  ralph "$feature" 2
  expect_code 0
  expect_report "ralph: LIMIT: 2 tasks finished, next is FIX-001" \
    "T01: $(commits 2 2)" "T02: $(commits 2)"
}

test_reports_done_if_the_limit_was_enough() {
  project
  ralph "$feature" 1
  expect_done
}

test_reports_what_was_finished_before_a_failure() {
  project
  tasks T01 T02
  save
  on build 'implement; [[ $id == T02 ]] || tick; commit build'
  ralph "$feature"
  expect_failed "T02 3-build" "not marked as completed"
  expect_report "ralph: FAILED T02 3-build: " "T01: $(commits 2 2)"
}

test_names_the_task_that_cannot_start() {
  project
  tasks T01 FIX-001
  review R-001 PENDING
  save
  ralph "$feature"
  expect_code 1
  expect_last_line "ralph: FAILED "
  [[ $(last_line) == *"R-001 is not APPROVED" ]] || fail "the reason in the last line"
}

# The report can go to a file or to another program.
test_reports_on_stdout() {
  project
  on build 'true'
  out=$("$root/scripts/ralph.sh" --agent "$STUB/agent" "$feature" 2>"$T/errors") || true
  [[ ${out##*$'\n'} == "ralph: FAILED T01 3-build: nothing was committed" ]] ||
    fail "the failure on stdout, not: ${out##*$'\n'}"
  ! grep -q '^ralph:' "$T/errors" || fail "nothing of it on stderr"

  out=$("$root/scripts/ralph.sh" --agent "$STUB/agent" "$home/features/none" 2>/dev/null) || true
  [[ -z $out ]] || fail "a usage error only on stderr"
}

test_a_missing_project_file_is_a_result_too() {
  project
  git rm -q "$home/PROJECT.md"
  git commit -qm "no PROJECT.md"
  out=$("$root/scripts/ralph.sh" --agent "$STUB/agent" "$feature" 2>/dev/null) || true
  [[ ${out##*$'\n'} == "ralph: FAILED before the first session: no PROJECT.md"* ]] ||
    fail "the failure on stdout"
}

run_tests
