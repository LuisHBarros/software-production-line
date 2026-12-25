# shellcheck shell=bash
# scripts/loop/end.sh
# Every end of the loop, and its warnings. The lowest file of the chain that ralph.sh explains.

# The directory scripts/ of the framework.
here=$(cd "${BASH_SOURCE[0]%/*}/.." && pwd)
# shellcheck source=../lib.sh
. "$here/lib.sh"

# Where the loop is, for the message about a failure.
step="before the first session"
branch=     # the branch of the feature, set by require_branch
tests=()    # Test paths, set by read_test_paths. Empty if the setting is none
finished=() # "T01: <commit> <commit>", added by run_task
lock=       # the file descriptor of the lock, set by lock_worktree
detached=   # set while the loop looks at an older commit, by go_to and back_to_branch
left=       # the last commit of the branch, while detached is set
session=()  # what is known about a session that is not accepted yet, like "task=T01"
state=      # the file with the same, for the next run
ending=     # set at the end of the loop, by keep_failure
scratch=    # a directory for reports, while they are needed as files

# Every end of the loop, also after Ctrl-C and after an error in this script.
# Its warning about Test paths can read tests as a local variable of a caller: judge_red,
# check_fix and judge_red_below have one, and fail reaches here with it. It then holds the test
# paths from before the task, which read_earlier_test_paths puts there, and is empty if the failure
# came before that.
end() { # <exit code> <result>
  trap '' INT TERM HUP
  trap - EXIT
  local task stashed=0
  stop_processes
  [[ -z $scratch ]] || rm -rf "$scratch"
  stash_changes || stashed=$?
  ((stashed == 0)) || warn "cannot stash the changes to tracked files"
  # With 2 the loop stays, because Git could remove the same files to switch.
  if ((stashed == 2)) || ! back_to_branch; then
    warn "HEAD is still on an older commit. To go back: git switch $branch"
  fi
  if ((${#finished[@]} && ${#tests[@]} == 0)); then
    warn "Test paths is none: test integrity was not checked"
  fi
  if ((${#session[@]})); then keep_failure || warn "cannot write $state"; fi
  # A process that a session left would keep the lock if it were only closed.
  [[ -z $lock ]] || flock -u "$lock"
  for task in "${finished[@]}"; do echo "ralph: finished $task"; done
  echo "ralph: $2"
  exit "$1"
}

# For the next run, with the last commit of the session. What the session left is looked at now,
# because later nobody can tell it from the work of a person.
keep_failure() {
  local commit on
  [[ -z $ending ]] || return 0
  ending=1
  if [[ -z $(recorded ended) ]]; then
    if [[ -n $detached ]]; then # HEAD is an older commit, not where the session ended
      commit=$left on=$branch
    else
      commit=$(git rev-parse HEAD)
      on=$(git symbolic-ref -q HEAD | sed 's|^refs/heads/||')
    fi
    replace_recorded ended "$commit"
    replace_recorded ended_on "$on"
  fi
  save_session && look_around
}

fail() { end 1 "FAILED $step: $1"; } # <reason>

warn() { echo "ralph: warning: $*"; }
