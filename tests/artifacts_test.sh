#!/usr/bin/env bash
# scripts/artifacts.sh. Every test breaks one thing in a complete set that is valid.
# shellcheck disable=SC2016 # $ is the last line for sed
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

artifacts() { run "$root/scripts/artifacts.sh" "$@"; }

# A complete set in the project directory $1, with its features in $2. Afterwards $project,
# $learnings, $requirements, $plan, $tasks, $review and $verification are the files, $f the feature.
artifact_set() {
  repository
  project_md "$1" "Features: $2"
  f=$2/f
  project=$1/PROJECT.md learnings=$1/LEARNINGS.md requirements=$f/REQUIREMENTS.md
  plan=$f/PLAN.md tasks=$f/TASKS.md review=$f/REVIEW.md verification=$f/VERIFICATION.md
  mkdir -p "$f" "$2/g"

  cat >"$requirements" <<'MD'
# Requirements — transfers

- Status: APPROVED

## Request

> Move money between two accounts.
>
> - Status: whatever the person writes here
> - AC-01: no criterion

## Acceptance Criteria

- AC-01: A transfer debits one account and credits the other.
- AC-02: A repeated request changes nothing.
MD

  cat >"$plan" <<'MD'
# Transfers

- Status: APPROVED

## Acceptance Criteria

- AC-01: A transfer debits one account and credits the other.
- AC-02: A repeated request changes nothing.

## Alternatives Considered

A cache in memory: simpler, but a restart loses it (AC-02).
MD

  cat >"$tasks" <<'MD'
# Tasks — f

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it. -->

## Implementation

- [x] T01 — Move the money

  Requirements: AC-01
  Depends on: none
  Risk: High
  Red exceptions: none

  Expected behavior:
  - Both balances change.
  - [x] A closed box that is not a task

- [ ] T02 — Refuse a repeated request

  Requirements: AC-01, AC-02
  Depends on: T01
  Risk: Low
  Red exceptions:
  - transfer_test.sh refuses a repeated key, also later
  - Store<Key> keeps the first result

- [ ] T03 — Report the result

  Requirements:

  AC-02
  Depends on:
  T01, T02

## Review fixes

- [ ] FIX-001 — Use one transaction

  Finding: R-001
  Severity: P1
  Red exceptions: none

  Regression test:
  The credit fails after the debit.

- [x] FIX-002 — Answer 400 without a key

  Finding:
  R-002
  Severity: P2
MD

  cat >"$review" <<'MD'
# Review — f

## Findings

### R-001 — The balances change in two transactions

- Severity: P1
- Decision: APPROVED

**Problem** — A failed credit keeps the debit.

## R-002 — A request without a key is accepted

- Severity: P2
- Decision: APPROVED

### R-003 — The name is too long

- Severity: P3
- Decision: REJECTED

### R-004 — The log has no amount

- Severity: P3
- Decision: DEFERRED

### R-005 — The timeout is not tested

- Severity: P3
- Decision: PENDING

### R-006 — Amounts have no type of their own

- Severity: P3
- Decision: APPROVED
- Leads to: learning

## Recommendation

REQUEST_CHANGES — see R-001.
MD

  cat >"$verification" <<'MD'
# Verification — f

## R-001 — The balances change in two transactions

Status: RESOLVED

Evidence:
- The test fails without the fix, which R-001 asked for.

## R-002 — A request without a key is accepted

Status: PARTIALLY_RESOLVED

## New defects

None.
MD

  cat >"$2/g/REVIEW.md" <<'MD'
# Review — g

### R-001 — An error is ignored

- Severity: P2
- Decision: APPROVED
MD

  cat >"$learnings" <<'MD'
# Engineering Learnings

## L-001 — Errors that nobody reads

- Category: Errors
- Status: ENFORCED
- Occurrences: 2
- Severity: Medium
- Prevention: lint rule
- Mechanism: unread-error
- Enforcement commit: 0123456789abcdef0123456789abcdef01234567

### Evidence

- f/R-001
- g/R-001

### Verification

- The rule reports the code of f/R-001.

## L-002 — Requests without a key

- Category: API
- Status: PROPOSED
- Occurrences: 1
- Severity: Low
- Prevention: test
- Mechanism: none
- Enforcement commit: none

### Evidence

- f/R-002

### Verification

- none

## Without a learning

- g/R-002: a typing mistake, and the compiler reports it now
MD
}

valid_set() { artifact_set .production-line .production-line/features; }

# change <file> <sed arguments…>, and it has to change something.
change() {
  cp "$1" "$T/before"
  sed -i "${@:2}" "$1"
  ! cmp -s "$1" "$T/before" || fail "the test changes $1"
}

# The number of the last line of the file $1 that has the text $2.
line() { grep -nF -- "$2" "$1" | tail -n 1 | cut -d: -f1; }

expect_valid() {
  expect_code 0
  [[ -z $out ]] || fail "no output"
}

# expect_problem <file> <first line>[-<last line>] <word>: a message about one of these
# lines has the word. Every line of the output must be a message.
expect_problem() {
  local file=$1 first=${2%-*} last=${2#*-} message number found=
  expect_code 1
  while IFS= read -r message; do
    [[ $message =~ ^[^:]+:([0-9]+):\ . ]] || fail "file:line: message, not: $message"
    number=${BASH_REMATCH[1]}
    [[ $message == "$file:"* ]] && ((number >= first && number <= last)) &&
      grep -qiF -- "$3" <<<"${message#"$file:$number: "}" && found=1
  done <<<"$out"
  [[ $found ]] || fail "$file:$2: … $3"
}

# --- What is valid

test_accepts_a_complete_set() {
  valid_set
  artifacts "$f"
  expect_valid
  artifacts "$f/"
  expect_valid
  artifacts
  expect_valid
}

test_accepts_a_complete_set_in_docs() {
  artifact_set docs docs
  artifacts docs/f
  expect_valid
}

test_accepts_a_proposed_project_and_plan() {
  valid_set
  change "$project" 's/^- Status: .*/- Status: PROPOSED/'
  change "$plan" 's/^- Status: .*/- Status: PROPOSED/'
  artifacts "$f"
  expect_valid
}

# A person rejects these two. PROJECT.md is only corrected until it is right.
test_accepts_rejected_requirements_and_a_rejected_plan() {
  valid_set
  change "$requirements" 's/^- Status: .*/- Status: REJECTED/'
  change "$plan" 's/^- Status: .*/- Status: REJECTED/'
  artifacts "$f"
  expect_valid
  change "$project" 's/^- Status: .*/- Status: REJECTED/'
  artifacts "$f"
  expect_problem "$project" "$(line "$project" "- Status:")" "use PROPOSED or APPROVED"
}

test_accepts_every_status_of_a_learning() {
  local status
  valid_set
  for status in APPROVED REJECTED DEFERRED; do
    change "$learnings" "s/^- Status: [^E].*/- Status: $status/"
    artifacts
    expect_valid
  done
}

test_accepts_every_status_of_a_verification() {
  local status
  valid_set
  for status in UNRESOLVED INVALID BLOCKED; do
    change "$verification" "0,/^Status: .*/s//Status: $status/"
    artifacts "$f"
    expect_valid
  done
}

test_accepts_the_files_that_exist_so_far() {
  valid_set
  rm "$learnings" "$verification" "$review"
  change "$tasks" '/^## Review fixes/,$d'
  artifacts "$f"
  expect_valid
  rm "$tasks"
  artifacts "$f"
  expect_valid
}

test_accepts_a_directory_with_only_a_review() {
  valid_set
  artifacts "${f%/f}/g"
  expect_valid
}

test_accepts_a_fix_without_a_regression_test_that_says_why() {
  valid_set
  change "$tasks" 's/^  The credit fails after.*/  none — only a comment changes/'
  artifacts "$f"
  expect_valid
  change "$tasks" -e 's/^  Regression test:$/  Regression test: none — only a comment changes/' \
    -e '/^  none — /d'
  artifacts "$f"
  expect_valid
}

# --- PROJECT.md, always checked

test_rejects_an_unknown_status_of_the_project() {
  valid_set
  change "$project" 's/^- Status: .*/- Status: DONE/'
  artifacts
  expect_problem "$project" "$(line "$project" "- Status:")" DONE
}

test_rejects_a_missing_setting() {
  local key
  valid_set
  cp "$project" "$T/project"
  for key in Status "Discovered at" Check "Test report" "Base branch" "Test paths" "Gate paths" \
    "Allowed commands" Sources Features Learnings; do
    cp "$T/project" "$project"
    change "$project" "/^- $key:/d"
    artifacts
    expect_problem "$project" 0-99 "$key"
  done
}

test_rejects_a_setting_with_a_placeholder() {
  valid_set
  change "$project" 's/^- Gate paths: .*/- Gate paths: <paths>/'
  artifacts "$f"
  expect_problem "$project" "$(line "$project" "- Gate paths:")" "Gate paths"
}

test_fails_without_a_project_file() {
  repository
  artifacts
  [[ $code != 0 ]] || fail "an exit code that is not 0"
  expect_out "no PROJECT.md"
}

test_fails_without_the_feature_directory() {
  valid_set
  artifacts .production-line/features/typo
  [[ $code != 0 ]] || fail "an exit code that is not 0"
  expect_out .production-line/features/typo
}

# --- LEARNINGS.md, always checked

test_checks_the_learnings_without_a_feature() {
  valid_set
  change "$learnings" 's/^- Status: PROPOSED/- Status: DONE/'
  change "$tasks" 's/T01 —/T02 —/'
  artifacts
  expect_problem "$learnings" "$(line "$learnings" "- Status:")" DONE
  [[ $out != *TASKS.md* ]] || fail "only the files of the project are checked"
}

test_finds_the_learnings_with_the_setting() {
  valid_set
  mv "$learnings" lessons.md
  change "$project" 's/^- Learnings: .*/- Learnings: lessons.md/'
  change lessons.md 's/^- Status: PROPOSED/- Status: DONE/'
  artifacts
  expect_problem lessons.md "$(line lessons.md "- Status:")" DONE
}

test_rejects_a_duplicate_learning() {
  valid_set
  change "$learnings" 's/^## L-002/## L-001/'
  artifacts "$f"
  expect_problem "$learnings" "$(line "$learnings" "## L-001")" L-001
}

test_rejects_a_finding_cited_twice_in_a_learning() {
  valid_set
  change "$learnings" 's|^- g/R-001|- f/R-001|'
  artifacts "$f"
  expect_problem "$learnings" "$(line "$learnings" "- f/R-001")" f/R-001
}

test_rejects_a_finding_cited_by_two_learnings() {
  valid_set
  change "$learnings" 's|^- f/R-002|- g/R-001|'
  artifacts "$f"
  expect_problem "$learnings" "$(line "$learnings" "- g/R-001")" g/R-001
}

test_rejects_a_cited_finding_that_is_also_without_a_learning() {
  valid_set
  change "$learnings" 's|^- g/R-002:|- g/R-001:|'
  artifacts
  expect_problem "$learnings" "$(line "$learnings" "- g/R-001:")" g/R-001
  # Also if the section comes first.
  change "$learnings" -e '/^## Without a learning/,$d' \
    -e 's|^## L-001|## Without a learning\n\n- g/R-001: once\n\n&|'
  artifacts
  expect_problem "$learnings" "$(line "$learnings" "- g/R-001")" g/R-001
}

test_rejects_a_finding_twice_without_a_learning() {
  valid_set
  change "$learnings" '$a - g/R-002: once more'
  artifacts
  expect_problem "$learnings" "$(line "$learnings" "- g/R-002")" g/R-002
}

test_rejects_wrong_occurrences() {
  local n
  valid_set
  for n in 3 1; do
    change "$learnings" "/^## L-001/,/^## L-002/s/^- Occurrences: .*/- Occurrences: $n/"
    artifacts "$f"
    expect_problem_in_enforced Occurrences
  done
}

# In L-001. Any line of it will do: there may be no line for what is missing.
expect_problem_in_enforced() {
  expect_problem "$learnings" \
    "$(line "$learnings" "## L-001")-$(($(line "$learnings" "## L-002") - 1))" "$1"
}

test_rejects_enforced_without_a_mechanism() {
  valid_set
  change "$learnings" 's/^- Mechanism: unread-error/- Mechanism:/'
  artifacts "$f"
  expect_problem_in_enforced mechanism
  change "$learnings" '0,/^- Mechanism:/{/^- Mechanism:/d}'
  artifacts "$f"
  expect_problem_in_enforced mechanism
}

test_rejects_enforced_without_a_commit() {
  valid_set
  change "$learnings" 's/^- Enforcement commit: 0.*/- Enforcement commit: none/'
  artifacts "$f"
  expect_problem_in_enforced commit
  change "$learnings" '0,/^- Enforcement commit:/{/^- Enforcement commit:/d}'
  artifacts "$f"
  expect_problem_in_enforced commit
}

test_rejects_enforced_without_a_verification() {
  valid_set
  change "$learnings" '/^- The rule reports/d'
  artifacts "$f"
  expect_problem_in_enforced verification
  change "$learnings" '0,/^### Verification/{/^### Verification/d}'
  artifacts "$f"
  expect_problem_in_enforced verification
}

# --- REQUIREMENTS.md

test_rejects_an_unknown_status_of_the_requirements() {
  valid_set
  change "$requirements" 's/^- Status: .*/- Status: DEFERRED/'
  artifacts "$f"
  expect_problem "$requirements" 3 "unknown Status DEFERRED: use PROPOSED, APPROVED or REJECTED"
}

test_rejects_requirements_without_a_status() {
  valid_set
  change "$requirements" '/^- Status:/d'
  artifacts "$f"
  expect_problem "$requirements" 1 "Status is missing"
}

test_rejects_a_duplicate_criterion_of_the_requirements() {
  valid_set
  change "$requirements" 's/^- AC-02:/- AC-01:/'
  artifacts "$f"
  expect_problem "$requirements" "$(line "$requirements" "- AC-01:")" "AC-01 is already on line 14"
}

# --- PLAN.md

test_rejects_an_unknown_status_of_the_plan() {
  valid_set
  change "$plan" 's/^- Status: .*/- Status: DRAFT/'
  artifacts "$f"
  expect_problem "$plan" "$(line "$plan" "- Status:")" "DRAFT: use PROPOSED, APPROVED or REJECTED"
}

test_rejects_a_plan_without_a_status() {
  valid_set
  change "$plan" '/^- Status:/d'
  artifacts "$f"
  expect_problem "$plan" 0-99 Status
}

test_rejects_a_duplicate_criterion() {
  valid_set
  change "$plan" 's/^- AC-02:/- AC-01:/'
  artifacts "$f"
  expect_problem "$plan" "$(line "$plan" "- AC-01:")" AC-01
}

# --- TASKS.md

test_rejects_a_duplicate_task() {
  valid_set
  change "$tasks" 's/^- \[ \] T03/- [ ] T02/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "] T02")" T02
}

test_rejects_a_duplicate_fix() {
  valid_set
  change "$tasks" 's/FIX-002/FIX-001/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "] FIX-001")" FIX-001
}

test_rejects_an_open_box_that_is_not_a_task() {
  local box
  valid_set
  for box in '- [ ] **T04 (high).** Bold' '- [ ] Something else' '  - [ ] T04 — Indented' \
    '- [ ] T04' '* [ ] T04 — Another bullet' '- [ ] AC-04 — Another ID'; do
    printf '\n%s\n' "$box" >>"$tasks"
    artifacts "$f"
    expect_problem "$tasks" "$(line "$tasks" "$box")" task
    change "$tasks" '$d'
  done
}

test_rejects_an_unknown_dependency() {
  valid_set
  change "$tasks" 's/^  Depends on: T01/  Depends on: T01, T09/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "Depends on: T01, T09")" T09
}

test_rejects_an_unknown_dependency_on_the_next_line() {
  local n
  valid_set
  change "$tasks" 's/^  T01, T02/  T01, T09/'
  artifacts "$f"
  n=$(line "$tasks" "T01, T09")
  expect_problem "$tasks" "$((n - 1))-$n" T09
}

test_rejects_an_unknown_criterion() {
  valid_set
  change "$tasks" 's/AC-01, AC-02/AC-01, AC-09/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" AC-09)" AC-09
}

test_rejects_an_unknown_finding() {
  valid_set
  change "$tasks" 's/Finding: R-001/Finding: R-009/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" R-009)" R-009
}

test_rejects_an_unknown_finding_on_the_next_line() {
  local n
  valid_set
  change "$tasks" 's/^  R-002/  R-009/'
  artifacts "$f"
  n=$(line "$tasks" R-009)
  expect_problem "$tasks" "$((n - 1))-$n" R-009
}

test_rejects_a_finding_without_a_review() {
  valid_set
  rm "$review" "$verification"
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "Finding: R-001")" R-001
}

test_rejects_a_fix_without_a_regression_test_that_does_not_say_why() {
  local value n
  valid_set
  cp "$tasks" "$T/tasks"
  for value in 'none' 'none —' 'none — <reason>' 'None' 'none, it is trivial'; do
    cp "$T/tasks" "$tasks"
    change "$tasks" "s/^  The credit fails after.*/\\n  $value/"
    artifacts "$f"
    n=$(line "$tasks" "  $value")
    expect_problem "$tasks" "$((n - 2))-$n" reason
    change "$tasks" -e "s/^  Regression test:\$/  Regression test: $value/" -e "${n}d"
    artifacts "$f"
    expect_problem "$tasks" "$(line "$tasks" "Regression test: $value")" reason
  done
}

# The complete set has the valid forms: none, a list, and tasks without the field.
test_rejects_a_placeholder_in_the_red_exceptions() {
  local id
  valid_set
  cp "$tasks" "$T/tasks"
  for id in T01 FIX-001; do
    cp "$T/tasks" "$tasks"
    change "$tasks" "/ $id —/,/Red exceptions:/s/exceptions: none/exceptions: <test IDs, or none>/"
    artifacts "$f"
    expect_problem "$tasks" "$(line "$tasks" "Red exceptions: <")" "Red exceptions"
  done
}

test_rejects_a_placeholder_in_the_list_of_red_exceptions() {
  local item n
  valid_set
  cp "$tasks" "$T/tasks"
  for item in 'transfer_test.sh refuses' 'Store<Key> keeps'; do
    cp "$T/tasks" "$tasks"
    change "$tasks" "s/^  - $item.*/  - <test ID>/"
    artifacts "$f"
    n=$(line "$tasks" "  - <test ID>")
    expect_problem "$tasks" "$((n - 2))-$n" "Red exceptions"
  done
}

test_rejects_a_malformed_route_of_a_task() {
  local value
  valid_set
  change "$tasks" 's/^  Risk: Low/&\n  Route: one, -, high; two, big[1m], -/'
  artifacts "$f"
  expect_valid
  for value in '' one 'one, big' '-, big, high' 'one, big, high;' 'one, very big, high' \
    '<tool>, <model>, <effort>' '..\/one, big, high'; do
    change "$tasks" "s/^  Route: .*/  Route: $value/"
    artifacts "$f"
    expect_problem "$tasks" "$(line "$tasks" "  Route:")" "T02 has a malformed route"
  done
}

test_rejects_a_second_route_of_a_task() {
  valid_set
  change "$tasks" 's/^  Severity: P1/&\n  Route: one, big, high\n  Risk: Low\n  Route: one, big, high/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "  Route:")" "FIX-001 is already on line"
}

# --- RUN.md, always checked. The Go tests of spl/internal/route compare every message with spl.

# run_file <rule>…: a RUN.md with these rules, from line 3 on. It has to be valid.
run_file() {
  valid_set
  printf '%s\n' "## Routing" "" "$@" >"$run"
  artifacts
  expect_valid
}

run=.production-line/RUN.md

test_rejects_an_unknown_stage_of_a_rule() {
  run_file "- Stage 4-review: one, big, high"
  change "$run" 's/4-review/4-revue/'
  artifacts
  expect_problem "$run" 3 "unknown stage 4-revue"
}

test_rejects_an_unknown_risk_of_a_rule() {
  run_file "- Risk High: one, big, high"
  change "$run" 's/High/Critical/'
  artifacts
  expect_problem "$run" 3 "unknown risk Critical"
}

test_rejects_an_unknown_rule() {
  run_file "- Planning: one, big, high"
  change "$run" 's/Planning/Default/'
  artifacts
  expect_problem "$run" 3 "unknown rule Default"
}

test_rejects_a_rule_twice() {
  run_file "- Risk High: one, big, high" "- Risk Low: one, big, high"
  change "$run" 's/Low/High/'
  artifacts "$f"
  expect_problem "$run" 4 "Risk High is already on line 3"
}

test_rejects_a_malformed_route_of_a_rule() {
  run_file "- Risk High: one, big, high; two, -, -"
  change "$run" 's/two, -, -/two/'
  artifacts
  expect_problem "$run" 3 "Risk High has a malformed route"
}

test_rejects_a_line_that_is_no_rule() {
  run_file "- Risk High: one, big, high" "<!-- - Risk Low: one -->"
  change "$run" 's/^<!-- - Risk Low: one -->/  ; two, big, high/'
  artifacts
  expect_problem "$run" 4 "not a rule"
}

test_rejects_two_routes_for_one_conversation() {
  run_file "- Stage 0-requirements: one, big, high" "- Stage 1-plan: one,big,high"
  change "$run" 's/one,big,high/one, big, low/'
  artifacts
  expect_problem "$run" 4 "Stage 0-requirements on line 3"
  change "$run" 4d
  artifacts
  expect_problem "$run" 3 "no Stage 1-plan"
}

# --- REVIEW.md and VERIFICATION.md

# The two levels of headings count as the same.
test_rejects_a_duplicate_finding() {
  valid_set
  change "$review" 's/^### R-003/### R-002/'
  artifacts "$f"
  expect_problem "$review" "$(line "$review" "# R-002")" R-002
}

test_rejects_an_unknown_decision() {
  valid_set
  change "$review" 's/^- Decision: REJECTED/- Decision: ACCEPTED/'
  artifacts "$f"
  expect_problem "$review" "$(line "$review" ACCEPTED)" ACCEPTED
}

test_rejects_a_finding_without_a_decision() {
  local n
  valid_set
  change "$review" '/^- Decision: REJECTED/d'
  artifacts "$f"
  n=$(line "$review" "# R-003")
  expect_problem "$review" "$n-$((n + 4))" Decision
}

test_rejects_an_unknown_value_of_leads_to() {
  local value
  valid_set
  for value in ' task' ''; do
    change "$review" "s/^- Leads to:.*/- Leads to:$value/"
    artifacts "$f"
    expect_problem "$review" "$(line "$review" "- Leads to:")" "Leads to"
  done
}

test_rejects_a_fix_of_a_finding_that_leads_to_a_learning() {
  local n
  valid_set
  change "$tasks" 's/Finding: R-001/Finding: R-001, R-006/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" R-006)" R-006
  change "$tasks" -e 's/Finding: R-001, R-006/Finding: R-001/' -e 's/^  R-002/  R-006/'
  artifacts "$f"
  n=$(line "$tasks" R-006)
  expect_problem "$tasks" "$((n - 1))-$n" R-006
}

test_rejects_a_verification_of_an_unknown_finding() {
  valid_set
  change "$verification" 's/^## R-002/## R-009/'
  artifacts "$f"
  expect_problem "$verification" "$(line "$verification" "## R-009")" R-009
}

test_rejects_an_unknown_status_of_a_verification() {
  valid_set
  change "$verification" 's/^Status: RESOLVED/Status: FIXED/'
  artifacts "$f"
  expect_problem "$verification" "$(line "$verification" "Status: FIXED")" FIXED
}

test_rejects_a_verification_without_a_status() {
  local n
  valid_set
  change "$verification" '/^Status: RESOLVED/d'
  artifacts "$f"
  n=$(line "$verification" "## R-001")
  expect_problem "$verification" "$n-$((n + 6))" Status
}

# --- The report

test_reports_every_problem() {
  valid_set
  change "$learnings" 's/^- Occurrences: 2/- Occurrences: 5/'
  change "$tasks" -e 's/AC-01, AC-02/AC-08, AC-09/' -e 's/Finding: R-001/Finding: R-009/'
  change "$review" 's/^- Decision: PENDING/- Decision: LATER/'
  artifacts "$f"
  expect_problem "$learnings" "$(line "$learnings" "- Occurrences: 5")" Occurrences
  expect_problem "$tasks" "$(line "$tasks" AC-08)" AC-08
  expect_problem "$tasks" "$(line "$tasks" AC-09)" AC-09
  expect_problem "$tasks" "$(line "$tasks" R-009)" R-009
  expect_problem "$review" "$(line "$review" LATER)" LATER
}


# A field goes on up to the next field, heading or empty line.
test_accepts_fields_of_several_lines() {
  valid_set
  change "$tasks" 's/^  T01, T02$/  - T01\n  - `T02`,\n    because of its table/'
  change "$tasks" 's/^  Finding: R-001$/  Finding: `R-001`,\n    R-002/'
  artifacts "$f"
  expect_valid
}

test_checks_every_line_of_a_field() {
  valid_set
  change "$tasks" 's/^  T01, T02$/  - T01\n  - T08/'
  change "$tasks" 's/^  Finding: R-001$/  Finding: R-001,\n    R-009/'
  change "$tasks" 's/^  Requirements: AC-01, AC-02$/  Requirements: AC-01,\n    AC-07/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" "  - T08")" T08
  expect_problem "$tasks" "$(line "$tasks" "    R-009")" R-009
  expect_problem "$tasks" "$(line "$tasks" "    AC-07")" AC-07
}

test_a_field_ends_at_an_empty_line() {
  valid_set
  change "$tasks" 's/^  Depends on: T01$/  Depends on: T01\n\n  See also T09./'
  artifacts "$f"
  expect_valid
}

test_reads_the_reason_for_no_test_without_backticks() {
  valid_set
  change "$tasks" 's/^  The credit fails after the debit\.$/  `none`/'
  artifacts "$f"
  expect_problem "$tasks" "$(line "$tasks" '  `none`')" reason
}

run_tests
