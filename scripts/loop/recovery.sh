# shellcheck shell=bash
# scripts/loop/recovery.sh
# What an earlier run left: a session that was not accepted, and a task that is not finished.

# shellcheck source=checks.sh
. "${BASH_SOURCE[0]%/*}/checks.sh"

bases=() # the base branch, here and in origin, set by read_settings

# A session that the loop did not accept, because it failed or the loop was killed. It is
# judged again by what the loop wrote down, until a person commits on top. A red that is not
# valid stays also then.
check_last_session() {
  local id stage before after
  if ! find_session; then check_last_task; return; fi
  id=$(recorded task)
  stage=$(recorded stage)
  step="$id $stage"
  after=$(recorded ended)
  if [[ -z $after ]]; then
    # The loop was killed, so the last commits can also be those of a person.
    replace_recorded unsure 1
  elif ! git merge-base --is-ancestor "$after" HEAD; then
    # A person took commits of the session away or changed them.
    read -r before after <<<"$(rest_of_session)"
    replace_recorded before "$before"
    replace_recorded ended "$after"
  fi
  if [[ -n $after ]] && person_committed_since "$after"; then
    judge_red_below "$id" "$stage"
    accept_session
    step="before the first session"
    check_last_task
    return
  fi

  check_session
  if [[ $(recorded before) != "$(ended)" ]]; then
    if [[ $stage == 2-test ]]; then
      judge_red "$id"
      judged=$id
    elif [[ $id == FIX-* ]] && is_ticked "$id"; then
      check_fix "$id"
    fi
  fi
  accept_session
  step="before the first session"
}

# With commits of a person on top. After this nothing would show a red that is not valid: the box
# of a fix is ticked, and a commit of stage 2 without its trailer looks like one of a person. All
# commits are judged, so that the verdict is the same as before.
judge_red_below() { # <task> <stage>
  local on_top commit other trailer left='' earlier_project
  local -A stray=()
  local tests=()
  local -A reverted=()
  on_top=$(git rev-list "$(ended)..HEAD")
  for commit in $on_top; do # the newest first, so also a revert can be reverted
    [[ -z ${reverted[$commit]-} && -z $(trailer_of "$commit") ]] || continue
    for other in $(reverted_by "$commit"); do reverted[$other]=1; done
  done

  mapfile -t commits < <(recorded earlier; git rev-list --reverse "$(recorded before)..$(ended)")
  # A fully reverted attempt needs no historical settings. After a kill, an
  # untagged personal commit alone cannot keep the attempt alive.
  for commit in "${commits[@]}"; do
    [[ -z ${reverted[$commit]-} ]] || continue
    git merge-base --is-ancestor "$commit" HEAD || continue
    trailer=$(trailer_of "$commit")
    [[ ${trailer% *} != "$1" && -n $(recorded unsure) ]] || left=1
    [[ $trailer == "$1 test" ]] || stray[$commit]=1
  done
  [[ -n $left ]] || return 0

  if [[ $1 == FIX-* ]]; then
    [[ $(box "$1" < <(git show "$(ended):$tasks")) != x ]] || check_fix "$1"
  elif [[ $2 == 2-test ]]; then
    read_earlier_test_paths "${commits[0]}"
    leave_out_commits_on_top "$1"
    for commit in "${commits[@]}"; do
      [[ -n ${stray[$commit]-} ]] || continue
      judge_red "$1"
      break
    done
  fi
}

# Reads the state of this branch, or of the one that the session left for this one. False if
# there is none.
find_session() {
  local own=$state
  for state in "$own" "${own%.*}".*; do
    [[ -s $state && $state != *.new ]] || continue
    mapfile -d '' -t session <"$state"
    [[ $state != "$own" ]] || return 0
    [[ $(recorded feature) == "$feature" ]] || continue
    [[ $(recorded ended_on) != "$branch" || $(recorded branch) == "$branch" ]] || return 0
    [[ -n $(recorded ended) ]] || warn "$(recorded task) $(recorded stage) was interrupted on" \
      "$(recorded branch). Nobody checked what it did"
  done
  session=()
  state=$own
  return 1
}

# Commits of another feature on top are the work of its sessions.
person_committed_since() { # <commit>
  local commit commits trailer
  commits=$(git rev-list "$1..HEAD")
  for commit in $commits; do
    trailer=$(git show -s --format='%(trailers:key=Production-Line,valueonly)' "$commit")
    [[ -n $trailer && -z $(trailer_of "$commit") ]] || return 0
  done
  return 1
}

# The commit before the first one that still has the changes of a commit of the session, for
# example after a rebase, and the last one. Twice HEAD if there is none.
rest_of_session() {
  local before after id commit last='' first=''
  local -A changes=()
  before=$(recorded before)
  after=$(recorded ended)
  while read -r id _; do [[ -z $id ]] || changes[$id]=1; done <<<"$(patches "$before..$after")"
  while read -r id commit; do
    [[ -n $id && -n ${changes[$id]-} ]] || continue
    last=${last:-$commit}
    first=$commit
  done <<<"$(patches HEAD --not "$before" "${bases[@]}")"
  if [[ -n $first ]]; then
    echo "$(git rev-parse "$first^") $last"
  else
    echo "$(git rev-parse HEAD) $(git rev-parse HEAD)"
  fi
}

# An ID of the changes of each commit, and the commit. The newest first.
patches() { # <revisions>
  git rev-list "$@" | git diff-tree --stdin -r -p --root | git patch-id --stable
}

# The same without the state file, by the trailers. If a person committed something after the
# last session, they have seen it.
check_last_task() {
  local id stage commit
  read -r id stage <<<"$(trailer_of HEAD)"
  [[ -n $id ]] || return 0
  find_attempt "$id"
  for commit in "${commits[@]}"; do
    case $id-$(trailer_of "$commit") in
      FIX-*) stage=6-fix-execution ;;
      *" test") stage=2-test ;;
      *) stage=3-build ;;
    esac
    step="$id $stage"
    check_commit "$commit" "$id" "$stage"
  done
  if [[ $id == FIX-* && ${#commits[@]} -gt 0 ]] && is_ticked "$id"; then check_fix "$id"; fi
  step="before the first session"
}

# Puts the commits of an open task in commits if it was interrupted after its tests. Without
# tests, or if a person opened the box again, the task starts from the beginning.
find_interrupted_work() { # <task, or nothing>
  commits=()
  [[ -n $1 ]] || return 0
  find_attempt "$1"
  ((${#commits[@]})) || return 0
  [[ $(trailer_of "${commits[0]}") == "$1 test" ]] || needs_no_test "$1" <"$tasks" || commits=()
}

# Puts the commits of the last attempt at a task in commits, from its first test on. An older
# attempt ends where its box was ticked. Commits that were reverted do not count.
find_attempt() { # <task>
  local ticked='' tested='' history commit trailer other
  local -A reverted=()
  commits=()
  is_ticked "$1" || ticked=1
  history=$(git rev-list --first-parent HEAD --not "${bases[@]}")
  for commit in $history; do # the newest first, so also a revert can be reverted
    [[ -z ${reverted[$commit]-} ]] || continue
    trailer=$(trailer_of "$commit")
    if [[ -z $trailer ]]; then
      for other in $(reverted_by "$commit"); do reverted[$other]=1; done
    fi
    [[ ${trailer% *} == "$1" ]] || continue
    if ticks "$commit" "$1"; then
      [[ -z $ticked ]] || break
      ticked=1
    fi
    [[ $trailer != *" test" ]] || tested=1
    commits=("$commit" "${commits[@]}")
  done
  [[ -n $tested ]] || return 0
  while [[ $(trailer_of "${commits[0]}") != "$1 test" ]]; do commits=("${commits[@]:1}"); done
}

# The commits that git revert names in the message of this one.
reverted_by() { # <commit>
  local id
  git show -s --format=%B "$1" | sed -nE 's/.*This reverts commit ([0-9a-f]{7,64}).*/\1/p' |
    while read -r id; do git rev-parse -q --verify "$id^{commit}" || true; done
}
