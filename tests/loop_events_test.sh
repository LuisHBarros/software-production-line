#!/usr/bin/env bash
# The events that the loop writes to $PL_EVENTS_FILE, one line of JSON for each.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Runs the loop with a file for its events.
ralph_with_events() { PL_EVENTS_FILE=$T/events ralph "$@"; }

# Each event on a line, as "red task=T01 valid=true …" with the fields in the order of the file. Fails if a
# line is not JSON as the standard has it, has a field twice or has another version.
events() {
  python3 - "$T/events" <<'PY'
import json, sys

def once(pairs):
    assert len(dict(pairs)) == len(pairs), pairs
    return pairs

with open(sys.argv[1], encoding="utf-8", newline="\n") as file:
    text = file.read()
assert text.endswith("\n"), "the last line has no end"
for line in text[:-1].split("\n"):
    (v, version), (event, name), *fields = json.loads(line, object_pairs_hook=once)
    assert (v, version, event) == ("v", 1, "event"), line
    print(name, *(f"{key}={json.dumps(value) if value in (True, False) else value}" for key, value in fields))
PY
}

expect_events() { # <event>…
  local got
  [[ -f $T/events ]] || fail "a file with events"
  got=$(events) || fail "events that can be read: $(cat "$T/events")"
  [[ $got == "$(printf '%s\n' "$@")" ]] ||
    fail "these events: $(printf '\n%s' "$@")"$'\n'"but there are: "$'\n'"$got"
}

last_event() { events | tail -n 1; }
expect_last_event() { [[ $(last_event) == "$1" ]] || fail "the last event '$1', not '$(last_event)'"; }

sha() { git rev-parse "$1"; }

test_events_of_a_loop_that_is_done() {
  project
  tasks T01 FIX-001
  save
  ralph_with_events "$feature"
  expect_done
  expect_events "start feature=$feature sha=$(sha HEAD~4)" \
    "session task=T01 stage=2-test sha=$(sha HEAD~4)" \
    "red task=T01 valid=true evidence=.git/production-line-red/f-T01" \
    "accepted task=T01 stage=2-test sha=$(sha HEAD~3)" \
    "session task=T01 stage=3-build sha=$(sha HEAD~3)" \
    "accepted task=T01 stage=3-build sha=$(sha HEAD~2)" \
    "session task=FIX-001 stage=6-fix-execution sha=$(sha HEAD~2)" \
    "red task=FIX-001 valid=true evidence=.git/production-line-red/f-FIX-001" \
    "accepted task=FIX-001 stage=6-fix-execution sha=$(sha HEAD)" \
    "end outcome=DONE reason=no open tasks sha=$(sha HEAD)"
}

test_events_of_a_loop_at_its_limit() {
  project
  tasks T01 T02
  save
  ralph_with_events "$feature" 1
  expect_code 0
  expect_last_line "ralph: LIMIT: 1 tasks finished, next is T02"
  expect_last_event "end outcome=LIMIT reason=1 tasks finished, next is T02 sha=$(sha HEAD)"
}

test_events_of_a_session_that_fails() {
  project
  on build 'implement; tick; commit build; exit 3'
  ralph_with_events "$feature"
  expect_failed "T01 3-build" "the session failed (exit 3)"
  expect_last_event "end outcome=FAILED task=T01 stage=3-build reason=the session failed (exit 3) sha=$(sha HEAD)"
  [[ $(events | grep -c "^accepted ") == 1 ]] || fail "only stage 2 is accepted"
}

# Without a session there is no stage, and without a task there is only the reason.
test_events_of_a_failure_outside_a_session() {
  project
  echo two >gates.conf
  ralph_with_events "$feature"
  expect_refused "uncommitted changes: gates.conf"
  expect_events "start feature=$feature sha=$(sha HEAD)" \
    "end outcome=FAILED reason=uncommitted changes: gates.conf sha=$(sha HEAD)"

  git checkout -q gates.conf
  tasks T01 T02 "Depends on: T03" T03
  save
  rm "$T/events"
  ralph_with_events "$feature"
  expect_failed "before T02" "T02 depends on T03, which is open"
  expect_last_event "end outcome=FAILED task=T02 reason=T02 depends on T03, which is open sha=$(sha HEAD)"
}

test_events_of_a_loop_that_is_interrupted() {
  project
  on test 'write_test; commit test; ( sleep 0.2; kill -TERM "$(<"$STUB/pid")" ) & sleep 10'
  ralph_with_events "$feature"
  expect_failed "T01 2-test" "interrupted"
  expect_events "start feature=$feature sha=$(sha HEAD~1)" "session task=T01 stage=2-test sha=$(sha HEAD~1)" \
    "end outcome=CANCELLED task=T01 stage=2-test reason=interrupted sha=$(sha HEAD)"
}

test_events_of_wrong_arguments() {
  project
  ralph_with_events "$feature" x
  expect_code 1
  expect_out "ralph: max-tasks must be a positive number"
  expect_events "end outcome=USAGE reason=max-tasks must be a positive number"
}

test_events_of_a_red_that_is_not_valid() {
  local reasons="a new test did not fail, it is passed: tests/one; a new test did not fail, it is passed: tests/two"
  project
  on test 'write_test; for t in one two; do echo same >"tests/$t"; echo same >"src/$t"; done; commit test'
  ralph_with_events "$feature"
  expect_failed "T01 2-test" "red is not valid: $reasons"
  expect_events "start feature=$feature sha=$(sha HEAD~1)" "session task=T01 stage=2-test sha=$(sha HEAD~1)" \
    "red task=T01 valid=false reason=$reasons evidence=.git/production-line-red/f-T01" \
    "end outcome=FAILED task=T01 stage=2-test reason=red is not valid: $reasons sha=$(sha HEAD)"
}

# A new run judges the tests of the earlier one again, without a session.
test_events_of_a_loop_that_continues() {
  project
  on build 'exit 3'
  ralph "$feature"
  git commit -q --allow-empty -m "seen"
  on build 'implement; tick; commit build'
  ralph_with_events "$feature"
  expect_done
  expect_events "start feature=$feature sha=$(sha HEAD~1)" \
    "red task=T01 valid=true evidence=.git/production-line-red/f-T01" \
    "session task=T01 stage=3-build sha=$(sha HEAD~1)" "accepted task=T01 stage=3-build sha=$(sha HEAD)" \
    "end outcome=DONE reason=no open tasks sha=$(sha HEAD)"
}

test_warnings_are_events() {
  project
  echo mine >"my notes"
  on build 'rm "my notes"; implement; tick; commit build'
  ralph_with_events "$feature"
  expect_done
  [[ $(events | grep '^warning ') == "warning text=the session deleted files that were not in Git: my notes" ]] ||
    fail "the warning"
}

# HEAD is an older commit then, and the last commit of the branch is another one.
test_the_last_event_has_the_commit_of_the_branch() {
  project
  tasks FIX-001
  save
  # A new file on the commit of the test, where the branch has one too.
  on check '[[ ! -e tests/FIX-001 || -e src/FIX-001 ]] || echo blocks >src/FIX-001'
  ralph_with_events "$feature"
  expect_out "HEAD is still on an older commit"
  [[ $(sha HEAD) != "$(sha feature/x)" ]] || fail "HEAD on an older commit"
  [[ $(last_event) == "end outcome=FAILED "*" sha=$(sha feature/x)" ]] ||
    fail "the commit of the branch at the end of '$(last_event)'"
}

# Whatever a name has, an event stays one line that everything can read.
test_events_escape_every_text() {
  local name=$'a "quoted" \\n name\twith & \\ \x01\x1b[31m\x7f \u00e9\nend'
  project
  printf '%s' "$name" >"$STUB/name"
  on build 'touch "$(<"$STUB/name")"; implement; tick; commit build'
  ralph_with_events "$feature"
  expect_code 1
  [[ $(tail -n 1 "$T/events" | python3 -c 'import json, sys; print(json.loads(sys.stdin.read())["reason"])') == \
    "new files that are not committed: $name" ]] || fail "the name in $(tail -n 1 "$T/events")"
  [[ $(wc -l <"$T/events") == 6 ]] || fail "6 lines"
  ! LC_ALL=C grep -q '[[:cntrl:]]' "$T/events" || fail "no control characters"
}

# JSON has only characters, and the name of a file can have any byte.
test_events_have_no_bytes_that_are_no_character() {
  local text want
  while IFS='|' read -r text want; do
    run bash -c '. "$1"; escape "$2"; printf "%s" "$escaped"' - "$root/scripts/loop/end.sh" "$(printf '%b' "$text")"
    expect_code 0
    [[ $out == "$(printf '%b' "$want")" ]] || fail "$want for $text"
  done <<'TEXTS'
plain|plain
caf\xc3\xa9 \xe2\x82\xac \xf0\x9f\x98\x80|caf\xc3\xa9 \xe2\x82\xac \xf0\x9f\x98\x80
caf\xe9 au lait|caf\xef\xbf\xbd au lait
\xc3\xa9\xff\xfe\xc3\xa9|\xc3\xa9\xef\xbf\xbd\xef\xbf\xbd\xc3\xa9
cut \xe2\x82|cut \xef\xbf\xbd\xef\xbf\xbd
\xa9\xc3\xa9|\xef\xbf\xbd\xc3\xa9
\xc0\x80 \xed\xa0\x80|\xef\xbf\xbd\xef\xbf\xbd \xef\xbf\xbd\xef\xbf\xbd\xef\xbf\xbd
TEXTS
}

# Neither its name nor its value.
test_nobody_else_sees_the_file() {
  local place
  project
  for place in test build check report; do
    on "$place" 'env >>"$STUB/environment"; echo "'"$place"'" >>"$STUB/asked"
'"$(<"$STUB/$place")"
  done
  ralph_with_events "$feature"
  expect_done
  [[ $(sort -u "$STUB/asked" | paste -sd' ') == "build check report test" ]] || fail "all four were asked"
  ! grep -e PL_EVENTS_FILE -e "$T/events" "$STUB/environment" || fail "nobody sees the file"
  expect_last_event "end outcome=DONE reason=no open tasks sha=$(sha HEAD)"
}

# The path is from where the loop starts, which is not where it works.
test_the_file_can_have_a_relative_path() {
  project
  cd src
  PL_EVENTS_FILE=../../events ralph "$feature"
  cd ..
  expect_done
  expect_last_event "end outcome=DONE reason=no open tasks sha=$(sha HEAD)"
}

# It warns once, and goes on.
test_goes_on_without_its_events() {
  local file
  [[ -w /dev/full ]] || return 0
  project
  for file in "$T/missing/events" /dev/full; do
    PL_EVENTS_FILE=$file ralph "$feature"
    expect_done
    [[ $(grep -c "cannot write the events" "$STUB/out") == 1 ]] || fail "one warning"
    [[ $(head -n 1 "$STUB/out") == "ralph: warning: cannot write the events to $file" ]] || fail "the file in it"
    expect_no_out '"v":1'
    git reset -q --hard HEAD~2
  done
}

# Without the variable there is no file, and with it a person sees the same.
test_the_output_is_the_same_with_events() {
  local commands arguments out_before code_before start
  project
  tasks T01 FIX-001
  save
  commands=("$feature" "$feature 1" "$feature x" "--typo")
  # Then the commits have the same IDs in both runs.
  export GIT_AUTHOR_DATE=2026-12-27T00:00:00Z GIT_COMMITTER_DATE=2026-12-27T00:00:00Z
  start=$(sha HEAD)
  for arguments in "${commands[@]}"; do
    : >"$STUB/sessions"
    # shellcheck disable=SC2086 # several words
    ralph $arguments
    out_before=$out code_before=$code
    [[ ! -e $T/events ]] || fail "no file without the variable"
    git reset -q --hard "$start"
    : >"$STUB/sessions"
    # shellcheck disable=SC2086 # several words
    ralph_with_events $arguments
    [[ -s $T/events ]] || fail "events with the variable"
    expect_code "$code_before"
    [[ $out == "$out_before" ]] || fail "the same output as before: $out_before"
    git reset -q --hard "$start"
    rm "$T/events"
  done
}

test_the_readme_names_the_variable() {
  [[ $(sed -n '/^## The loop/,/^## The terminal app/p' "$root/README.md") == *PL_EVENTS_FILE* ]] ||
    fail "PL_EVENTS_FILE in the section on the loop"
}

run_tests
