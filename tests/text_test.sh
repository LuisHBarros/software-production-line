#!/usr/bin/env bash
# The prompts, skills and templates: links, headers, contracts and formats.
# shellcheck disable=SC2016 # Markdown has backticks
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

stages=(
  "0-requirements Requirements"
  "1-plan Plan"
  "2-test Test"
  "3-build Build"
  "4-review Review"
  "5-fix-planning Fix planning"
  "6-fix-execution Fix execution"
  "7-verification Verification"
  "8-learn Learn"
  "9-apply-learnings Apply learnings"
)
placeholders='[description] [FEATURE_DIR] [TASK_ID] [LEARNING_IDS]'

# Each problem is one line on stdout. A test passes if there are none.
none() {
  local found
  found=$("$@")
  [[ -z $found ]] || { echo "$found"; return 1; }
}

skills() {
  local file
  for file in "$root"/skills/*/SKILL.md; do
    [[ ! -f $file ]] || echo "$file"
  done
}

# The targets of the Markdown links of a file, without code and web addresses.
links() {
  awk '/^ *```/ { code = !code; next } !code' "$1" | sed 's/`[^`]*`//g' |
    { grep -oE '\]\([^)]+\)' || true; } | sed -E 's/^\]\(//; s/\)$//' |
    { grep -vE '^[a-z]+:' || true; }
}

anchors() {
  { grep -E '^#+ ' "$1" || true; } | sed -E 's/^#+ //' | tr '[:upper:]' '[:lower:]' |
    sed -E 's/[^a-z0-9 _-]//g; s/ /-/g'
}

broken_links() {
  local file link target
  while read -r file; do
    while read -r link; do
      link=${link//%20/ }
      target=$root/$file
      [[ $link == \#* ]] || target=$(dirname "$target")/${link%%#*}
      if [[ ! -e $target ]]; then
        echo "$file: broken link: $link"
      elif [[ $link == *#* ]] && ! grep -qxF -- "${link#*#}" < <(anchors "$target"); then
        echo "$file: no such heading: $link"
      fi
    done < <(links "$root/$file")
  done < <(git -C "$root" ls-files --cached --others --exclude-standard '*.md')
}

broken_contracts() {
  local entry file number title sections
  for entry in "${stages[@]}"; do
    file=$root/prompts/${entry%% *}.md
    number=${entry%%-*} title=${entry#* }
    grep -qxF "# Stage $number — $title" "$file" ||
      echo "${file##*/}: no heading '# Stage $number — $title'"
    sections=$({ grep '^## ' "$file" || true; } | sed 's/^## //' | paste -sd,)
    [[ ${sections%,Report} == "Inputs,Outputs,Procedure,Limits,Stop if" ]] ||
      echo "${file##*/}: its sections are: $sections"
  done
}

unknown_placeholders() {
  local file word
  for file in "$root/production-line.md" "$root"/prompts/*.md; do
    while read -r word; do
      [[ " $placeholders " == *" $word "* ]] || echo "${file##*/}: unknown placeholder $word"
    done < <({ grep -oE '\[[A-Za-z_ ]{2,}\](.|$)' "$file" || true; } | sed -nE '/\($/d; s/\].*/]/p')
  done
}

first_lines() {
  local entry file want
  for entry in "${stages[@]}"; do
    file=$root/prompts/${entry%% *}.md
    case ${entry%%-*} in
      0) want='Feature request: [description]' ;;
      9) want='Learnings: [LEARNING_IDS]' ;;
      *) want='Feature directory: [FEATURE_DIR]' ;;
    esac
    [[ $(head -n 1 "$file") == "$want" ]] || echo "${file##*/}: the first line is not: $want"
  done
}

broken_headers() {
  local file folder header name description
  while read -r file; do
    folder=$(basename "$(dirname "$file")")
    [[ $(head -n 1 "$file") == --- ]] || { echo "$folder: no header"; continue; }
    header=$(sed -n '2,/^---$/p' "$file")
    [[ $header == *$'\n'--- ]] || echo "$folder: the header has no end"
    name=$(sed -n 's/^name: //p' <<<"$header")
    description=$(sed -n 's/^description: //p' <<<"$header")
    [[ $name == "$folder" ]] || echo "$folder: the name is '$name'"
    [[ $name =~ ^[a-z0-9]+(-[a-z0-9]+)*$ && ${#name} -le 64 ]] || echo "$folder: invalid name"
    [[ -n $description ]] || echo "$folder: no description on one line"
    ((${#description} <= 1024)) || echo "$folder: the description is too long"
    [[ $description != *': '* && $description != *' #'* ]] ||
      echo "$folder: the description is not plain YAML"
    (($(wc -l <"$file") < 500)) || echo "$folder: 500 lines or more"
    ! grep -nE '\[(description|FEATURE_DIR|TASK_ID|LEARNING_IDS)\]' "$file" ||
      echo "$folder: a placeholder of a stage"
  done < <(skills)
}

# The loop sends these skills as text, so there is no other file to open.
incomplete_loop_skills() {
  local stage link file
  for stage in 2-test 3-build 6-fix-execution; do
    while read -r link; do
      [[ $link == */SKILL.md ]] || continue
      file=$root/prompts/$link
      [[ -z $(links "$file") ]] || echo "$link: links to $(links "$file" | paste -sd' ')"
    done < <(links "$root/prompts/$stage.md")
  done
}

# Sentences that tell somebody to give an approval, except those that forbid it.
approvals() {
  local file
  while read -r file; do
    awk '/^$/ || /^ *([-|#]|[0-9]+\.)/ { print "" } { printf "%s ", $0 }' "$file" |
      sed 's/[.:;] /&\n/g' |
      grep -E '\b(APPROVED|REJECTED|DEFERRED)\b' |
      grep -iE '\b(sets?|change|mark|write|give|update|put|record|make|turn|use)\b' |
      grep -vE '[Oo]nly a (person|human)|[Nn]ever' | sed "s|^|${file#"$root"/}: |" || true
  done < <(
    printf '%s\n' "$root/production-line.md" "$root"/prompts/*.md
    [[ ! -d $root/skills ]] || find "$root/skills" -name '*.md'
  )
}

# missing_skills <stage> <skill>…
missing_skills() {
  local stage=$1 skill
  shift
  for skill; do
    [[ -f $root/skills/$skill/SKILL.md ]] || echo "there is no skills/$skill/SKILL.md"
    grep -qxF "../skills/$skill/SKILL.md" < <(links "$root/prompts/$stage.md") ||
      echo "$stage.md: does not use $skill"
  done
}

# Every kind of problem of architecture-review is a heading, with the evidence it needs.
incomplete_kinds() {
  local file=$root/skills/architecture-review/SKILL.md kind
  local kinds=(
    "Abstractions that are too complex"
    "APIs that are easy to use wrongly"
    "Invalid states that can be represented"
    "Dependencies that do not fit the architecture"
    "Workarounds that keep coming back"
    "Conventions that could be automated"
    "Module boundaries that could be protected"
    "Patterns that future agents could copy"
  )
  [[ -f $file ]] || { echo "$file does not exist"; return; }
  for kind in "${kinds[@]}"; do
    heading="### $kind" awk '
      /^##/ { inside = $0 == ENVIRON["heading"] }
      inside && /^- \*\*Evidence:\*\* [^ ]/ { found++ }
      END { exit found != 1 }' "$file" || echo "no evidence, or no heading: $kind"
  done
}

# uses <file> <link>
uses() { grep -qxF "$2" < <(links "$root/$1") || echo "$1: has no link to $2"; }

unchecked_artifacts() {
  local stage
  for stage in 0-requirements 1-plan 4-review 5-fix-planning 7-verification 8-learn 9-apply-learnings; do
    uses "prompts/$stage.md" ../scripts/artifacts.sh
  done
  uses skills/project-discovery/SKILL.md ../../scripts/artifacts.sh
  uses skills/project-discovery/SKILL.md ../../templates/check.sh
}

# Everything that says which settings a project needs has the report, as a required one.
missing_test_report() {
  grep -q '^- Test report: <' "$root/templates/PROJECT.md" ||
    echo "templates/PROJECT.md: does not have the setting"
  grep -qF '| `Test report` | ' "$root/skills/project-discovery/SKILL.md" ||
    echo "skills/project-discovery/SKILL.md: does not explain the setting"
  grep -qF '| `Test report` | yes | ' "$root/README.md" ||
    echo "README.md: does not say that the setting is required"
}

# says <file> <section> <text>…: a paragraph, list item or table row has all the texts, in any
# case. The section is the start of its heading, or empty for the whole file.
says() {
  local file=$1 section=$2 text found
  found=$(section=$section awk '
    /^## / { inside = index($0, "## " ENVIRON["section"]) == 1 }
    ENVIRON["section"] != "" && !inside { next }
    /^$/ || /^ *([-|#]|[0-9]+\.)/ { print "" }
    { sub(/^ +/, ""); printf "%s ", $0 }' "$root/$file")
  for text in "${@:3}"; do found=$(grep -iF -- "$text" <<<"$found" || true); done
  [[ -n $found ]] || echo "$file: nothing${section:+ under $section} says: ${*:3}"
}

# The sessions that write tests make the report themselves, while they can still correct them.
sessions_without_report() {
  local skill=skills/test-driven-development/SKILL.md
  uses prompts/2-test.md ../scripts/test-report.sh
  uses prompts/6-fix-execution.md ../scripts/test-report.sh
  awk '
    /^## / { red = $0 == "## Red" }
    red && /`Test report`/ && !commit { found = 1 }
    red && /Commit the tests/ { commit = 1 }
    END { exit !(found && commit) }' "$root/$skill" ||
    echo "$skill: Red does not use before the commit: \`Test report\`"
}

sessions_that_accept_a_passing_test() {
  says prompts/2-test.md "Stop if" '`Red exceptions`'
  says prompts/6-fix-execution.md "Stop if" '`Red exceptions`'
  says skills/test-driven-development/SKILL.md Red '`Red exceptions`' stop
}

unexplained_report_script() {
  local skill=skills/project-discovery/SKILL.md
  uses "$skill" ../../templates/test-report.sh
  uses "$skill" ../../scripts/test-report.sh
  says "$skill" "5. What would stop the loop" 'test report'
}

unexplained_format() {
  local word
  for word in '$PL_TEST_REPORT' '`passed`' '`failed`' '`error`' '`skipped`' '`complete`' \
    templates/test-report.sh scripts/test-report.sh; do
    says README.md "" "$word"
  done
}

unexplained_verdict() {
  says README.md "The loop" 'new test' '`Red exceptions`'
  says README.md "The loop" 'production-line-red/'
}

# What a person has to know to go on after a red that was rejected.
unexplained_rejection() {
  says README.md "The loop" 'commit on top' 'rejected red' '`T`' '`FIX`'
  says README.md "" 'rejected red' 'report script' 'starts again'
  says README.md "" '`Red exceptions`' backticks
  says README.md "" 'state file' trailer
}

# Stage 0 answers in the chat, unless somebody asks for the file. Stage 1 works from the file if it is there.
unexplained_requirements() {
  uses prompts/0-requirements.md ../templates/REQUIREMENTS.md
  says prompts/0-requirements.md Outputs "answer in the chat"
  says prompts/0-requirements.md Outputs "direct-write mode" '`REQUIREMENTS.md`' "nothing else"
  says prompts/0-requirements.md Limits "never change" request
  says prompts/1-plan.md Inputs '`REQUIREMENTS.md`' "if it is there"
  says prompts/1-plan.md "Stop if" '`REQUIREMENTS.md`' "not \`APPROVED\`"
}

# That a person can reject requirements and a plan, and what comes after it.
unexplained_rejected_plan() {
  local file
  for file in REQUIREMENTS PLAN; do
    says production-line.md "Files and statuses" '| `PROPOSED` | `APPROVED`, `REJECTED` |' "\`$file.md\`"
    says README.md Stages "\`$file.md\`" '`REJECTED`' "again"
  done
}

# The words that belong to one project, language, tool, database, branch or agent.
project_words() {
  local tools='go-museion|go (test|build|vet|run|mod)|gofmt|golangci|golang|python3?|pytest|unittest'
  tools+='|ruff|mypy|npm|npx|pnpm|yarn|node|jest|vitest|eslint|prettier|javascript|typescript|tsc'
  tools+='|cargo|rust|java|maven|gradle|makefile|sqlite|postgres|postgresql|mysql|mariadb|mongodb'
  tools+='|dialect|master|claude|codex|gemini|copilot|anthropic|openai'
  local file
  while read -r file; do
    # The only exception is the name of the default agent.
    sed 's/^  adapter=${PRODUCTION_LINE_AGENT:-claude}$//' "$root/$file" |
      grep -niE "\\b($tools)\\b|lint/rules|\`make |\\bmake (lint|test|check|cover|build)\\b" |
      sed "s|^|$file:|" || true
  done < <(git -C "$root" ls-files --cached --others --exclude-standard \
    production-line.md prompts skills templates scripts)
}

# fields <file>: its headings and the names of its fields, without IDs and placeholders.
fields() {
  sed -nE -e '/^#{2,3} (R|L)-/d' -e '/<[^>]*$/{N;s/\n.*//}' \
    -e 's/^(#{2,3} [^<]*[^ <]).*/\1/p' -e 's/^ *(- )?([A-Z][A-Za-z ]*:).*/\2/p' \
    -e 's/^(\*\*[^*]+\*\*).*/\1/p' "$1"
}

# missing_fields <template> <example>
missing_fields() {
  local field
  while read -r field; do
    grep -qxF -- "$field" < <(fields "$2") || echo "${2##*/}: does not have: $field"
  done < <(fields "$1")
}

incomplete_examples() {
  local templates=$root/templates examples=$root/examples
  sed '/^## Review fixes/,$d' "$templates/TASKS.md" | sed '/^## Implementation/d' >task.md
  sed -n '/^## Review fixes/,$p' "$templates/TASKS.md" >fix-task.md
  missing_fields task.md "$examples/task.md"
  missing_fields fix-task.md "$examples/fix-task.md"
  missing_fields "$templates/REQUIREMENTS.md" "$examples/requirements.md"
  missing_fields "$templates/PLAN.md" "$examples/plan.md"
  missing_fields "$templates/REVIEW.md" "$examples/review.md"
  missing_fields "$templates/VERIFICATION.md" "$examples/verification.md"
  missing_fields "$templates/LEARNINGS.md" "$examples/engineering-learning.md"
}

# The stages that write tasks say who approves the exceptions, in a paragraph or list item that
# names the field.
exceptions_without_approval() {
  local file items
  for file in prompts/1-plan.md prompts/5-fix-planning.md; do
    items=$(awk '/^$/ || /^ *([-|#]|[0-9]+\.)/ { print "" } { printf "%s ", $0 }' "$root/$file" |
      grep -F '`Red exceptions`' || true)
    [[ $items == *"the person"* || $items == *"The person"* ]] ||
      echo "$file: does not say that the person approves: Red exceptions"
  done
}

wrong_formats() {
  has() { grep -qF -- "$2" "$root/$1" || echo "$1: does not have: $2"; }
  has templates/REQUIREMENTS.md '- Status: PROPOSED'
  has templates/REQUIREMENTS.md '> <'
  has examples/requirements.md '- AC-01: '
  has prompts/0-requirements.md '`- Status: PROPOSED`'
  has prompts/0-requirements.md '`- AC-01: `'
  has templates/PLAN.md '- Status: PROPOSED'
  has prompts/1-plan.md '`- Status: PROPOSED`'
  [[ $(grep -c '^  May change: <paths, or none>$' "$root/templates/TASKS.md") == 2 ]] ||
    echo "templates/TASKS.md: not every task has: May change"
  [[ $(grep -c '^  Red exceptions: <.*>$' "$root/templates/TASKS.md") == 2 ]] ||
    echo "templates/TASKS.md: not every task has: Red exceptions"
  has templates/TASKS.md '"Route: <tool>, <model>, <effort>"'
  has examples/task.md '  Route: '
  has examples/task.md '  Red exceptions:'
  has examples/fix-task.md '  Red exceptions:'
  has prompts/1-plan.md '`May change`'
  has prompts/5-fix-planning.md '`May change`'
  has templates/TASKS.md 'none — <reason>'
  has prompts/5-fix-planning.md '`Regression test: none — <reason>`'
  has templates/REVIEW.md '- Leads to: '
  has examples/review.md '- Leads to: learning'
  has prompts/4-review.md '`- Leads to: learning`'
  has prompts/5-fix-planning.md '`Leads to: learning`'
  has prompts/7-verification.md '`Leads to: learning`'
  has prompts/8-learn.md '`Leads to: learning`'
  has templates/LEARNINGS.md '- <feature>/<R-001>: <reason>'
  has skills/engineering-learn/SKILL.md '`## Without a learning`'
  has templates/PLAN.md '<!-- Name every new function or type that the tests will call.'
  has prompts/2-test.md '`Production-Line: <feature>/[TASK_ID] test`'
  has prompts/3-build.md '`Production-Line: <feature>/[TASK_ID] build`'
  has prompts/6-fix-execution.md '`Production-Line: <feature>/[TASK_ID] test`'
  has prompts/6-fix-execution.md '`Production-Line: <feature>/[TASK_ID] fix`'
}

test_every_link_resolves() { none broken_links; }
test_every_prompt_has_its_contract() { none broken_contracts; }
test_every_prompt_starts_with_its_input() { none first_lines; }
test_prompts_have_only_known_placeholders() { none unknown_placeholders; }
test_skill_headers_are_valid() { none broken_headers; }
test_skills_of_the_loop_are_complete() { none incomplete_loop_skills; }
test_stages_use_the_skills_for_tests_and_defects() {
  none missing_skills 2-test test-driven-development
  none missing_skills 3-build test-driven-development
  none missing_skills 5-fix-planning systematic-debugging
  none missing_skills 6-fix-execution test-driven-development systematic-debugging
}
test_stages_use_the_skills_for_reviews() {
  none missing_skills 4-review code-review architecture-review
  none missing_skills 7-verification fix-verification
}
test_stages_use_the_skill_for_learning() {
  none missing_skills 8-learn engineering-learn
  local used
  used=$(links "$root/prompts/9-apply-learnings.md")
  grep -qxF ../skills/engineering-learn/references/apply.md <<<"$used" ||
    fail "stage 9 uses references/apply.md"
}
test_discovery_fills_in_the_template() {
  local skill=$root/skills/project-discovery/SKILL.md template=$root/templates/PROJECT.md found
  [[ -f $skill ]] || fail "$skill exists"
  found=$(links "$skill")
  grep -qxF ../../templates/PROJECT.md <<<"$found" || fail "it links to the template"
  # Up to the end of Settings: the sections after it hold facts.
  found=$(sed '1,/^## Settings/b; /^## /,$d' "$template" | sed -nE 's/^- ([A-Z][A-Za-z ]+): .*/\1/p')
  [[ -n $found ]] || fail "$template has settings"
  while read -r key; do
    grep -qF "\`$key\`" "$skill" || fail "it explains the setting $key"
  done <<<"$found"
}
test_the_test_report_is_a_required_setting() { none missing_test_report; }
test_sessions_make_the_report_before_they_commit() { none sessions_without_report; }
test_sessions_stop_at_a_new_test_that_passes() { none sessions_that_accept_a_passing_test; }
test_discovery_explains_the_report_script() { none unexplained_report_script; }
test_the_readme_explains_the_format_of_the_report() { none unexplained_format; }
test_the_readme_explains_the_verdict() { none unexplained_verdict; }
test_the_readme_explains_a_rejected_red() { none unexplained_rejection; }
test_the_readme_explains_the_migration_to_the_report() {
  none says README.md Migration '`Test report`'
}
test_the_stages_explain_the_file_with_the_requirements() { none unexplained_requirements; }
test_the_rules_explain_a_rejected_plan() { none unexplained_rejected_plan; }
test_architecture_review_has_eight_kinds_with_evidence() { none incomplete_kinds; }
# The project for architecture-review has design problems, but no defects.
test_architecture_fixture_passes_its_checks() {
  cp -R "$root/tests/fixtures/architecture" "$T/project"
  cd "$T/project"
  git init -q
  go build -o "$T/library" ./cmd/library
  .production-line/check.sh
  run "$root/scripts/artifacts.sh"
  expect_code 0
  "$root/scripts/test-report.sh" >"$T/report"
  grep -q $'^passed\texample.com/library/internal/loan ' "$T/report" ||
    fail "a test of loan in the report"
  if grep -vE $'^(passed\t.*|complete)$' "$T/report"; then fail "every test passes"; fi
}
test_stages_check_the_artifacts_they_write() { none unchecked_artifacts; }
test_the_core_names_no_project_or_tool() { none project_words; }
test_examples_have_every_field() { none incomplete_examples; }
test_examples_are_valid_artifacts() {
  local feature=docs/transfers
  repository
  project_md docs "Features: docs"
  mkdir "$feature"
  cp "$root/examples/requirements.md" "$feature/REQUIREMENTS.md"
  cp "$root/examples/plan.md" "$feature/PLAN.md"
  {
    printf '%s\n' '- [x] T01 — Add the table' '- [x] T02 — Transfer an amount'
    cat "$root/examples/task.md" "$root/examples/fix-task.md"
  } >"$feature/TASKS.md"
  cp "$root/examples/review.md" "$feature/REVIEW.md"
  cp "$root/examples/verification.md" "$feature/VERIFICATION.md"
  cp "$root/examples/engineering-learning.md" docs/LEARNINGS.md
  run "$root/scripts/artifacts.sh" "$feature"
  expect_code 0
}
test_the_plugin_has_a_manifest() {
  local manifest=$root/.claude-plugin/plugin.json
  [[ -f $manifest ]] || fail "$manifest exists"
  grep -qE '^  "name": "production-line",?$' "$manifest" || fail "the plugin is production-line"
}
test_nothing_gives_an_approval() { none approvals; }
test_formats_match_the_templates() { none wrong_formats; }
test_the_person_approves_the_red_exceptions() { none exceptions_without_approval; }
test_the_rules_have_no_literal_parent_path() {
  if grep -nF '../' "$root/production-line.md"; then fail "no ../ in production-line.md"; fi
}

# The files of the loop have moved once, and nothing else notices an old path in these documents.
wrong_script_paths() {
  local path
  says CLAUDE.md "Where something goes" '`scripts/loop/`'
  says README.md Architecture 'scripts/loop/'
  while read -r path; do
    [[ -e $root/$path ]] || echo "CLAUDE.md: there is no $path"
  done < <(grep -oE '`scripts/[^`]*`' "$root/CLAUDE.md" | tr -d '`')
}
test_the_documents_name_the_files_of_the_loop() { none wrong_script_paths; }

run_tests
