# shellcheck shell=bash
# scripts/loop/end.sh
# Every end of the loop, its warnings and its events. The lowest file of the chain that ralph.sh explains.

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
events=     # the file that gets the events, set by take_events_file. Empty if nobody wants them

# Every end of the loop, also after Ctrl-C and after an error in this script.
# Its warning about Test paths can read tests as a local variable of a caller: judge_red,
# check_fix and judge_red_below have one, and fail reaches here with it. It then holds the test
# paths from before the task, which read_earlier_test_paths puts there, and is empty if the failure
# came before that.
end() { # <DONE, LIMIT, FAILED or CANCELLED> <reason>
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
  write_end "$@" # before the result, which is the last line also if this warns
  for task in "${finished[@]}"; do echo "ralph: finished $task"; done
  if [[ $1 == @(DONE|LIMIT) ]]; then
    echo "ralph: $1: $2"
    exit 0
  fi
  echo "ralph: FAILED $step: $2"
  exit 1
}

# With the task and the stage of a failure, as far as step has them.
write_end() { # <outcome> <reason>
  local task='' stage='' commit=$left # if HEAD is an older commit
  if [[ $1 != @(DONE|LIMIT) && $step != "before the first session" ]]; then
    task=${step#before }
    [[ $step == before* ]] || { task=${step% *} stage=${step#* }; }
  fi
  [[ -n $detached ]] || commit=$(git rev-parse -q --verify HEAD) || commit=
  write_event end outcome "$1" task "$task" stage "$stage" reason "$2" sha "$commit"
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

fail() { end FAILED "$1"; } # <reason>

warn() {
  echo "ralph: warning: $*"
  write_event warning text "$*"
}

# Before the loop starts anything, so that no session, check or test gets the variable.
take_events_file() {
  events=${PL_EVENTS_FILE:-}
  unset PL_EVENTS_FILE
  # The loop goes to another directory.
  [[ -z $events || $events == /* ]] || events=$PWD/$events
}

# Appends a line of JSON to the file. A field without a value is left out. The value of valid is true or false,
# and every other one is a text. Without the file the loop goes on.
write_event() { # <event> [<field> <value>]…
  [[ -n $events ]] || return 0
  local line="{\"v\":1,\"event\":\"$1\"" escaped file=$events
  shift
  while (($#)); do
    if [[ $1 == valid ]]; then
      line+=",\"$1\":$2"
    elif [[ -n $2 ]]; then
      escape "$2"
      line+=",\"$1\":\"$escaped\""
    fi
    shift 2
  done
  # In one step and without keeping it open, because a session would inherit the open file.
  { printf '%s\n' "$line}" >>"$file"; } 2>/dev/null || {
    events=
    warn "cannot write the events to $file"
  }
}

# Puts a text as JSON has it between quotes in the variable escaped, which the caller has as local.
escape() { # <text>
  local LC_ALL=C code byte with # byte by byte
  escaped=${1//\\/\\\\}
  escaped=${escaped//\"/\\\"}
  if [[ $escaped == *[[:cntrl:]]* ]]; then
    for code in {1..31} 127; do
      printf -v with '\\u%04x' "$code"
      printf -v byte '%b' "\\x${with: -2}"
      escaped=${escaped//"$byte"/"$with"}
    done
  fi
  [[ $escaped != *[$'\x80'-$'\xff']* ]] || escaped=$(only_characters <<<"$escaped")
}

# Replaces every byte that is not a part of a character in UTF-8, as the name of a file can have, because JSON
# has no such bytes. The text on stdin is one line and has no control characters, so \x01 can be a mark.
only_characters() {
  local next=$'[\x80-\xbf]' character
  character=$'[\xc2-\xdf]'$next$'|\xe0[\xa0-\xbf]'$next$'|[\xe1-\xec\xee\xef]'$next$next$'|\xed[\x80-\x9f]'$next
  character+=$'|\xf0[\x90-\xbf]'$next$next$'|[\xf1-\xf3]'$next$next$next$'|\xf4[\x80-\x8f]'$next$next
  LC_ALL=C sed -E "s/($character)|["$'\x80-\xff]/\\1\x01/g;s/('"$next)"$'\x01/\\1/g;s/\x01/\xef\xbf\xbd/g'
}
