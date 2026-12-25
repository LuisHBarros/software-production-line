# shellcheck shell=bash
# scripts/loop/git.sh
# Lists of files, the Git settings, and leaving the branch for an older commit and going back.
# The functions list… put paths in the array files, whatever their names are.

# shellcheck source=process.sh
. "${BASH_SOURCE[0]%/*}/process.sh"

files=() # the result of the last function that lists files or paths
hooks=   # the directory of the Git hooks, relative if it is in the project. Set by read_settings

list() { # <Git command that prints paths with -z>
  # The mark says that Git succeeded. Bash sometimes does not find the process to wait for it.
  mapfile -d '' -t files < <(git "$@" && printf 'complete\0')
  ((${#files[@]})) && [[ ${files[-1]} == complete ]] || fail "git $1 failed"
  unset 'files[-1]'
}

# Tracked files that are not as in the last commit.
list_changes() {
  list status --porcelain -z --no-renames --untracked-files=no
  files=("${files[@]#???}")
}

# Files that git status leaves out: tracked, but marked as unchanged or not checked out.
list_hidden() {
  local path hidden=()
  list ls-files -v -z
  for path in "${files[@]}"; do [[ $path != [[:lower:]S]\ * ]] || hidden+=("${path#??}"); done
  files=("${hidden[@]}")
}

# The files that a commit changes in these places.
list_committed() { # <commit> [<pathspec>…]
  files=()
  (($# == 1)) || list diff-tree -r --name-only --no-renames -z "$1^" "$1" -- "${@:2}"
}

except() { # <path>…: removes them from files, also if that is a local variable of the caller
  local path rest=()
  local -A remove=()
  for path in "$@"; do remove[$path]=1; done
  for path in "${files[@]}"; do [[ -n ${remove[$path]-} ]] || rest+=("$path"); done
  files=("${rest[@]}")
}

joined() { # <path>…
  local text
  text=$(printf '%s, ' "$@")
  echo "${text%, }"
}

# A hash of everything that changes how Git behaves here. The settings can have passwords.
git_settings() { print_git_settings | git hash-object --stdin; }

# Its configuration, excludes and hooks. Hooks that the project commits are gates instead.
print_git_settings() {
  local excludes file files committed
  git config --list -z | tr '\0' '\n'
  excludes=$(git rev-parse --git-path info/exclude)
  [[ ! -f $excludes ]] || cat "$excludes"
  [[ -d $hooks ]] || return 0
  mapfile -d '' -t files < <(find -L "$hooks" -type f -print0 | sort -z)
  if [[ $hooks != /* ]]; then
    mapfile -d '' -t committed < <(git ls-files -z -- ":(literal)$hooks")
    except "${committed[@]}"
  fi
  ((${#files[@]})) || return 0
  for file in "${files[@]}"; do [[ -x $file ]] && echo "$file runs" || echo "$file"; done
  git hash-object --no-filters -- "${files[@]}"
}

# By default Git replaces and removes ignored files to switch, and nothing has their content.
switch_keeping_files() { git switch -q --no-overwrite-ignore "$@"; }

go_to() { # <commit>
  [[ $(git rev-parse HEAD) != "$1" ]] || return 0
  # Where the branch was, for the case that the loop cannot go back.
  [[ -n $detached ]] || left=$(git rev-parse HEAD)
  detached=1
  switch_keeping_files --detach "$1" || fail "git switch failed"
}

back_to_branch() {
  [[ -n $detached ]] || return 0
  switch_keeping_files "$branch" || return 1
  detached=
}

# True if a stash could remove a file that Git does not track: one in a directory that stands
# where a tracked file was, or one that stands where a tracked directory was. A submodule, with
# the mode 160000, is a directory.
stash_removes_files() {
  local entry path
  while IFS= read -r -d '' entry; do
    path=${entry#*$'\t'}
    if [[ $entry == 160000* ]]; then
      [[ ! -L $path && (-d $path || ! -e $path) ]] || return 0
    elif [[ -d $path && ! -L $path ]]; then
      return 0
    fi
    while [[ $path == */* ]]; do
      path=${path%/*}
      [[ ! -L $path && (-d $path || ! -e $path) ]] || return 0
    done
  done < <(git ls-files -s -z; git ls-tree -r -z HEAD)
  return 1
}

# True if a file is at a path that the index does not have any more. Git does not track it, but a
# stash would take it and put the old file back.
stash_takes_new_files() {
  local path
  while IFS= read -r -d '' path; do
    [[ ! -e $path && ! -L $path ]] || return 0
  done < <(git diff-index --cached --no-renames --diff-filter=D --name-only -z HEAD)
  return 1
}

# The loop leaves the branch only without changes, so changes to tracked files on an older commit
# come from the check or the test report. A stash can take or remove a file that Git does not track
# to put a tracked file back: then there is no stash, and the status is 2.
stash_changes() {
  local changed id
  [[ -n $detached ]] || return 0
  changed=$(git status --porcelain --untracked-files=no) || return 1
  [[ -n $changed ]] || return 0
  ! stash_removes_files && ! stash_takes_new_files || return 2
  id=$(git rev-parse --short HEAD)
  git stash push -q -m "production line: changes on $id" || return 1
  id=$(git rev-parse --short refs/stash) || return 1
  warn "the check or the test report changed tracked files. They are in the stash $id:" \
    "git stash apply $id"
}
