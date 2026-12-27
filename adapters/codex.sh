#!/usr/bin/env bash
# adapters/codex.sh [arguments for codex exec]
# production-line-adapter: 2
# One session of Codex. The prompt comes on stdin. Codex has no list of allowed commands, so
# $PL_ALLOWED_COMMANDS is not used: its sandbox is the limit.
# The README has the other variables. With $PL_USAGE_FILE it appends a line there with the tokens, and
# with $PL_SESSION_FILE what the session does. spl reads both.
set -euo pipefail

# From model_reasoning_effort in the documentation of its configuration. A model can have fewer.
efforts=(low medium high xhigh max ultra)

if [[ -n ${PL_CAPABILITIES:-} ]]; then
  program=$(type -P codex) || true
  if [[ -x $program ]]; then installed=yes; else installed=no; fi
  list=$(printf ', %s' "${efforts[@]}")
  # The models depend on the account and the version, and only Codex itself knows them.
  printf '%s\n' "installed: $installed" "models: any" "efforts: ${list#, }" "interactive: turn, screen" \
    "resume: yes" "tokens: yes" "cost: no"
  exit 0
fi

# A line that a shell reads as this command.
show() { # <word>…
  local word line=
  for word; do
    [[ $word =~ ^[[:alnum:]_./:=@%+,-]+$ ]] || word=${word@Q}
    line+=" $word"
  done
  printf '%s\n' "${line# }"
}

unsupported() { echo "unsupported: $(show "$@")" >&2; exit 64; } # <word>…

# taken <what the variable says> <option>…: an argument may not set the same again.
taken() { [[ -z $1 ]] || unsupported "${@:2}"; }

# taken_setting <option> <key>=<value>: the same for a setting of the configuration.
taken_setting() {
  local key=${2%%=*}
  key=${key//[[:space:]]/}
  case $key in
    model) taken "$model" "$1" "$key" ;;
    model_reasoning_effort) taken "$effort" "$1" "$key" ;;
  esac
}

model=${PL_MODEL:-} effort=${PL_EFFORT:-} mode=${PL_INTERACTIVE:-} resume=${PL_RESUME:-}
dry_run=${PL_DRY_RUN:-}
# These are for the adapter. What the session starts can be an adapter too, for example in a test.
unset PL_MODEL PL_EFFORT PL_INTERACTIVE PL_RESUME PL_DRY_RUN PL_CAPABILITIES

[[ $model != -* ]] || unsupported model "$model"
[[ $resume != -* ]] || unsupported resume "$resume"
[[ $mode == @(|turn|screen) ]] || unsupported interactive "$mode"
known=
for level in "${efforts[@]}"; do [[ $level != "$effort" ]] || known=yes; done
[[ -z $effort || -n $known ]] || unsupported effort "$effort"
before=
for argument; do
  case $before in
    -c | --config) taken_setting "$before" "$argument" ;;
  esac
  case $argument in
    --model | --model=*) taken "$model" --model ;;
    -m*) taken "$model" -m ;;
    --effort | --effort=*) taken "$effort" --effort ;;
    --config=*) taken_setting --config "${argument#*=}" ;;
    -c=*) taken_setting -c "${argument#*=}" ;;
    -c?*) taken_setting -c "${argument#-c}" ;;
  esac
  before=$argument
done

# The sandbox protects the Git directory, but a stage commits. A worktree has two: its own
# and the one of the repository.
roots=()
while read -r directory; do
  directory=${directory//\\/\\\\}
  roots+=("\"${directory//\"/\\\"}\"")
done < <(git rev-parse --path-format=absolute --git-dir --git-common-dir | sort -u)
writable=$(IFS=,; echo "${roots[*]}")

session=(codex)
# A turn is a session that ends with its answer, and the next turn goes on with it.
[[ $mode == screen ]] || session+=(exec)
sandbox=(--sandbox workspace-write)
[[ -n $resume ]] || session+=("${sandbox[@]}")
session+=(-c "sandbox_workspace_write.writable_roots=[$writable]")
[[ -z $model ]] || session+=(--model "$model")
# Older versions of Codex have only the setting, and not the option --effort.
[[ -z $effort ]] || session+=(-c "model_reasoning_effort=\"$effort\"")
session+=("$@")
# The options stand before resume, because it does not take the sandbox itself. The sandbox is the last one:
# after -i of a person every word is an image until the next option, and resume would be one too.
[[ -z $resume ]] || session+=("${sandbox[@]}" resume "$resume")
if [[ $mode == screen ]]; then
  # The agent reads the terminal, so the prompt is an argument.
  prompt='<prompt>'
  [[ -n $dry_run ]] || prompt=$(cat)
  session+=(-- "$prompt")
else
  session+=(-)
fi

if [[ -n $dry_run ]]; then
  show "${session[@]}"
  exit 0
fi
if [[ $mode == screen ]]; then
  { exec </dev/tty; } 2>/dev/null || { echo "codex.sh: there is no terminal for the session" >&2; exit 1; }
fi
if [[ -n ${PL_USAGE_FILE:-}${PL_SESSION_FILE:-} ]]; then
  # spl starts the session then, shows what it says and appends the lines. It cannot read a screen.
  [[ $mode == screen || ! -x ${PL_USAGE_READER:-} ]] || exec "$PL_USAGE_READER" usage codex "${session[@]}"
  # Without spl nothing is known. The session does not learn of the files.
  [[ -z ${PL_USAGE_FILE:-} ]] || { printf '{"task":"%s","stage":"%s","tool":"codex","model":null,"tokens_in":null,"tokens_out":null,%s}\n' \
    "${PL_TASK:-}" "${PL_STAGE:-}" '"cost_usd":null,"cost_source":null' >>"$PL_USAGE_FILE"; } 2>/dev/null || true
  unset PL_USAGE_FILE PL_USAGE_READER PL_SESSION_FILE
fi
exec "${session[@]}"
