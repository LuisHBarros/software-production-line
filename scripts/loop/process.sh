# shellcheck shell=bash
# scripts/loop/process.sh
# The lock of the worktree, time limits and stopping processes.

# shellcheck source=end.sh
. "${BASH_SOURCE[0]%/*}/end.sh"

child=  # the command that has a time limit, set by limited
status= # the exit code of the last command with a time limit, set by limited
marker=PL_LOOP_$$_$RANDOM # a variable that only the processes of this loop have

# The sessions inherit the lock, so it also holds while one of them survives its loop. One
# that is just ending gets a second.
lock_worktree() {
  if ! command -v flock >/dev/null; then
    warn "flock is not installed, so make sure that no other loop runs here"
    return
  fi
  exec {lock}>"$(git rev-parse --absolute-git-dir)/production-line.lock"
  flock -w 1 "$lock" || fail "another loop or its session is still running"
}

# Sets status to the exit code. In the background, because a signal for the loop would wait
# for a command in the foreground. timeout ends the command and all its processes.
limited() { # <limit> <command>…
  status=0
  env "$marker=1" timeout -k 3 "$1" "${@:2}" <&0 & child=$!
  wait "$child" || status=$?
  stop_processes
}

took_too_long() { ((status == 124 || status == 137)); }

# timeout has its own process group, with the ID of its process.
stop_processes() {
  local pids try
  [[ -n $child ]] || return 0
  if kill -TERM "$child" 2>/dev/null; then wait "$child" || true; fi
  kill -KILL -- "-$child" 2>/dev/null || true
  # More than once, because a process may just be starting another one.
  for try in {1..20}; do
    mapfile -t pids < <(marked_processes)
    ((${#pids[@]})) || break
    kill -KILL "${pids[@]}" 2>/dev/null || true
    ((try == 1)) || sleep 0.05
  done
  child=
}

# Those that left the process group, for example with setsid. Only Linux can find them.
marked_processes() {
  [[ -r /proc/self/environ ]] || return 0
  grep -lzxF "$marker=1" /proc/[0-9]*/environ 2>/dev/null | cut -d/ -f3 || true
}
