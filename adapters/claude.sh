#!/usr/bin/env bash
# adapters/claude.sh [arguments for claude]
# production-line-adapter: 2
# One session of Claude Code. The prompt comes on stdin. $PL_ALLOWED_COMMANDS has the commands
# that it may run without asking, one per line. Nobody is there to allow anything else.
# The README has the other variables. With $PL_USAGE_FILE it appends a line there with the tokens and
# the cost, and with $PL_SESSION_FILE what the session does. spl reads both.
set -euo pipefail

# From claude --help. A model can have fewer: then Claude Code takes the next lower one that it has.
efforts=(low medium high xhigh max)

if [[ -n ${PL_CAPABILITIES:-} ]]; then
  program=$(type -P claude) || true
  if [[ -x $program ]]; then installed=yes; else installed=no; fi
  list=$(printf ', %s' "${efforts[@]}")
  # Claude Code also takes the full name of a model, and only a session shows if there is one.
  printf '%s\n' "installed: $installed" "models: any" "efforts: ${list#, }" "interactive: turn, screen" \
    "resume: yes" "tokens: yes" "cost: yes"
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
for argument; do
  case $argument in
    --model | --model=*) taken "$model" --model ;;
    --effort | --effort=*) taken "$effort" --effort ;;
  esac
done

allowed=()
while read -r command; do
  [[ -z $command ]] || allowed+=("Bash($command:*)")
done <<<"$PL_ALLOWED_COMMANDS"
for command in status diff log show add commit; do
  allowed+=("Bash(git $command:*)")
done

session=(claude)
# A turn is a session that ends with its answer, and the next turn goes on with it.
[[ $mode == screen ]] || session+=(-p)
[[ -z $model ]] || session+=(--model "$model")
if [[ -n $effort ]]; then
  session+=(--effort "$effort")
  unset CLAUDE_CODE_EFFORT_LEVEL # it would come before the option
fi
[[ -z $resume ]] || session+=("--resume=$resume")
# The arguments come first, because --allowedTools takes every word after it.
session+=("$@" --permission-mode acceptEdits --allowedTools "${allowed[@]}")
if [[ $mode == screen ]]; then
  # The agent reads the terminal, so the prompt is an argument.
  prompt='<prompt>'
  [[ -n $dry_run ]] || prompt=$(cat)
  session+=(-- "$prompt")
fi

if [[ -n $dry_run ]]; then
  show "${session[@]}"
  exit 0
fi
if [[ $mode == screen ]]; then
  { exec </dev/tty; } 2>/dev/null || { echo "claude.sh: there is no terminal for the session" >&2; exit 1; }
fi
if [[ -n ${PL_USAGE_FILE:-}${PL_SESSION_FILE:-} ]]; then
  # spl starts the session then, shows what it says and appends the lines. It cannot read a screen.
  [[ $mode == screen || ! -x ${PL_USAGE_READER:-} ]] || exec "$PL_USAGE_READER" usage claude "${session[@]}"
  # Without spl nothing is known. The session does not learn of the files.
  [[ -z ${PL_USAGE_FILE:-} ]] || { printf '{"task":"%s","stage":"%s","tool":"claude","model":null,"tokens_in":null,"tokens_out":null,%s}\n' \
    "${PL_TASK:-}" "${PL_STAGE:-}" '"cost_usd":null,"cost_source":null' >>"$PL_USAGE_FILE"; } 2>/dev/null || true
  unset PL_USAGE_FILE PL_USAGE_READER PL_SESSION_FILE
fi
exec "${session[@]}"
