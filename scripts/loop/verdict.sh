# shellcheck shell=bash
# scripts/loop/verdict.sh
# The red of a task: if its tests ran and failed for the right reason, before the code.

# shellcheck source=session.sh
. "${BASH_SOURCE[0]%/*}/session.sh"

report=         # the last test report, set by make_report
passing=        # the last commit that had a report without failures
passing_report= # this report. Both are set by require_passing_tests
tests_alone=    # a commit without a branch, with only the changes of the tests of a task
judged=         # the task of an earlier session, if its red was judged in this run
# What the person set, before the loop exports the directory that it found.
project_override=${PRODUCTION_LINE_DIR:-}

# Stage 3 starts, and a fix is accepted, only if the tests in commits ran and failed, twice with
# the same results. The verdict comes from the commits alone, so that a new run comes to the same
# one.
judge_red() { # <task>
  local tests=()
  local earlier_project PRODUCTION_LINE_DIR=$PRODUCTION_LINE_DIR
  local before after first second alone='' reasons evidence verdict="red is valid" valid=true
  local passed="the checks pass without the implementation"
  [[ $1 == T* ]] || passed="the checks pass on the test commit"
  read_earlier_test_paths "${commits[0]}"
  PRODUCTION_LINE_DIR=${earlier_project%/*}
  leave_out_commits_on_top "$1"
  require_a_test
  before=$(git rev-parse "${commits[0]}^")
  after=${commits[-1]}
  evidence=$(git rev-parse --absolute-git-dir)/production-line-red/${feature##*/}-$1
  # If there is no verdict now, nobody should take an old one for it.
  rm -f "$evidence" || fail "cannot write $evidence"

  if [[ $before != "$passing" ]]; then
    go_to "$before"
    require_passing_tests
  fi
  go_to "$after"
  if checks_pass; then fail "$passed"; fi
  make_report
  first=$report
  make_report
  second=$report
  if ((${#tests[@]})) && only_earlier_tests_failed "$passing_report" "$first"; then
    commit_tests_alone "$before" "$after"
    go_to "$tests_alone"
    make_report
    alone=$report
  fi
  back_to_branch || fail "git switch $branch failed"

  scratch=$(mktemp -d)
  printf '%s\n' "$passing_report" >"$scratch/before"
  printf '%s\n' "$first" >"$scratch/first"
  printf '%s\n' "$second" >"$scratch/second"
  # As they were before the session, so that it cannot give itself an exception.
  git show "$before:$tasks" | red_exceptions "$1" >"$scratch/exceptions"
  [[ -z $alone ]] || printf '%s\n' "$alone" >"$scratch/alone"
  reasons=$(red_reasons "$1")
  [[ -z $reasons ]] || verdict="red is not valid" valid=false
  save_evidence "$1" || fail "cannot write $evidence"
  rm -rf "$scratch"
  scratch=

  reasons=${reasons//$'\n'/; }
  write_event red task "$1" valid "$valid" reason "$reasons" evidence "${evidence#"$PWD"/}"
  echo "ralph: $1: $verdict: ${evidence#"$PWD"/}"
  [[ -z $reasons ]] || fail "$verdict: $reasons"
}

# True if tests failed, and all of them were there before the change. Then only the report of
# the tests alone can show that the changes of the tests make one of them fail.
only_earlier_tests_failed() { # <report before> <report with the tests>
  local failed
  failed=$(sed -n $'s/^failed\t//p' <<<"$2")
  [[ -n $failed ]] && ! grep -qvxFf <(sed -n $'s/^[a-z]*\t//p' <<<"$1") <<<"$failed"
}

# Puts in tests_alone a commit without a branch: the first commit with the changes that the
# second one has under Test paths: in tests, which judge_red has as a local variable.
commit_tests_alone() { # <before> <with the tests>
  local meta path mode id tree index
  scratch=$(mktemp -d)
  index=$scratch/index
  GIT_INDEX_FILE=$index git read-tree "$1" || fail "cannot read the commit $1"
  git diff-tree -r -z --no-renames "$1" "$2" -- "${tests[@]}" |
    while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
      # ":<mode> <mode> <object> <object> <status>". The mode 0 takes a path out.
      read -r _ mode _ id _ <<<"$meta"
      printf '%s %s\t%s\0' "$mode" "$id" "$path"
    done | GIT_INDEX_FILE=$index git update-index -z --index-info ||
    fail "cannot apply the changes of the tests to $1"
  tree=$(GIT_INDEX_FILE=$index git write-tree) || fail "cannot write the changes of the tests"
  tests_alone=$(git commit-tree "$tree" -p "$1" -m "tests only") ||
    fail "cannot commit the changes of the tests"
  rm -rf "$scratch"
  scratch=
}

# Why red is not valid, with one reason on each line, or nothing if it is. Reads commits,
# and the files in scratch, as judge_red left them.
red_reasons() { # <task>
  local found run commit
  # Later nobody could tell such a commit from one of a person.
  if [[ $1 == T* ]]; then
    for commit in "${commits[@]}"; do
      [[ $(trailer_of "$commit") == "$1 test" ]] ||
        echo "$(git rev-parse --short "$commit") does not have the trailer of stage 2"
    done
  fi
  local files=("$scratch"/{before,first,exceptions})
  [[ ! -f $scratch/alone ]] || files+=("$scratch/alone")
  found=$("$here/red.sh" "${files[@]}" 2>&1) ||
    printf '%s\n' "${found:-red.sh failed}"
  for run in first second; do LC_ALL=C sort "$scratch/$run" >"$scratch/$run.sorted"; done
  # comm puts a tab before the lines that only the second run has.
  LC_ALL=C comm -3 "$scratch/first.sorted" "$scratch/second.sorted" |
    LC_ALL=C sed -E $'s/^\t?[^\t]*\t/two runs had different results: /' | LC_ALL=C sort -u
}

# After a kill, the commits on top that have no trailer and change no test count as those of a
# person: they have no effect on the red of stage 2 below them. So every run judges the same
# commits. Reads tests, which its callers have as a local variable.
leave_out_commits_on_top() { # <task>
  local count=${#commits[@]} commit
  [[ $1 == T* && -n $(recorded unsure) ]] || return 0
  ((${#tests[@]})) || return 0 # nothing shows that a commit changes no test
  while ((count)); do
    commit=${commits[count - 1]}
    [[ -z $(git show -s --format='%(trailers:key=Production-Line)' "$commit") ]] || break
    list_committed "$commit" "${tests[@]}"
    ((${#files[@]} == 0)) || break
    count=$((count - 1))
  done
  for commit in "${commits[@]:0:count}"; do
    [[ $(trailer_of "$commit") != "$1 test" ]] || { commits=("${commits[@]:0:count}"); return; }
  done
}

# For a person, with the local variables verdict, reasons, evidence, before and after of judge_red,
# and its files in scratch. It does not have the output of the tests, which can contain secrets.
save_evidence() { # <task>
  mkdir -p "${evidence%/*}" &&
    {
      printf '%s\n' "$feature $1: $verdict" "" "Before the tests: $before" \
        "With the tests: $after"
      [[ -z $reasons ]] || printf '\n%s\n' "Reasons:" "$reasons"
      printf '\n%s\n\n' "Report before the tests:"
      cat "$scratch/before"
      printf '\n%s\n\n' "Report with the tests, first run:"
      cat "$scratch/first"
      printf '\n%s\n\n' "Report with the tests, second run:"
      cat "$scratch/second"
      [[ ! -f $scratch/alone ]] || {
        printf '\n%s\n\n' "Report with only the changes of the tests:"
        cat "$scratch/alone"
      }
    } >"$evidence.new" &&
    mv -f "$evidence.new" "$evidence"
}

# For commits of an earlier run, unless this run has judged them already. Those of stage 2 end
# before the first one with another trailer.
judge_earlier_red() { # <task>
  [[ $judged != "$1" ]] || return 0
  local all=("${commits[@]}") commit
  step="$1 2-test"
  commits=()
  for commit in "${all[@]}"; do
    [[ $(trailer_of "$commit") == "$1 test" ]] || break
    commits+=("$commit")
  done
  judge_red "$1"
  commits=("${all[@]}")
  step="before the first session"
}

# Checks can also fail because of other changes. Reads tests, a local variable of judge_red.
require_a_test() {
  local commit
  ((${#tests[@]})) || return 0 # nothing tells a test from the code
  for commit in "${commits[@]}"; do
    list_committed "$commit" "${tests[@]}"
    ((${#files[@]} == 0)) || return 0
  done
  fail "no commit changes a test"
}

# The regression test must be committed before the fix, and its red must be valid. A later edit
# of TASKS.md or PROJECT.md does not change that: whether the fix needs a red, and which paths are
# tests, is read as it was before its first commit.
check_fix() { # <task>
  local old_tasks earlier_project
  local tests=() # also for a failure, because the end of the loop reads it
  read_earlier_test_paths "${commits[0]}"
  ((${#tests[@]})) || return 0
  old_tasks=$(git show "${commits[0]}^:$tasks") ||
    fail "red is not valid: cannot read $tasks as it was before the task"
  ! needs_no_test "$1" <<<"$old_tasks" || return 0
  check_red_of_fix "$1"
}

# Reads tests, a local variable of check_fix.
check_red_of_fix() { # <task>
  local all=("${commits[@]}") commit last_test='' after='' changed_tests

  for commit in "${commits[@]}"; do
    list_committed "$commit" "${tests[@]}"
    if ((${#files[@]})); then last_test=$commit after=; else after=$commit; fi
  done
  [[ -n $last_test ]] || fail "no commit with a regression test"

  commits=()
  for commit in "${all[@]}"; do
    list_committed "$commit" "${tests[@]}"
    changed_tests=("${files[@]}")
    list_committed "$commit" .
    except "${changed_tests[@]}"
    ((${#files[@]} == 0)) || fail "the test commit also changes: $(joined "${files[@]}")"
    commits+=("$commit")
    [[ $commit != "$last_test" ]] || break
  done
  [[ -n $after ]] || fail "no fix after the test commit"

  judge_red "$1"
  commits=("${all[@]}")
}

# Without test paths nothing tells the test of a fix from the fix.
needs_red() { # <task>
  [[ $1 == T* ]] || { ((${#tests[@]})) && ! needs_no_test "$1" <"$tasks"; }
}

# As they were before the first commit of a task, so that a later edit of PROJECT.md does not
# change which commits are judged, or how. Sets tests and earlier_project, which every caller has
# as local variables.
read_earlier_test_paths() { # <first commit of the task>
  local old paths file
  # Keep refusing a replay if the current project file is missing in the old tree.
  git cat-file -e "$1^:$project" ||
    fail "red is not valid: cannot read $project as it was before the task"
  earlier_project=$(recorded project)
  if [[ -z $earlier_project ]]; then
    # Trailer-only recovery and state files from before the location was recorded.
    earlier_project=$project
    if [[ -z $project_override ]]; then
      for file in "${project_files[@]}"; do
        if git cat-file -e "$1^:$file" 2>/dev/null; then earlier_project=$file; break; fi
      done
    fi
  fi
  old=$(git show "$1^:$earlier_project") &&
    paths=$(setting_in /dev/stdin "Test paths" <<<"$old") && [[ -n $paths ]] ||
    fail "red is not valid: cannot read $earlier_project as it was before the task"
  read_test_paths "$paths"
}
