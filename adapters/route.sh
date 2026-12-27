#!/usr/bin/env bash
# adapters/route.sh [arguments for the agent]
# One session of the agent that the rules name for $PL_TASK and $PL_STAGE: the Route of the task, .production-line/RUN.md
# or the default of the person. spl chooses it, and then the adapter of that agent takes over, with $PL_MODEL and
# $PL_EFFORT. spl loop starts this one by itself if there is a rule. With ralph.sh it is --agent route.
set -euo pipefail

# It is no agent, so it has nothing to show and no line with the contract.
if [[ -n ${PL_CAPABILITIES:-}${PL_DRY_RUN:-} ]]; then
  echo "route.sh: ask the adapter of the agent, or spl route preview" >&2
  exit 64
fi
spl=${PL_SPL:-spl}
type -P "$spl" >/dev/null || { echo "route.sh: there is no program $spl, which knows the route" >&2; exit 1; }

# A copy of this file, or a script that starts it, can be the tool of a rule. The adapter that takes over gets the variable.
session="$PWD ${PL_TASK:-} ${PL_STAGE:-}"
if [[ ${PL_ROUTED:-} == "$session" ]]; then
  echo "route.sh: the tool of the route starts route.sh again, so no session would start" >&2
  exit 1
fi
export PL_ROUTED=$session

# The adapters are those beside this one, also if spl was built somewhere else.
framework=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# The prompt on stdin is for the agent.
route=$(SPL_FRAMEWORK_DIR=$framework "$spl" route resolve --format env -- "$@" </dev/null)
adapter=
while IFS= read -r line; do
  case $line in
    PL_ADAPTER=*) adapter=${line#*=} ;;
    PL_MODEL=* | PL_EFFORT=*) export "${line?}" ;;
    *) ;; # of a newer spl
  esac
done <<<"$route"
[[ -n $adapter ]] || { echo "route.sh: $spl named no adapter" >&2; exit 1; }

unset PL_SPL PL_ROUTE_FILE PL_ROUTE_FEATURE # the session does not learn of them
exec "$adapter" "$@"
