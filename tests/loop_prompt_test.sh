#!/usr/bin/env bash
# The text that a session receives: the rules, the prompt and its skills. A session starts in
# the other project, so nothing in the text can depend on this folder.
# shellcheck disable=SC2016 # Markdown
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# A copy of the framework in $line, with a short prompt for stage 2 and two skills. Its path
# has characters that are special in a replacement.
framework() {
  line="$T/the line & more"
  mkdir -p "$line/skills/first" "$line/skills/second"
  cp -R "$root"/{prompts,scripts,skills,templates} "$line/"
  printf '# Rules\n\nThe rules of every stage.\n' >"$line/production-line.md"
  cat >"$line/prompts/2-test.md" <<'MD'
Feature directory: [FEATURE_DIR]

# Stage 2 — Test

Write the tests of [TASK_ID] with [the first skill](../skills/first/SKILL.md) and
[second](../skills/second/SKILL.md). Go back to [first](../skills/first/SKILL.md).
Run [the check](../scripts/check.sh) & read [the rules](../production-line.md).
MD
  cat >"$line/skills/first/SKILL.md" <<'MD'
---
name: first
description: The header of the first skill.
---

# The first skill

Above the line.

---

Below the line.
MD
  cat >"$line/skills/second/SKILL.md" <<'MD'
---
name: second
description: The header of the second skill.
---

# The second skill
MD
  cat >"$line/skills/unused.md" <<<'nobody links to this'
}

# $text is what the session of stage 2 received.
session_text() {
  project
  framework
  root=$line ralph "$feature" 1
  expect_done
  text=$(<"$STUB/prompt-test")
}

has() { [[ $text == *"$1"* ]] || fail "the text has: $1"; }
has_not() { [[ $text != *"$1"* ]] || fail "the text does not have: $1"; }

test_sends_the_rules_the_prompt_and_the_skills() {
  session_text
  [[ $text == "# Rules"*$'\n---\n'*"# Stage 2 — Test"*$'\n---\n'*"# The first skill"*$'\n---\n'*"# The second skill"* ]] ||
    fail "the parts in this order, with --- between them"
  has "The rules of every stage."
  has "Feature directory: $feature"
  has "Write the tests of T01 with"
}

test_sends_the_whole_skill_without_its_header() {
  session_text
  has "Above the line."
  has "Below the line."
  has_not "name: first"
  has_not "The header of the"
}

test_sends_a_skill_only_once() {
  session_text
  [[ $(grep -c "# The first skill" <<<"$text") == 1 ]] || fail "one copy"
  [[ $(grep -c "# The second skill" <<<"$text") == 1 ]] || fail "one copy"
}

test_replaces_the_links() {
  session_text
  has "the first skill (below)"
  has "second (below)"
  has "first (below)"
  has "$line/scripts/check.sh"
  has "$line/production-line.md"
  has "& read"
  has_not "SKILL.md"
  has_not "../"
}

# The real files, as they are now.
test_sends_text_without_relative_paths_and_placeholders() {
  local stage id
  project
  tasks T01 FIX-001
  save
  ralph "$feature"
  expect_done
  for stage in test build fix; do
    id=T01
    [[ $stage != fix ]] || id=FIX-001
    text=$(<"$STUB/prompt-$stage")
    [[ $text == "$(head -n 1 "$root/production-line.md")"* ]] || fail "the rules first"
    has "$feature"
    has "$id"
    [[ $stage == test ]] || has "$root/scripts/check.sh"
    has_not "../"
    has_not "[FEATURE_DIR]"
    has_not "[TASK_ID]"
    has_not "SKILL.md"
  done
}

run_tests
