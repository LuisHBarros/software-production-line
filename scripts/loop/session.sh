# shellcheck shell=bash
# scripts/loop/session.sh
# Runs a session and checks what it did. Keeps its state in a file, for the next run.

# shellcheck source=commits.sh
. "${BASH_SOURCE[0]%/*}/commits.sh"

commits=() # of the current task, the oldest first
problem=   # what a session did wrong without a commit, set by look_around
adapter=   # the program that starts a session, set by read_arguments
agent_arguments=() # what the adapter gets after --, set by read_arguments
project=   # the PROJECT.md of the project, set by require_approved_artifacts
# The places where the scripts look for it. No session can add one.
project_files=(.production-line/PROJECT.md docs/PROJECT.md)
run_file=.production-line/RUN.md # which agent the sessions get
stage_timeout= # the setting Stage timeout, set by read_settings
session_file= # the file that gets the events of the sessions, set by take_session_file

# Before the loop starts anything, so that only the adapter gets the variable.
take_session_file() {
  session_file=${PL_SESSION_FILE:-}
  unset PL_SESSION_FILE
  # The loop goes to another directory.
  [[ -z $session_file || $session_file == /* ]] || session_file=$PWD/$session_file
}

run_session() { # <task> <stage>
  local text count file
  step="$1 $2"
  text=$(session_text "$1" "$2")
  count=${GIT_CONFIG_COUNT:-0}

  session=("feature=$feature" "branch=$branch" "task=$1" "stage=$2" "project=$project")
  session+=("before=$(git rev-parse HEAD)" "settings=$(git_settings)")
  session+=("${commits[@]/#/earlier=}")
  list ls-files -z --others --exclude-standard
  session+=("${files[@]/#/untracked=}")
  list_hidden
  session+=("${files[@]/#/hidden=}")
  for file in "${project_files[@]}"; do [[ -e $file ]] || session+=("missing=$file"); done
  session+=("rules=$(rules)")
  save_session || fail "cannot write $state"

  write_event session task "$1" stage "$2" sha "$(recorded before)"
  echo "== $step"
  # The last three make Git replace every URL that it pushes to.
  limited "$stage_timeout" \
    env PL_TASK="$1" PL_STAGE="$2" PL_ALLOWED_COMMANDS="$(allowed_commands)" \
    GIT_CONFIG_COUNT=$((count + 1)) \
    "GIT_CONFIG_KEY_$count=url.push-is-blocked://.pushInsteadOf" "GIT_CONFIG_VALUE_$count=" \
    ${session_file:+"PL_SESSION_FILE=$session_file"} \
    "$adapter" "${agent_arguments[@]}" <<<"$text"
  ! took_too_long || fail "the session took longer than $stage_timeout"
  ((status == 0)) || fail "the session failed (exit $status)"
  check_branch
  [[ $(git rev-parse HEAD) != "$(recorded before)" ]] || fail "nothing was committed"
  check_session
}

# Everything that the session must not have done. Puts its commits in commits, after those of
# the task from earlier sessions.
check_session() {
  local task stage before new commit
  task=$(recorded task)
  stage=$(recorded stage)
  before=$(recorded before)
  check_branch
  git merge-base --is-ancestor "$before" HEAD || fail "history was rewritten"
  look_around
  [[ -z $problem ]] || fail "$problem"
  require_no_changes

  mapfile -t commits < <(recorded earlier)
  new=$(git rev-list --reverse "$before..$(ended)")
  for commit in $new; do
    check_commit "$commit" "$task" "$stage"
    warn_about "$commit" "$task"
    commits+=("$commit")
  done
}

check_branch() {
  [[ $(git symbolic-ref -q HEAD) == "refs/heads/$(recorded branch)" ]] || fail "the branch changed"
}

# What a session can change without a commit. Sets problem, or forgets how it was before: what
# changes from then on is not the work of the session.
look_around() {
  local entry before untracked missing=() rest=()
  problem=
  before=$(recorded settings)
  [[ -n $before ]] || return 0
  if [[ $(git_settings) != "$before" ]]; then
    problem="the Git configuration or a hook changed"
    return
  fi
  # Also if Git ignores it, because the next run would read it.
  list_recorded missing
  for entry in "${files[@]}"; do
    [[ ! -e $entry ]] || { problem="changed protected files: $entry"; return; }
  done
  list_recorded rules # none if an older loop wrote the state
  ((${#files[@]} == 0)) || [[ ${files[0]} == "$(rules)" ]] || rules_as_committed ||
    { problem="changed protected files: $run_file"; return; }
  list_recorded hidden
  rest=("${files[@]}")
  list_hidden
  except "${rest[@]}"
  ((${#files[@]} == 0)) || { problem="changes hidden from Git: $(joined "${files[@]}")"; return; }
  list_recorded untracked
  untracked=("${files[@]}")
  list ls-files -z --others --exclude-standard
  except "${untracked[@]}"
  ((${#files[@]} == 0)) ||
    { problem="new files that are not committed: $(joined "${files[@]}")"; return; }

  for entry in "${untracked[@]}"; do
    [[ -e $entry || -L $entry ]] || missing+=("$entry")
  done
  ((${#missing[@]} == 0)) ||
    warn "the session deleted files that were not in Git: $(joined "${missing[@]}")"

  rest=()
  for entry in "${session[@]}"; do
    [[ $entry == @(settings|untracked|hidden|missing|rules)=* ]] || rest+=("$entry")
  done
  session=("${rest[@]}")
  save_session || fail "cannot write $state"
}

# A hash of the rules that the next session would read, or nothing. Git does not show each change of them: the file or its
# directory can be a link or a submodule, and Git can ignore it.
rules() { [[ ! -f $run_file ]] || git hash-object --no-filters -- "$run_file"; }

# What a commit changes in the file itself is for check_protected_files: the commit can be one of a person.
rules_as_committed() {
  local committed
  committed=$(git rev-parse -q --verify "HEAD:$run_file") && [[ $committed == "$(rules)" ]]
}

# What is allowed, but worth a look.
warn_about() { # <commit> <task>
  local id
  id=$(git rev-parse --short "$1")
  [[ " $2 test $2 build $2 fix " == *" $(trailer_of "$1") "* ]] ||
    warn "$id has no trailer, so a new run cannot continue there"
  list_committed "$1" ":(glob)**/.gitignore"
  ((${#files[@]} == 0)) ||
    warn "$id changes $(joined "${files[@]}"): look for files that are not committed"
  ((${#tests[@]})) || return 0
  # A test that only moved is not deleted.
  list diff-tree -r --name-only -M --diff-filter=D -z "$1^" "$1" -- "${tests[@]}"
  ((${#files[@]} == 0)) || warn "$id deletes tests: $(joined "${files[@]}")"
}

# One file for each feature and branch, in the Git directory of the worktree.
state_file() {
  local id
  id=$(git hash-object --stdin <<<"$branch $feature")
  echo "$(git rev-parse --absolute-git-dir)/production-line.$id"
}

# In one step, so that a killed loop leaves the old file or the new one.
save_session() { printf '%s\0' "${session[@]}" >"$state.new" && mv -f "$state.new" "$state"; }

accept_session() {
  session=()
  rm -f "$state"
  state=$(state_file)
}

# The same for a session of this run, which step still names. It did all that its stage has to do.
accept_work() {
  accept_session
  write_event accepted task "${step% *}" stage "${step#* }" sha "$(git rev-parse HEAD)"
}

replace_recorded() { # <key> <value>
  local entry rest=()
  for entry in "${session[@]}"; do [[ $entry == "$1="* ]] || rest+=("$entry"); done
  session=("${rest[@]}" "$1=$2")
}

# The last commit of the session.
ended() {
  local commit
  commit=$(recorded ended)
  if [[ -n $commit ]]; then echo "$commit"; else git rev-parse HEAD; fi
}

list_recorded() { # <key>: puts its values in files
  local entry
  files=()
  for entry in "${session[@]}"; do [[ $entry != "$1="* ]] || files+=("${entry#*=}"); done
}

recorded() { # <key>: prints its values, which have no line breaks
  local files # set by list_recorded
  list_recorded "$1"
  ((${#files[@]} == 0)) || printf '%s\n' "${files[@]}"
}
