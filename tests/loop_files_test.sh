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

# An empty repository that can commit.
own_repository() {
  repository
  git config user.name test
  git config user.email test@example.com
  git config commit.gpgsign false
}

test_lists_keep_unusual_paths() {
  local odd=$'a line\nbreak'
  need git.sh
  own_repository
  git commit -q --allow-empty -m before
  mkdir "two words"
  touch "two words/x y" "$odd" plain other
  git add -A
  git commit -qm files
  with git.sh 'list_committed HEAD "two words" "$1" plain
    [[ ${#files[@]} == 3 ]]
    except plain "$1"
    printf "<%s>" "${files[@]}"
    list_committed HEAD
    [[ ${#files[@]} == 0 ]]' "$odd"
  expect_code 0
  [[ $out == "<two words/x y>" ]] || fail "only the path that is left"
}

test_reads_the_boxes_of_the_tasks() {
  printf '%s\n' "- [x] T01 — One" "- [ ] T10 — Ten" "- [ ] T02 — Two" \
    "- [x] FIX-001 — Fix" >"$T/some tasks"
  with tasks.sh 'tasks=$1
    is_ticked T01
    is_ticked FIX-001
    ! is_ticked T02
    ! is_ticked T1
    next_task' "$T/some tasks"
  expect_code 0
  [[ $out == T10 ]] || fail "the first open task"
  printf '%s\n' "- [x] T01 — One" >"$T/some tasks"
  with tasks.sh 'tasks=$1; next_task' "$T/some tasks"
  expect_code 0
  [[ -z $out ]] || fail "no open task"
}

test_replaces_links() {
  mkdir -p "$T/a & b/skills/one"
  printf '%s\n' "---" "name: x" "---" "" "Use [one](../skills/one/SKILL.md), then" \
    "[the check](../run me.sh). [Web](https://example.com)." >"$T/a & b/skills/text.md"
  with prompt.sh 'with_links "$1"' "$T/a & b/skills/text.md"
  expect_code 0
  [[ $out == "Use one (below), then"$'\n'"[the check]($T/a & b/run me.sh). [Web](https://example.com)." ]] ||
    fail "a skill below, an absolute path, and the link to the web"
}

test_a_commit_may_tick_only_the_box_of_its_task() {
  need commits.sh
  own_repository
  printf '%s\n' "- [ ] T01 — One" "- [ ] T02 — Two" >TASKS.md
  git add -A
  git commit -qm before
  sed -i 's/^- \[ \] T01/- [x] T01/' TASKS.md
  git commit -qam tick
  with commits.sh 'tasks=TASKS.md; check_box HEAD T01 3-build; echo accepted'
  expect_code 0
  expect_out accepted
  with commits.sh 'tasks=TASKS.md; check_box HEAD T02 3-build; echo accepted'
  expect_code 1
  expect_out "changed more than its box in TASKS.md"
  expect_no_out accepted
}

# The next run, also one of an older version, reads this file.
test_the_state_keeps_its_values_and_its_format() {
  with session.sh 'state=$1
    session=("task=T01" "before=old" "untracked=two  words" "untracked= a=b ")
    replace_recorded before "new value "
    save_session
    session=()
    mapfile -d "" -t session <"$state"
    printf "<%s>" "$(recorded before)" "$(recorded untracked)" "$(recorded missing)"' "$T/my state"
  expect_code 0
  [[ $out == "<new value ><two  words"$'\n'" a=b ><>" ]] || fail "the values as they were"
  printf '%s\0' "task=T01" "untracked=two  words" "untracked= a=b " "before=new value " |
    cmp - "$T/my state" || fail "every entry ends with a null byte"
  [[ ! -e "$T/my state.new" ]] || fail "no temporary file"
}

test_knows_if_only_earlier_tests_failed() {
  local before=$'passed\tone\npassed\ttwo words\ncomplete'
  local question='only_earlier_tests_failed "$1" "$2"'
  with verdict.sh "$question" "$before" $'passed\tone\nfailed\ttwo words\ncomplete'
  expect_code 0
  with verdict.sh "$question" "$before" $'failed\tone\nfailed\ttwo\ncomplete'
  expect_code 1
  with verdict.sh "$question" "$before" "$before"
  expect_code 1
}

test_lists_every_link_on_the_way() {
  need checks.sh
  mkdir "$T/in" "$T/out"
  cd "$T/in"
  mkdir "real files"
  touch "real files/check" "$T/out/tool"
  ln -s "real files" files
  ln -s files/check second
  ln -s ../in/second first
  ln -s "$T/out/tool" away
  with checks.sh 'list_way first
    printf "<%s>" "${files[@]}"
    echo
    list_way ./away
    printf "<%s>" "${files[@]}"'
  expect_code 0
  [[ $out == "<first><second><files><real files/check>"$'\n'"<away>" ]] ||
    fail "every link in the project, and the file at the end"
}

test_ralph_has_only_the_arguments_and_the_flow() {
  local functions
  need start.sh recovery.sh
  functions=$(sed -nE 's/^[[:space:]]*(function )?([a-z_]+) ?\(\).*/\2/p' "$root/scripts/ralph.sh" |
    sort | paste -sd' ')
  [[ $functions == "main read_arguments run_task usage" ]] || fail "four functions, not: $functions"
}

# Moves the declaration of a shared variable to another file of the loop, in a copy.
move_declaration() { # <copy> <variable> <from> <to>
  local line
  mkdir "$1"
  cp -R "$root/scripts" "$1"
  line=$(grep "^$2=" "$1/scripts/loop/$3") || fail "$2 declared in $3"
  sed -i "/^$2=/d" "$1/scripts/loop/$3"
  printf '%s\n' "$line" >>"$1/scripts/loop/$4"
}

test_checks_where_shared_variables_are_declared() {
  local check=$root/.production-line/check-loop-variables.sh
  [[ -x $check ]] || fail "the check ${check##*/}"
  run "$check"
  expect_code 0

  move_declaration "$T/array" commits session.sh verdict.sh
  run "$check" "$T/array"
  expect_code 1
  expect_out "commits is declared in verdict.sh, but session.sh below it reads it"

  move_declaration "$T/test" ending end.sh process.sh
  run "$check" "$T/test"
  expect_code 1
  expect_out "ending is declared in process.sh, but end.sh below it reads it"
}

# A chain of two files of its own, to check one form of a declaration or a read.
small_chain() { # <copy> <line of the upper file> <text of the lower file>
  mkdir -p "$1/scripts/loop"
  printf '%s\n' '#!/usr/bin/env bash' "$2" '. "loop/a.sh"' >"$1/scripts/ralph.sh"
  printf '%s\n' "$3" >"$1/scripts/loop/a.sh"
}

test_checks_the_other_forms_of_shared_variables() {
  local check=$root/.production-line/check-loop-variables.sh i
  # A declaration and the code that reads v below it.
  local reported=(
    'v=' 'f() { [[ v -gt 0 ]]; }'
    'v=' 'f() { local s=x; echo "${s:v}"; }'
    'v=' 'f() { local s=x; echo "${s:0:v}"; }'
    'v=' 'f() { let v+1; }'
    'w= v=' 'f() { echo "$v"; }'
    'declare -a v' 'f() { echo "${v[@]}"; }'
  )
  local accepted=(
    'v=' 'f() { declare v=1; echo "$v"; }'
    'v=' $'f() {\n  local w=1 \\\n    v=2\n  echo "$v$w"\n}'
    'v=' 'f() { local s=; echo "${s:-v}${s:=v}"; }'
  )
  for ((i = 0; i < ${#reported[@]}; i += 2)); do
    small_chain "$T/reported$i" "${reported[i]}" "${reported[i + 1]}"
    run "$check" "$T/reported$i"
    expect_code 1
    expect_out "v is declared in ralph.sh, but a.sh below it reads it"
  done
  for ((i = 0; i < ${#accepted[@]}; i += 2)); do
    small_chain "$T/accepted$i" "${accepted[i]}" "${accepted[i + 1]}"
    run "$check" "$T/accepted$i"
    expect_code 0
  done
}

test_reads_the_test_paths() {
  with start.sh 'read_test_paths "tests/, *_test.go ,my data/"
    printf "<%s>" "${tests[@]}"
    read_test_paths none
    echo " ${#tests[@]}"'
  expect_code 0
  [[ $out == "<tests/><*_test.go><my data/> 0" ]] || fail "three paths, then none"
}

run_tests
