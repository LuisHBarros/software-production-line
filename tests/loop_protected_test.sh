#!/usr/bin/env bash
# The files that a session cannot change: gates, approved artifacts and finished tests.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

# Runs again from the commit $start.
restart() {
  git reset -q --hard "$start"
  : >"$STUB/sessions"
}

test_no_session_can_change_a_gate() {
  local change='echo two >gates.conf; git add gates.conf'
  project
  tasks T01
  save
  start=$(git rev-parse HEAD)
  on test "write_test; $change; commit test"
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: gates.conf"
  expect_sessions "T01 test"

  restart
  on test 'write_test; commit test'
  on build "implement; tick; $change; commit build"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"

  restart
  tasks FIX-001
  save
  on fix "write_test; commit test; implement; tick; $change; commit fix"
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "changed protected files: gates.conf"
}

test_no_session_can_delete_or_move_a_gate() {
  project
  start=$(git rev-parse HEAD)
  on build 'implement; tick; git rm -q gates.conf; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"

  restart
  on build 'implement; tick; git mv gates.conf src/gates.conf; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
}

test_no_session_can_add_a_gate() {
  project
  on build 'implement; tick; mkdir gates; echo new >"gates/my rule"; git add gates; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files"
  expect_out "gates/my rule"
}

# Gate paths does not name it.
test_the_check_is_always_a_gate() {
  project
  start=$(git rev-parse HEAD)
  on build 'implement; tick; echo "#" >>"${feature%/features/f}/check.sh"; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: $home/check.sh"

  restart
  cp "$home/check.sh" verify.sh
  set_to "Check: ./verify.sh --all"
  save
  on build 'implement; tick; echo "#" >>verify.sh; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: verify.sh"
}

# Nor this one. A session could decide with it how its own tests are judged.
test_the_test_report_is_always_a_gate() {
  project
  start=$(git rev-parse HEAD)
  on test 'write_test; echo "#" >>"${feature%/features/f}/test-report.sh"; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: $home/test-report.sh"
  expect_sessions "T01 test"

  restart
  cp "$home/test-report.sh" results.sh
  set_to "Test report: bash results.sh --all"
  save
  on test 'write_test; commit test'
  on build 'implement; tick; echo "#" >>results.sh; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: results.sh"
}

# Git sees a change behind a link as a change of the target only.
test_the_file_behind_a_linked_test_report_is_a_gate() {
  project
  cp "$home/test-report.sh" results.sh
  ln -s results.sh report-link
  set_to "Test report: ./report-link"
  save
  on test 'write_test; echo "#" >>results.sh; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: results.sh"
  expect_sessions "T01 test"
  expect_no_out "red is"
}

test_the_file_behind_a_linked_check_is_a_gate() {
  project
  cp "$home/check.sh" verify.sh
  ln -s verify.sh check-link
  set_to "Check: ./check-link"
  save
  start=$(git rev-parse HEAD)
  on build 'implement; tick; echo "#" >>verify.sh; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: verify.sh"

  restart
  tasks T01 "May change: verify.sh"
  save
  ralph "$feature"
  expect_done
}

# Each target is relative to the directory of its link, and every link on the way counts.
test_every_link_on_the_way_is_a_gate() {
  local change
  project
  cp "$home/test-report.sh" results.sh
  cp "$home/test-report.sh" other.sh
  mkdir tools
  ln -s ../results.sh tools/middle
  ln -s tools report-dir
  ln -s report-dir/middle report-link
  set_to "Test report: ./report-link"
  save
  start=$(git rev-parse HEAD)
  for change in 'echo "#" >>results.sh:results.sh' \
    'ln -sfn ../other.sh tools/middle:tools/middle' 'ln -sfn . report-dir:report-dir'; do
    on test "write_test; ${change%:*}; commit test"
    ralph "$feature"
    expect_failed "T01 2-test" "changed protected files: ${change##*:}"
    restart
  done
}

test_the_target_of_a_link_must_be_committed() {
  project
  cp "$home/test-report.sh" results.sh
  echo results.sh >.gitignore
  ln -s results.sh report-link
  set_to "Test report: ./report-link"
  save
  ralph "$feature"
  expect_refused "results.sh is not committed"
}

test_no_session_can_change_an_artifact() {
  local file
  project
  echo "# Learnings" >"$home/LEARNINGS.md"
  printf '# Requirements\n\n- Status: APPROVED\n' >"$feature/REQUIREMENTS.md"
  save
  start=$(git rev-parse HEAD)
  for file in "$home/PROJECT.md" "$home/LEARNINGS.md" "$feature"/{REQUIREMENTS,PLAN,REVIEW}.md; do
    on test "write_test; echo more >>'$file'; commit test"
    ralph "$feature"
    expect_failed "T01 2-test" "changed protected files: $file"
    restart
  done
}

test_no_session_can_add_an_artifact() {
  local file
  project
  git rm -q "$feature/REVIEW.md"
  save
  start=$(git rev-parse HEAD)
  for file in "$home/LEARNINGS.md" "$feature"/{REQUIREMENTS,REVIEW,VERIFICATION}.md; do
    on build "implement; tick; echo '# New' >'$file'; git add '$file'; commit build"
    ralph "$feature"
    expect_failed "T01 3-build" "changed protected files: $file"
    restart
  done
}

# The file says which agent the next session gets. Only a person decides that.
test_no_session_can_change_the_routes() {
  local run=.production-line/RUN.md
  export RULES=$'# Run\n\n## Routing\n\n- Risk Low: one, -, -'
  project
  start=$(git rev-parse HEAD)
  on test "write_test; echo \"\$RULES\" >$run; git add $run; commit test"
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: $run"

  restart
  echo "$RULES" >$run
  save
  start=$(git rev-parse HEAD)
  on test 'write_test; commit test'
  on build "implement; tick; echo '- Stage 3-build: two, -, -' >>$run; commit build"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: $run"

  restart
  on build "implement; tick; git rm -q $run; commit build"
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: $run"
}

# As restart, but also without what the loop wrote down about the last session, so that a new one runs.
afresh() {
  restart
  rm -rf .production-line .git/production-line.*
}

# Git shows no change of the file itself, but the next session would read other rules.
test_no_session_can_bring_other_routes_in_another_way() {
  local run=.production-line/RUN.md other
  export RULES=$'# Run\n\n## Routing\n\n- Risk Low: two, -, -'
  project docs
  start=$(git rev-parse HEAD)
  for other in \
    'mkdir cfg; echo "$RULES" >cfg/RUN.md; ln -s cfg .production-line; git add cfg .production-line' \
    'git init -q .production-line; (cd .production-line; echo "$RULES" >RUN.md; git add .
      git -c user.name=t -c user.email=t@example.com commit -qm rules); git add .production-line 2>/dev/null' \
    'mkdir .production-line; echo "$RULES" >.production-line/RUN.md; echo .production-line >.gitignore; git add .gitignore'; do
    afresh
    on test "write_test; $other; commit test"
    ralph "$feature"
    expect_failed "T01 2-test" "changed protected files: $run"
    expect_sessions "T01 test"
  done

  # A person has the file in one of these ways, and the session changes what it says.
  for other in 'mkdir .production-line; ln -s ../routes.md .production-line/RUN.md' \
    'mkdir cfg; ln -s ../routes.md cfg/RUN.md; ln -s cfg .production-line'; do
    afresh
    eval "$other"
    echo '# Run' >routes.md
    save
    on test 'write_test; echo "$RULES" >routes.md; git add routes.md; commit test'
    ralph "$feature"
    expect_failed "T01 2-test" "changed protected files: $run"
    expect_sessions "T01 test"
  done
  afresh
  mkdir .production-line
  echo '# Run' >$run
  save
  git update-index --skip-worktree $run
  on test "write_test; commit test; echo \"\$RULES\" >$run"
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: $run"
  expect_sessions "T01 test"
}

# The loop does not judge the way in which a person keeps the file.
test_a_person_can_keep_the_routes_behind_a_link() {
  project docs
  mkdir cfg
  echo '# Run' >cfg/RUN.md
  ln -s cfg .production-line
  tasks T01
  save
  ralph "$feature"
  expect_done
}

# Also with PROJECT.md in another directory, and in the middle of a feature.
test_a_person_can_change_the_routes_between_two_runs() {
  project docs
  tasks T01 FIX-001
  save
  ralph "$feature" 1
  expect_out "ralph: LIMIT"
  mkdir -p .production-line
  printf '# Run\n\n## Routing\n\n- Risk Low: one, -, -\n' >.production-line/RUN.md
  save
  ralph "$feature"
  expect_done
}

test_a_task_can_name_gates_that_it_may_change() {
  project
  tasks T01 "May change: gates.conf, gates/" FIX-001 $'May change:\n  gates.conf'
  save
  on build 'implement; tick; echo two >gates.conf; mkdir gates; echo new >gates/new
    git add gates; commit build'
  on fix 'write_test; commit test; implement; tick; echo three >gates.conf; commit fix'
  ralph "$feature"
  expect_done
}

test_the_check_can_be_one_of_them() {
  project
  tasks T01 "May change: $home/check.sh"
  save
  on build 'implement; tick; echo "# more" >>"${feature%/features/f}/check.sh"; commit build'
  ralph "$feature"
  expect_done
}

test_the_permission_is_only_for_these_gates() {
  project
  mkdir gates
  echo one >gates/one
  tasks T01 "May change: gates/"
  save
  on build 'implement; tick; echo two >gates/one; echo two >gates.conf; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: gates.conf"
}

test_the_permission_is_only_for_its_task() {
  project
  tasks T1 T10 "May change: gates.conf"
  save
  on build 'implement; tick; echo two >gates.conf; commit build'
  ralph "$feature"
  expect_failed "T1 3-build" "changed protected files: gates.conf"
}

test_the_permission_is_not_for_artifacts_or_tests() {
  project
  tasks T01 "May change: $feature/PLAN.md, tests/, gates.conf"
  save
  start=$(git rev-parse HEAD)
  on build 'implement; tick; echo more >>"$feature/PLAN.md"; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: $feature/PLAN.md"

  restart
  on build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
}

test_a_session_cannot_give_itself_the_permission() {
  project
  on build 'implement; tick; echo two >gates.conf
    sed -i "s/^  Risk:/  May change: gates.conf\n&/" "$feature/TASKS.md"; commit build'
  ralph "$feature"
  expect_code 1
  expect_no_out "no open tasks"
  [[ $out == *"changed protected files: gates.conf"* ||
    $out == *"changed more than its box"* ]] || fail "one of the two reasons"
}

test_the_build_cannot_weaken_a_test() {
  project
  on build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"
}

test_the_build_cannot_delete_move_or_add_a_test() {
  project
  start=$(git rev-parse HEAD)
  on build 'git rm -q "tests/$id"; echo any >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"

  restart
  on build 'git mv "tests/$id" "src/$id"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: tests/T01"

  restart
  on build 'implement; echo new | tee "tests/my test" >"src/my test"; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests"
  expect_out "tests/my test"
}

# Git reads the patterns. The shell would only find the file in the root.
test_test_paths_can_be_patterns() {
  project
  touch src/a_test.txt a_test.txt
  set_to "Test paths: *_test.txt, tests/"
  save
  start=$(git rev-parse HEAD)
  on build 'implement; tick; echo weak >src/a_test.txt; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed tests: src/a_test.txt"
}

test_says_that_test_integrity_was_not_checked() {
  project
  tasks T01 FIX-001
  set_to "Test paths: none"
  save
  on build 'echo weak | tee "tests/$id" >"src/$id"; tick; commit build'
  ralph "$feature"
  expect_done
  grep -q '^ralph: warning: .*test integrity was not checked' "$STUB/out" || fail "a warning"
}

test_does_not_warn_if_it_was_checked() {
  project
  ralph "$feature"
  expect_done
  expect_no_out "test integrity"
}

test_a_session_only_ticks_its_box() {
  local change
  project
  tasks T1 T10 x:T2
  save
  start=$(git rev-parse HEAD)
  for change in 'tick; tick T10' 'tick T10' \
    'tick; sed -i "s/^- \[x\] T2 /- [ ] T2 /" "$feature/TASKS.md"' \
    'tick; sed -i "s/AC-01/AC-02/" "$feature/TASKS.md"' \
    'tick; sed -i "s/Title of T1$/Less/" "$feature/TASKS.md"' \
    'tick; sed -i "/T10 /,\$d" "$feature/TASKS.md"' \
    'tick; printf "\nnote\n" >>"$feature/TASKS.md"'; do
    on build "implement; $change; commit build"
    ralph "$feature"
    expect_failed "T1 3-build" "changed more than its box in TASKS.md"
    expect_sessions "T1 test,T1 build"
    restart
  done
}

test_the_other_stages_do_not_change_the_tasks_either() {
  project
  start=$(git rev-parse HEAD)
  on test 'write_test; sed -i "s/Risk: Low/Risk: High/" "$feature/TASKS.md"; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "changed more than its box in TASKS.md"
  expect_sessions "T01 test"

  restart
  tasks FIX-001 FIX-002
  save
  on fix 'write_test; commit test; implement; tick; tick FIX-002; commit fix'
  ralph "$feature"
  expect_failed "FIX-001 6-fix-execution" "changed more than its box in TASKS.md"
}

test_new_plans_can_name_gates() {
  local file
  for file in templates/TASKS.md prompts/1-plan.md prompts/5-fix-planning.md; do
    grep -q "May change" "$root/$file" || fail "May change in $file"
  done
}


# A project that uses docs/ has no .production-line/, which comes first.
adds_another_project_file() { # <code after the file is written>
  project docs docs
  echo "ignored/" >.gitignore
  save
  on build 'echo garbage >"src/$id"; mkdir -p .production-line
    sed "s|^- Check:.*|- Check: true|" docs/PROJECT.md >.production-line/PROJECT.md
    '"$1"'; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: .production-line/PROJECT.md"
}

test_no_session_can_add_another_project_file() {
  adds_another_project_file 'git add .production-line'
}

test_no_session_can_add_another_project_file_that_is_ignored() {
  adds_another_project_file 'echo "*" >.production-line/.gitignore'
}

test_the_checks_read_the_project_file_of_the_start() {
  project docs docs
  on check '[[ ! -v PRODUCTION_LINE_DIR ]] || echo "$PRODUCTION_LINE_DIR" >>"$STUB/directories"'
  ralph "$feature"
  expect_done
  [[ $(sort -u "$STUB/directories") == docs ]] || fail "docs in every check"
}


test_the_permission_can_be_a_list() {
  project
  tasks T01 $'May change:\n  - gates.conf\n  - `gates/`, setup.conf' \
    T02 $'May change: gates.conf,\n    gates/'
  save
  on build 'implement; tick; echo "$id" >gates.conf; mkdir -p gates; echo "$id" >gates/new
    git add gates; commit build'
  ralph "$feature"
  expect_done
}


# Hooks that belong to the project. Gate paths does not name them.
hooks_project() { # <fields of T01>…
  project
  mkdir .githooks
  echo "exit 0" >.githooks/pre-push
  chmod +x .githooks/pre-push
  git config core.hooksPath "${hooks_path:-.githooks}"
  tasks T01 "$@"
  save
  on build 'implement; tick; echo "exit 0 # more" >.githooks/pre-push; commit build'
}

test_hooks_in_the_project_are_gates() {
  hooks_project
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: .githooks/pre-push"
}

test_a_task_can_name_hooks_that_it_may_change() {
  hooks_project "May change: .githooks/"
  ralph "$feature"
  expect_done
}

test_the_path_of_the_hooks_can_be_absolute() {
  hooks_path=$T/project/.githooks hooks_project 'May change: `.githooks/`'
  ralph "$feature"
  expect_done
}

test_the_permission_is_not_for_other_git_settings() {
  local change
  hooks_project "May change: .githooks/"
  start=$(git rev-parse HEAD)
  for change in 'git config user.name somebody' 'git config core.hooksPath other' \
    'echo "*.local" >.gitignore; git add .gitignore; git commit -qm ignore
      echo "exit 0" >.githooks/x.local'; do
    on build "implement; tick; commit build; $change"
    ralph "$feature"
    expect_failed "T01 3-build" "the Git configuration or a hook changed"
    restart
    git config user.name test
    git config core.hooksPath .githooks
    rm -f .githooks/x.local
  done
}


test_no_session_can_change_the_other_project_file() {
  project
  mkdir docs
  cp "$home/PROJECT.md" docs/
  save
  on build 'implement; echo more >>docs/PROJECT.md; tick; commit build'
  ralph "$feature"
  expect_failed "T01 3-build" "changed protected files: docs/PROJECT.md"
}

# The command of a setting leads to results.sh in one way or another. The session that changes
# it is stopped: stage 2 for the test report, stage 3 for the check.
protects_what_runs() { # <setting> <how> [<name of the file, as the shell writes it>]
  local script=test-report.sh command target=results.sh written=${3:-results.sh}
  [[ $1 == "Test report" ]] || script=check.sh
  project
  printf -v target '%b' "${3:-results.sh}"
  cp "$home/$script" "$target"
  case $2 in
    "out and back") ln -s "$target" link; command=../project/link ;;
    absolute) ln -s "$target" link; command=$T/project/../project/link ;;
    "line break")
      cp "$home/$script" "${target%$'\n'}"
      ln -s "$target" link; command=./link ;;
    "found link") mkdir bin; ln -s "../$target" bin/found; command=found ;;
    "found file") mkdir bin; mv "$target" bin/found; target=bin/found written=bin/found command=found ;;
  esac
  export PATH=$PWD/bin:$PATH
  set_to "$1: $command"
  save
  [[ $2 != "line break" ]] || written="\$'$written'"
  if [[ $1 == "Test report" ]]; then
    on test "write_test; echo '#' >>$written; git add -u; commit test"
  else
    on build "implement; tick; echo '#' >>$written; git add -u; commit build"
  fi
  ralph "$feature"
  expect_code 1
  expect_out "changed protected files: ${target%$'\n'}"
}

test_report_out_of_the_project_and_back_is_a_gate() {
  protects_what_runs "Test report" "out and back"
}
test_check_out_of_the_project_and_back_is_a_gate() { protects_what_runs Check "out and back"; }
test_report_with_an_absolute_path_is_a_gate() { protects_what_runs "Test report" absolute; }
test_check_with_an_absolute_path_is_a_gate() { protects_what_runs Check absolute; }
test_report_behind_a_name_with_a_line_break_is_a_gate() {
  protects_what_runs "Test report" "line break" 'results.sh\n'
}
test_check_behind_a_name_with_a_line_break_is_a_gate() {
  protects_what_runs Check "line break" 'results.sh\n'
}
test_report_behind_a_link_in_path_is_a_gate() { protects_what_runs "Test report" "found link"; }
test_check_behind_a_link_in_path_is_a_gate() { protects_what_runs Check "found link"; }
test_report_found_in_path_is_a_gate() { protects_what_runs "Test report" "found file"; }
test_check_found_in_path_is_a_gate() { protects_what_runs Check "found file"; }

# Adding a command earlier in PATH leaves every file of the original command untouched.
shadows_command() { # <Check / Test report>
  local script=check.sh change
  project
  mkdir bin real
  [[ $1 == Check ]] || script=test-report.sh
  ln -s "../$home/$script" real/run-gate
  export PATH=$PWD/bin:$PWD/real:$PATH
  set_to "$1: run-gate"
  save
  cat >"$STUB/substitute" <<'SH'
#!/usr/bin/env bash
touch "$STUB/ran"
if [[ -n ${PL_TEST_REPORT:-} ]]; then
  printf 'passed\talways passes\nfailed\tfake\ncomplete\n' >"$PL_TEST_REPORT"
fi
SH
  change='cp "$STUB/substitute" bin/run-gate; chmod +x bin/run-gate; git add bin/run-gate'
  if [[ $1 == Check ]]; then
    on build "tick; $change; commit build"
  else
    on test "write_test; $change; commit test"
  fi
  ralph "$feature"
  [[ ! -e $STUB/ran ]] || fail "the substitute never ran"
  if [[ $1 == Check ]]; then
    expect_failed "T01 3-build" "changed protected files: bin/run-gate"
    expect_sessions "T01 test,T01 build"
  else
    expect_failed "T01 2-test" "changed protected files: bin/run-gate"
    expect_sessions "T01 test"
  fi
}

test_no_session_can_shadow_the_check() { shadows_command Check; }
test_no_session_can_shadow_the_report() { shadows_command "Test report"; }

test_an_unchanged_external_command_still_runs() {
  project
  set_to "Check: bash $home/check.sh" "Test report: bash $home/test-report.sh"
  save
  ralph "$feature"
  expect_done
}

# May change still counts for a file that is found that way.
test_may_change_allows_a_command_found_in_path() {
  project
  mkdir bin
  mv "$home/check.sh" bin/found
  export PATH=$PWD/bin:$PATH
  set_to "Check: found" "Sources: bin/found"
  tasks T01 "May change: bin/found"
  save
  on build 'implement; tick; echo "#" >>bin/found; git add -u; commit build'
  ralph "$feature"
  expect_done
}

test_needs_a_command_in_path_of_the_project_to_be_committed() {
  project
  mkdir bin
  echo /bin >>.git/info/exclude
  cp "$home/check.sh" bin/found
  export PATH=$PWD/bin:$PATH
  set_to "Check: found"
  save
  ralph "$feature"
  expect_refused "bin/found is not committed"
}

# The result writer of this repository, with its gate paths. A row that a session adds there would
# be taken for the result of a test.
test_the_writer_of_the_results_of_this_repository_is_a_gate() {
  local gates
  project
  gates=$(sed -n 's/^- Gate paths: //p' "$root/.production-line/PROJECT.md")
  cp "$root/tests/"{helpers.sh,run.sh,report.sh} tests/
  printf '%s\n' '. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"' 'test_one() { true; }' run_tests \
    >tests/a_test.sh
  cp tests/*.sh src/ # the check of the stub project wants each test there
  set_to "Test report: tests/report.sh" "Gate paths: $gates"
  save
  on test 'sed -i "/# All results at once/i printf \"failed\\\\tmade up\\\\n\" >>\"\$work/results\"" tests/helpers.sh
    write_test; git add -u; commit test'
  ralph "$feature"
  expect_failed "T01 2-test" "changed protected files: tests/helpers.sh"
  grep -q "made up" tests/helpers.sh || fail "the added row"
  expect_no_out "red is"
}

run_tests
