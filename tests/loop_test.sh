#!/usr/bin/env bash
# The loop, with a stub agent in a throwaway repository.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

test_completes_open_tasks() {
  project
  tasks x:T01 T02 FIX-001
  save
  ralph "$feature"
  expect_done
  expect_sessions "T02 test,T02 build,FIX-001 fix"
}

test_stops_without_a_commit() {
  project
  on build 'true'
  ralph "$feature"
  expect_failed "T01 3-build" "nothing was committed"
}

test_stops_if_the_box_is_open() {
  project
  on build 'implement; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "not marked as completed"
}

test_stops_if_the_checks_fail() {
  project
  on build 'echo wrong >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "the checks fail"
}

test_stops_if_the_session_fails() {
  project
  tasks T01 T02
  save
  on build 'implement; tick; commit build; exit 3'
  ralph "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  expect_sessions "T01 test,T01 build"
}

test_stops_if_the_first_session_fails() {
  project
  on test 'write_test; commit test; exit 3'
  ralph "$feature"
  expect_failed "T01 2-test" "the session failed (exit 3)"
  expect_sessions "T01 test"
}

test_stops_after_max_tasks() {
  project
  tasks T01 T02
  save
  ralph "$feature" 1
  expect_code 0
  expect_no_out "no open tasks"
  expect_sessions "T01 test,T01 build"
}

test_accepts_a_trailing_slash() {
  project
  ralph "$feature/"
  expect_done
  expect_sessions "T01 test,T01 build"
}

# The path is relative to the root, wherever the loop starts.
test_runs_in_a_subdirectory() {
  project
  on test 'pwd -P >"$STUB/directory"; write_test; commit test'
  cd src
  ralph "$feature"
  expect_done
  [[ $(<"$STUB/directory") == "$(cd .. && pwd -P)" ]] || fail "sessions in the root"
}

test_works_with_features_in_docs() {
  project docs docs
  [[ $feature == docs/f ]]
  ralph docs/f
  expect_done
  expect_sessions "T01 test,T01 build"
}

test_uses_the_directory_of_the_environment() {
  project line
  PRODUCTION_LINE_DIR=$home ralph "$feature"
  expect_done
}

test_sends_the_task_on_stdin() {
  local stage prompt
  project
  tasks T01 FIX-001
  save
  ralph "$feature"
  expect_done
  for stage in test build fix; do
    prompt=$(<"$STUB/prompt-$stage")
    [[ $prompt == *"$feature"* ]] || fail "the feature directory in stage $stage"
    [[ $prompt != *'[FEATURE_DIR]'* && $prompt != *'[TASK_ID]'* ]] || fail "no placeholders"
  done
  grep -q T01 "$STUB/prompt-test" || fail "the task in stage 2"
  grep -q T01 "$STUB/prompt-build" || fail "the task in stage 3"
  grep -q FIX-001 "$STUB/prompt-fix" || fail "the task in stage 6"
}

test_names_the_allowed_commands() {
  project
  on test 'printf "%s\n" "$PL_ALLOWED_COMMANDS" >"$STUB/allowed"; write_test; commit test'
  ralph "$feature"
  expect_done
  sort "$STUB/allowed" | sed '/^$/d' >"$T/allowed"
  printf '%s\n' make "go test" "$root/scripts/check.sh" "$root/scripts/test-report.sh" | sort |
    diff - "$T/allowed" || fail "one command per line"
}

expect_arguments() {
  printf '%s\n' "$@" | diff - "$STUB/arguments" || fail "the arguments after --"
}

# The file for the events of a session is for the adapter, and not for what else the loop starts.
test_passes_on_the_file_for_the_events_of_a_session() {
  local seen='echo "${PL_SESSION_FILE-none}" >>"$STUB/seen"'
  project
  tasks T01 T02
  save
  on test "$seen; write_test; commit test"
  on build "$seen; implement; tick; commit build"
  on check '[[ -z ${PL_SESSION_FILE+set} ]] || echo check >>"$STUB/seen"'
  on report '[[ -z ${PL_SESSION_FILE+set} ]] || echo report >>"$STUB/seen"'
  PL_SESSION_FILE="$T/a file" ralph "$feature" 1
  expect_code 0
  ralph "$feature"
  expect_done
  printf '%s\n' "$T/a file" "$T/a file" none none | diff - "$STUB/seen" || fail "the file for the first two sessions"
}

# The loop goes to the root of the project, and the path is from where it started.
test_the_file_for_the_events_of_a_session_can_have_a_relative_path() {
  project
  on test 'echo "$PL_SESSION_FILE" >"$STUB/seen"; write_test; commit test'
  cd src
  PL_SESSION_FILE=../../events ralph "$feature"
  expect_done
  [[ $(<"$STUB/seen") == "$PWD/../../events" ]] || fail "the whole path, not $(<"$STUB/seen")"
}

test_passes_on_arguments() {
  project
  ralph "$feature" -- --model big --note "two words" --agent x
  expect_done
  expect_arguments --model big --note "two words" --agent x
}

test_passes_on_arguments_after_max_tasks() {
  project
  tasks T01 T02
  save
  ralph "$feature" 1 -- 5 --model big
  expect_code 0
  expect_sessions "T01 test,T01 build"
  expect_arguments 5 --model big
}

test_passes_on_no_arguments() {
  project
  on test 'echo $# >"$STUB/count"; write_test; commit test'
  ralph "$feature"
  expect_done
  [[ $(<"$STUB/count") == 0 ]] || fail "no arguments"
}

test_takes_the_agent_from_the_environment() {
  project
  PRODUCTION_LINE_AGENT=$STUB/agent loop "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
}

test_prefers_the_agent_of_the_option() {
  project
  PRODUCTION_LINE_AGENT=$STUB/none ralph "$feature"
  expect_done
}

# A new agent needs one new file in adapters/ and nothing else.
test_finds_an_adapter_by_its_name() {
  project
  mkdir "$T/line"
  cp -R "$root"/{production-line.md,prompts,scripts,templates} "$T/line/"
  [[ ! -d $root/skills ]] || cp -R "$root/skills" "$T/line/"
  mkdir "$T/line/adapters"
  cp "$STUB/agent" "$T/line/adapters/mine.sh"
  root=$T/line loop --agent mine "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
}

test_starts_claude_by_default() {
  project
  mkdir "$T/bin"
  cp "$STUB/agent" "$T/bin/claude"
  PATH=$T/bin:$PATH loop "$feature"
  expect_done
  expect_sessions "T01 test,T01 build"
  grep -qx -- -p "$STUB/arguments" || fail "claude -p"
}

test_rejects_an_unknown_agent() {
  project
  loop --agent nobody "$feature"
  ((code != 0 && code != 124)) || fail "an error"
  expect_out nobody
}

expect_usage_error() {
  ralph "$@"
  ((code != 0 && code != 124)) || fail "an error for: $*"
  expect_sessions ""
}

test_rejects_wrong_arguments() {
  project
  expect_usage_error
  expect_usage_error "$feature" 0
  expect_usage_error "$feature" many
  expect_usage_error "$feature" 1 2
  expect_usage_error --other "$feature"
  expect_usage_error "$home/features/none"
}

run_tests
