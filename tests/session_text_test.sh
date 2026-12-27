#!/usr/bin/env bash
# scripts/session-text.sh prints the text of a session without starting one.
# shellcheck disable=SC2016 # Markdown
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Stdout goes to $T/text and into $text, and stderr into $problem.
print() { # <argument>…
  local script=$root/scripts/session-text.sh
  # Without this a missing script would look like one that cannot run.
  [[ -f $script ]] || fail "the file scripts/session-text.sh"
  code=0
  "$script" "$@" >"$T/text" 2>"$T/problem" || code=$?
  text=$(<"$T/text") problem=$(<"$T/problem")
  printf 'exit %s\n%s\n' "$code" "$problem"
}

has() { [[ $text == *"$1"* ]] || fail "the text has: $1"; }
has_not() { [[ $text != *"$1"* ]] || fail "the text does not have: $1"; }
expect_printed() {
  expect_code 0
  [[ -z $problem ]] || fail "nothing on stderr"
}
# Nothing on stdout, so that nobody starts a session with a part of the text.
expect_problem() { # <text of the message>
  expect_code 1
  [[ -z $text ]] || fail "nothing on stdout"
  [[ $problem == "session-text: "*"$1"* ]] || fail "the message has: $1"
}

# learnings <status> <enforcement commit>…: LEARNINGS.md with L-001, L-002 and so on.
learnings() {
  local number=0
  echo "# Engineering Learnings"
  while (($#)); do
    number=$((number + 1))
    printf '\n## L-00%s — A rule\n\n- Status: %s\n- Enforcement commit: %s\n' "$number" "$1" "$2"
    # The same words below a heading are not the fields of the learning.
    printf '\n### Action\n\n- Status: APPROVED\n- Enforcement commit: none\n'
    shift 2
  done
  printf '\n## Without a learning\n\n- f/R-001: a mistake\n'
}

test_prints_what_the_loop_sends() {
  local stage id name stub
  project
  tasks T01 FIX-001
  save
  ralph "$feature"
  expect_done
  for stage in "T01 2-test test" "T01 3-build build" "FIX-001 6-fix-execution fix"; do
    read -r id name stub <<<"$stage"
    print "$feature" "$id" "$name"
    expect_printed
    cmp "$STUB/prompt-$stub" "$T/text" || fail "the text that the session of $name got"
  done
}

test_prints_the_same_for_every_way_to_name_the_directory() {
  local way
  project
  ralph "$feature" 1
  expect_done
  cd src
  for way in "$feature" "$feature/" "./$feature" "$T/project/$feature"; do
    print "$way" T01 2-test
    expect_printed
    cmp "$STUB/prompt-test" "$T/text" || fail "the same text for $way"
  done
}

test_fills_the_placeholders_of_the_other_stages() {
  local file stage prompt word
  project
  echo "# Requirements" >"$feature/REQUIREMENTS.md"
  learnings APPROVED none >"$home/LEARNINGS.md"
  for file in "$root"/prompts/*.md; do
    stage=${file##*/}
    stage=${stage%.md}
    [[ $stage != @(2-test|3-build|6-fix-execution) ]] || continue
    print "$feature" - "$stage"
    expect_printed
    [[ $text == "$(head -n 1 "$root/production-line.md")"* ]] || fail "the rules first in $stage"
    prompt=${text#*$'\n---\n\n'}
    [[ $prompt == *$'\n'"$(grep -m 1 '^# Stage' "$file")"$'\n'* ]] || fail "the prompt of $stage"
    case $stage in
      0-*) word="Feature request: the one in \`$feature/REQUIREMENTS.md\`" ;;
      9-*) word="Learnings: L-001" ;;
      *) word="Feature directory: $feature" ;;
    esac
    [[ ${prompt%%$'\n'*} == "$word" ]] || fail "the first line of $stage: $word"
    for word in '[description]' '[FEATURE_DIR]' '[TASK_ID]' '[LEARNING_IDS]' '../' SKILL.md; do
      has_not "$word"
    done
  done
}

test_names_the_learnings_that_wait_for_stage_9() {
  project
  # An instruction that nothing checks stays APPROVED after stage 9, but names its commit.
  learnings ENFORCED 1234567 APPROVED none PROPOSED none APPROVED '`none`' REJECTED none \
    APPROVED 89abcde APPROVED '<SHA, or none>' DEFERRED none APPROVED '' >"$home/LEARNINGS.md"
  print "$feature" - 9-apply-learnings
  expect_printed
  has $'\nLearnings: L-002, L-004, L-007, L-009\n'
}

# The skill has no prompt. It works before there is a PROJECT.md, and is about no feature.
test_prints_the_skill_that_writes_project_md() {
  local word
  project
  git rm -qr "$home"
  print - - project-discovery
  expect_printed
  [[ $text == "$(head -n 1 "$root/production-line.md")"* ]] || fail "the rules first"
  has $'\n---\n\n# Project discovery\n'
  has "$(tail -n 1 "$root/skills/project-discovery/SKILL.md")"
  has "($root/templates/PROJECT.md)"
  for word in 'name: project-discovery' '[FEATURE_DIR]' '[TASK_ID]' '../' SKILL.md; do
    has_not "$word"
  done
}

test_refuses_a_feature_or_a_task_for_project_discovery() {
  project
  print "$feature" - project-discovery
  expect_problem "project-discovery has no feature"
  print - T01 project-discovery
  expect_problem "project-discovery has no feature and no task"
}

test_refuses_stage_9_without_a_learning_that_waits() {
  project
  print "$feature" - 9-apply-learnings
  expect_problem "$home/LEARNINGS.md"
  learnings ENFORCED 1234567 PROPOSED none APPROVED 89abcde >"$home/LEARNINGS.md"
  print "$feature" - 9-apply-learnings
  expect_problem "$home/LEARNINGS.md"
}

test_refuses_stage_0_without_a_request() {
  project
  print "$feature" - 0-requirements
  expect_problem "$feature/REQUIREMENTS.md"
}

# It is only a text, so what the loop wants before a session does not matter.
test_starts_and_changes_nothing() {
  local before
  project
  sed -i 's/APPROVED/PROPOSED/' "$feature/PLAN.md" "$home/PROJECT.md"
  touch new
  before=$(git status --porcelain && find . | sort)
  print "$feature" T01 2-test
  expect_printed
  print "$feature" - 4-review
  expect_printed
  [[ $(git status --porcelain && find . | sort) == "$before" ]] || fail "the project as it was"
  expect_sessions ""
  [[ ! -s $STUB/events ]] || fail "no check"
}

test_refuses_a_stage_that_does_not_exist() {
  local stage
  project
  for stage in 2 test 10-more ../prompts/2-test '' '*'; do
    print "$feature" T01 "$stage"
    expect_problem "there is no stage $stage"
  done
}

test_refuses_a_task_that_does_not_fit() {
  local task
  project
  for task in T02 T0 - '' 'T0.' 'T01 '; do
    print "$feature" "$task" 2-test
    expect_problem "2-test needs a task of $feature/TASKS.md"
  done
  print "$feature" T01 4-review
  expect_problem "4-review has no task"
  rm "$feature/TASKS.md"
  print "$feature" T01 2-test
  expect_problem "$feature/TASKS.md"
}

test_refuses_a_directory_that_is_not_in_the_project() {
  local directory
  project
  for directory in "$home/nothing" .. . '' "$feature/PLAN.md"; do
    print "$directory" T01 2-test
    expect_problem "there is no directory $directory"
  done
}

test_explains_its_arguments() {
  project
  print
  expect_problem "usage: session-text.sh <feature-dir> <task or -> <stage>"
  print "$feature" T01
  expect_problem "usage: session-text.sh <feature-dir> <task or -> <stage>"
  print "$feature" T01 2-test more
  expect_problem "usage: session-text.sh <feature-dir> <task or -> <stage>"
}

run_tests
