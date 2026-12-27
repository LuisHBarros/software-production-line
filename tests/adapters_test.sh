#!/usr/bin/env bash
# The adapters, with stubs that record how the real commands are started.
# shellcheck disable=SC2016 # code for the stubs, expanded there
# shellcheck source=helpers.sh
. "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

check=/line/scripts/check.sh

# A repository, and a command $1 that records its arguments, stdin and directory.
agent() {
  repository
  mkdir "$T/bin"
  cat >"$T/bin/$1" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$T/arguments"
cat >"$T/stdin"
pwd -P >"$T/directory"
exit "${EXIT:-0}"
SH
  chmod +x "$T/bin/$1"
  export T PATH=$T/bin:$PATH PL_TASK=T01 PL_STAGE=2-test
  export PL_ALLOWED_COMMANDS=$'make\ngo test\n'$check
}

# The prompt has what a shell could change on the way.
start() { # <adapter> <arguments>…
  printf '%s\n' '# Stage "2"' '' '- $HOME `date` \n *' >"$T/prompt"
  code=0
  "$root/adapters/$1.sh" "${@:2}" <"$T/prompt" || code=$?
}

expect_prompt() { diff "$T/prompt" "$T/stdin" || fail "the prompt on stdin"; }

expect_in_order() { # <argument> <the next one>
  [[ $'\n'$(<"$T/arguments")$'\n' == *$'\n'"$1"$'\n'"$2"$'\n'* ]] || fail "the arguments $1 $2"
}

# <text>: anywhere in the arguments, as they may be one list or several arguments.
expect_argument() { grep -qF -e "$1" "$T/arguments" || fail "an argument with $1"; }
expect_no_argument() { ! grep -qF -e "$1" "$T/arguments" || fail "no argument with $1"; }

test_claude_starts_a_session() {
  agent claude
  start claude
  expect_code 0
  expect_prompt
  grep -qx -e -p "$T/arguments" || fail "claude -p"
  expect_in_order --permission-mode acceptEdits
  [[ $(<"$T/directory") == "$(pwd -P)" ]] || fail "the session in the current directory"
}

test_claude_allows_only_what_the_project_allows() {
  local command
  agent claude
  start claude
  grep -qxE -e '--allowed(Tools|-tools)(=.*)?' "$T/arguments" || fail "--allowedTools"
  for command in make "go test" "$check" \
    "git status" "git diff" "git log" "git show" "git add" "git commit"; do
    expect_argument "Bash($command:*)"
  done
  [[ $(grep -o 'Bash([^)]*)' "$T/arguments" | wc -l) == 9 ]] || fail "9 commands"
  expect_no_argument dangerously
}

test_claude_gets_the_arguments() {
  agent claude
  start claude --model big --append-system-prompt "two words"
  expect_code 0
  expect_in_order --model big
  expect_in_order --append-system-prompt "two words"
}

test_claude_returns_the_exit_code() {
  agent claude
  EXIT=7 start claude
  expect_code 7
}

# expect_directory <path>: exactly this path, alone or in a list, not one below it.
expect_directory() {
  local path
  path=$(cd "$1" && pwd -P)
  sed 's/^/ /; s/$/ /' "$T/arguments" | grep -F -e "$path" |
    awk -v path="$path" '{
      while (i = index($0, path)) {
        if (substr($0, i - 1, 1) ~ /[ "=,\[\047]/ &&
          substr($0, i + length(path), 1) ~ /[ ",\]\047]/) found = 1
        $0 = substr($0, i + length(path))
      }
    } END { exit !found }' || fail "$path is writable"
}

test_codex_starts_a_session() {
  agent codex
  start codex
  expect_code 0
  expect_prompt
  [[ $(head -n 1 "$T/arguments") == exec ]] || fail "codex exec"
  expect_argument workspace-write
  expect_no_argument danger
  expect_directory .git
  [[ $(<"$T/directory") == "$(pwd -P)" ]] || fail "the session in the current directory"
}

# Commits in a worktree write to its own Git directory and to the one of the repository.
test_codex_can_commit_in_a_worktree() {
  agent codex
  git -c user.name=test -c user.email=test@example.com commit -q --allow-empty -m start
  git worktree add -q -b work "$T/work tree"
  cd "$T/work tree"
  start codex
  expect_code 0
  expect_directory "$T/repo/.git"
  expect_directory "$(git rev-parse --absolute-git-dir)"
  [[ $(<"$T/directory") == "$(pwd -P)" ]] || fail "the session in the worktree"
}

test_codex_gets_the_arguments() {
  agent codex
  start codex --model big -c 'model_reasoning_effort="high"'
  expect_code 0
  expect_prompt
  expect_in_order --model big
  expect_in_order -c 'model_reasoning_effort="high"'
}

test_codex_returns_the_exit_code() {
  agent codex
  EXIT=7 start codex
  expect_code 7
}

# With PL_USAGE_FILE the adapter appends a line with the tokens and the cost of the session. spl reads them
# from what the agent prints, and PL_USAGE_READER is its path.

unknown='"model":null,"tokens_in":null,"tokens_out":null,"cost_usd":null,"cost_source":null'

in_words="two  words" # what a speaker says without that format

# Like agent, but it also prints what the real one does, in the format that it is asked for.
speaker() { # <command>
  local tool=$1
  agent "$tool"
  export RECORDED=$root/spl/internal/agents/testdata/$tool.jsonl
  cat >"$T/bin/$tool" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$T/arguments"
cat >"$T/stdin"
env | grep ^PL_ | cut -d= -f1 | sort >"$T/variables"
echo "a problem" >&2
case " $* " in
  *" silent "*) ;;
  *" stream-json "* | *" --json "*) cat "$RECORDED" ;;
  *) printf 'two  words' ;;
esac
exit "${EXIT:-0}"
SH
  export PL_USAGE_FILE=$T/usage
}

# Compiles spl, which reads what the agent prints.
reader() {
  PL_USAGE_READER=$T/spl
  export PL_USAGE_READER
  go build -C "$root/spl" -buildvcs=false -o "$PL_USAGE_READER" ./cmd/spl
}

starts() { start "$@" >"$T/out" 2>"$T/problems"; }

# <stdout>: and the agent did not learn of the file.
expect_seen() {
  local words=$1
  [[ $(<"$T/out") == "$words" ]] || fail "$words on stdout, not $(<"$T/out")"
  grep -qx "a problem" "$T/problems" || fail "stderr of the agent, not $(<"$T/problems")"
  ! grep PL_USAGE "$T/variables" || fail "no variable for the usage"
}

# <tool> <the fields after it>: the only line in the file.
expect_usage() {
  local tool=$1 fields=$2 want
  want="{\"task\":\"T01\",\"stage\":\"2-test\",\"tool\":\"$tool\",$fields}"
  [[ $(<"$PL_USAGE_FILE") == "$want" ]] || fail "$want in the usage file, not $(<"$PL_USAGE_FILE")"
}

same_without_a_usage_file() { # <tool>
  local tool=$1
  speaker "$tool"
  unset PL_USAGE_FILE
  EXIT=7 starts "$tool" --model big
  expect_code 7
  expect_prompt
  expect_seen "$in_words"
  [[ $(<"$T/problems") == "a problem" ]] || fail "nothing else on stderr"
  expect_no_argument json
  [[ ! -e $T/usage ]] || fail "no usage file"
}
test_claude_is_the_same_without_a_usage_file() { same_without_a_usage_file claude; }
test_codex_is_the_same_without_a_usage_file() { same_without_a_usage_file codex; }

test_claude_reports_its_usage() {
  speaker claude
  reader
  starts claude --model big
  expect_code 0
  expect_prompt
  expect_in_order --model big
  expect_in_order --permission-mode acceptEdits
  expect_argument "Bash(go test:*)"
  expect_seen $'The test is committed.\nIt fails as it should.'
  expect_usage claude '"model":"claude-opus-5","tokens_in":35009,"tokens_out":850,'\
'"cost_usd":0.12345678949999999,"cost_source":"estimated"'
}

test_codex_reports_its_usage() {
  speaker codex
  reader
  starts codex --model big
  expect_code 0
  expect_prompt
  [[ $(head -n 1 "$T/arguments") == exec && $(tail -n 1 "$T/arguments") == - ]] || fail "codex exec … -"
  expect_in_order --model big
  expect_argument workspace-write
  expect_seen "Repo contains docs, sdk, and examples directories."
  expect_usage codex '"model":null,"tokens_in":24763,"tokens_out":122,"cost_usd":null,"cost_source":null'
}

# Unknown is null and not 0.
no_usage() { # <tool>
  local tool=$1
  speaker "$tool"
  reader
  EXIT=7 starts "$tool" silent
  expect_code 7
  expect_seen ""
  expect_usage "$tool" "$unknown"
}
test_claude_without_usage_is_unknown() { no_usage claude; }
test_codex_without_usage_is_unknown() { no_usage codex; }

test_each_session_adds_a_line() {
  speaker claude
  reader
  starts claude
  PL_STAGE=3-build starts claude
  [[ $(cut -d, -f1,2 "$T/usage") == '{"task":"T01","stage":"2-test"'$'\n''{"task":"T01","stage":"3-build"' ]] ||
    fail "two lines, not $(<"$T/usage")"
}

# A person can also set only PL_USAGE_FILE. Then nothing can read what the agent prints.
without_a_reader() { # <tool> <path of the reader>
  local tool=$1 reader=$2
  speaker "$tool"
  export PL_USAGE_READER=$reader
  EXIT=7 starts "$tool" --model big
  expect_code 7
  expect_seen "$in_words"
  expect_no_argument json
  expect_usage "$tool" "$unknown"
}
test_claude_without_a_reader_is_unknown() { without_a_reader claude ""; }
test_codex_without_a_reader_is_unknown() { without_a_reader codex ""; }
test_claude_with_a_reader_that_is_gone() { without_a_reader claude "$T/none"; }
test_codex_with_a_reader_that_is_gone() { without_a_reader codex "$T/none"; }

no_place_for_the_usage() { # <tool>
  local tool=$1
  speaker "$tool"
  export PL_USAGE_FILE=$T/none/usage
  starts "$tool"
  expect_code 0
  expect_seen "$in_words"
  [[ $(<"$T/problems") == "a problem" ]] || fail "nothing else on stderr"
}
test_claude_without_a_place_for_its_usage() { no_place_for_the_usage claude; }
test_codex_without_a_place_for_its_usage() { no_place_for_the_usage codex; }

# With PL_SESSION_FILE spl also writes there what the session does.

events_alone() { # <tool> <words> <event>
  local tool=$1 words=$2 event=$3
  speaker "$tool"
  reader
  unset PL_USAGE_FILE
  export PL_SESSION_FILE=$T/events
  EXIT=7 starts "$tool" --model big
  expect_code 7
  expect_prompt
  expect_seen "$words"
  ! grep PL_SESSION "$T/variables" || fail "no variable for the events"
  grep -qxF "$event" "$T/events" || fail "$event in the events, not $(<"$T/events")"
  [[ $(tail -n 1 "$T/events") == '{"v":1,"event":"ended","task":"T01","stage":"2-test","cause":"unknown"}' ]] || fail "the end of the session"
  [[ ! -e $T/usage ]] || fail "no usage file"
}
test_claude_reports_what_it_does() {
  events_alone claude $'The test is committed.\nIt fails as it should.' '{"v":1,"event":"tool","task":"T01","stage":"2-test","name":"Bash","state":"started"}'
}
test_codex_reports_what_it_does() {
  events_alone codex "Repo contains docs, sdk, and examples directories." \
    '{"v":1,"event":"tool","task":"T01","stage":"2-test","name":"command_execution","state":"started"}'
}

events_and_usage() { # <tool>
  local tool=$1
  speaker "$tool"
  reader
  export PL_SESSION_FILE=$T/events
  starts "$tool"
  expect_code 0
  ! grep PL_ "$T/variables" | grep -v '^PL_\(ALLOWED_COMMANDS\|STAGE\|TASK\)$' || fail "no other variable"
  grep -q '^{"v":1,"event":"usage","task":"T01","stage":"2-test","tokens_in":' "$T/events" || fail "the tokens in the events"
  ! grep -q '"tokens_in":null' "$T/usage" || fail "the tokens in the usage file"
}
test_claude_reports_events_and_usage() { events_and_usage claude; }
test_codex_reports_events_and_usage() { events_and_usage codex; }

# Then nothing reads what the agent prints. It runs as without the variable.
no_events() { # <tool>
  local tool=$1
  speaker "$tool"
  unset PL_USAGE_FILE
  export PL_SESSION_FILE=$T/events
  for PL_USAGE_READER in "" "$T/none"; do
    export PL_USAGE_READER
    EXIT=7 starts "$tool" --model big
    expect_code 7
    expect_seen "$in_words"
    [[ $(<"$T/problems") == "a problem" ]] || fail "nothing else on stderr"
    expect_no_argument json
    ! grep PL_SESSION "$T/variables" || fail "no variable for the events"
    [[ ! -e $T/events && ! -e $T/usage ]] || fail "no file"
  done
}
test_claude_without_a_reader_has_no_events() { no_events claude; }
test_codex_without_a_reader_has_no_events() { no_events codex; }

# The contract that lets spl choose the model and the effort, hold a conversation, and ask first what would run.

test_both_adapters_name_their_contract() {
  local tool
  for tool in claude codex; do
    grep -qx '# production-line-adapter: 2' "$root/adapters/$tool.sh" || fail "the line in $tool.sh"
  done
}

not_started() { [[ ! -e $T/arguments ]] || fail "no session, but one got $(<"$T/arguments")"; }

# claude_words and codex_words <model> <effort> <mode> <session>: what the command gets, in words.
claude_words() {
  words=(-p)
  [[ $3 != screen ]] || words=()
  [[ -z $1 ]] || words+=(--model "$1")
  [[ -z $2 ]] || words+=(--effort "$2")
  [[ -z $4 ]] || words+=("--resume=$4")
  words+=(--verbose --permission-mode acceptEdits --allowedTools "Bash(make:*)" "Bash(go test:*)" "Bash($check:*)")
  words+=("Bash(git status:*)" "Bash(git diff:*)" "Bash(git log:*)" "Bash(git show:*)")
  words+=("Bash(git add:*)" "Bash(git commit:*)")
  [[ $3 != screen ]] || words+=(-- "$prompt")
}
codex_words() {
  words=(exec)
  [[ $3 != screen ]] || words=()
  [[ -n $4 ]] || words+=(--sandbox workspace-write)
  words+=(-c "sandbox_workspace_write.writable_roots=[\"$(pwd -P)/.git\"]")
  [[ -z $1 ]] || words+=(--model "$1")
  [[ -z $2 ]] || words+=(-c "model_reasoning_effort=\"$2\"")
  words+=(--verbose)
  [[ -z $4 ]] || words+=(--sandbox workspace-write resume "$4")
  if [[ $3 == screen ]]; then words+=(-- "$prompt"); else words+=(-); fi
}

expect_words() { # <what is started>
  [[ $(<"$T/arguments") == "$(printf '%s\n' "${words[@]}")" ]] ||
    fail "$1 with ${words[*]}, not with $(<"$T/arguments")"
}

# Every combination. An empty variable is like none, and none of them gives the command line of before. The
# command of the dry run is a line for a shell, so it runs here too, and starts the same.
every_command_line() { # <tool>
  local tool=$1 model effort mode session prompt words
  agent "$tool"
  for model in "" big; do for effort in "" high; do for mode in "" turn screen; do for session in "" 0199-a2; do
    export PL_MODEL=$model PL_EFFORT=$effort PL_INTERACTIVE=$mode PL_RESUME=$session
    prompt='<prompt>'
    "${tool}_words" "$model" "$effort" "$mode" "$session"
    rm -f "$T/arguments"
    PL_DRY_RUN=1 start "$tool" --verbose >"$T/out"
    expect_code 0
    not_started
    [[ $(wc -l <"$T/out") == 1 ]] || fail "one line, not $(<"$T/out")"
    eval "$(<"$T/out")" </dev/null
    expect_words "the command of the dry run"
    [[ $mode != screen ]] || continue
    rm "$T/arguments"
    start "$tool" --verbose
    expect_code 0
    expect_words "$tool"
    expect_prompt
  done; done; done; done
}
test_claude_gets_every_command_line() { every_command_line claude; }
test_codex_gets_every_command_line() { every_command_line codex; }

# For Codex every word after -i is an image, until the next option. Then it would start another conversation.
test_codex_goes_on_after_an_image() {
  local mode
  agent codex
  export PL_RESUME=0199-a2
  for mode in "" turn screen; do
    PL_INTERACTIVE=$mode PL_DRY_RUN=1 start codex -i a.png >"$T/out"
    eval "$(<"$T/out")" </dev/null
    [[ $(<"$T/arguments") == *$'\n-i\na.png\n--'* ]] || fail "an option after the image"
    [[ $(<"$T/arguments") == *$'\nresume\n0199-a2\n-'* ]] || fail "the session, not $(<"$T/arguments")"
  done
  PL_INTERACTIVE=turn start codex -i a.png
  expect_prompt
  [[ $(tail -n 7 "$T/arguments") == $'-i\na.png\n--sandbox\nworkspace-write\nresume\n0199-a2\n-' ]] || fail "a turn"
}

test_a_dry_run_is_easy_to_read() {
  agent claude
  export PL_ALLOWED_COMMANDS=make PL_MODEL=big PL_DRY_RUN=1
  [[ $(start claude --append-system-prompt "it's two") == "claude -p --model big --append-system-prompt 'it'\\''s two' \
--permission-mode acceptEdits --allowedTools 'Bash(make:*)' 'Bash(git status:*)' 'Bash(git diff:*)' \
'Bash(git log:*)' 'Bash(git show:*)' 'Bash(git add:*)' 'Bash(git commit:*)'" ]] || fail "quotes only where they are needed"
  start claude --append-system-prompt $'two\n$lines' "" >"$T/out"
  [[ $(wc -l <"$T/out") == 1 ]] || fail "one line, not $(<"$T/out")"
  eval "$(<"$T/out")" </dev/null
  [[ $(sed -n 4,8p "$T/arguments") == $'--append-system-prompt\ntwo\n$lines\n\n--permission-mode' ]] || fail "the same arguments"
}

# <tool> <option> <arguments>…: is refused, also in a dry run, and nothing starts or counts as a session.
refuses() {
  local tool=$1 option=$2 dry
  local -x PL_USAGE_FILE=$T/usage
  shift 2
  for dry in "" 1; do
    PL_DRY_RUN=$dry starts "$tool" "$@"
    [[ $code == 64 ]] || fail "$tool $* ends with 64, not $code"
    [[ $(<"$T/problems") == "unsupported: $option" ]] || fail "unsupported: $option, not $(<"$T/problems")"
    [[ ! -s $T/out && ! -e $T/usage ]] || fail "nothing else"
    not_started
  done
}

refuses_values() { # <tool>
  local tool=$1
  agent "$tool"
  PL_EFFORT=huge refuses "$tool" "effort huge"
  PL_EFFORT='high low' refuses "$tool" "effort 'high low'"
  PL_EFFORT=, refuses "$tool" "effort ,"
  PL_INTERACTIVE=1 refuses "$tool" "interactive 1"
  # These would be options of the tool.
  PL_MODEL=--yolo refuses "$tool" "model --yolo"
  PL_RESUME=--last refuses "$tool" "resume --last"
  # No value reaches the terminal as it is.
  PL_EFFORT=$'\e[2J\nhigh' refuses "$tool" "effort \$'\\E[2J\\nhigh'"
  PL_MODEL=$'-\e[2J' refuses "$tool" "model \$'-\\E[2J'"
  PL_RESUME=$'-\nx' refuses "$tool" "resume \$'-\\nx'"
  PL_INTERACTIVE=$'turn\n' refuses "$tool" "interactive \$'turn\\n'"
}
test_claude_refuses_values() { refuses_values claude; }
test_codex_refuses_values() { refuses_values codex; }

test_claude_refuses_a_second_model_or_effort() {
  agent claude
  export PL_MODEL=big
  refuses claude --model --verbose --model small
  refuses claude --model --model=small
  PL_EFFORT=high refuses claude --effort --effort low
  # The other one is still free.
  start claude --effort low
  expect_code 0
  expect_in_order --model big
  expect_in_order --effort low
}

test_codex_refuses_a_second_model_or_effort() {
  local effort=model_reasoning_effort
  agent codex
  export PL_MODEL=big
  refuses codex --model --model small
  refuses codex --model --model=small
  refuses codex -m -m small
  refuses codex -m -msmall
  refuses codex "-c model" -c 'model="small"'
  refuses codex "-c model" -cmodel=small
  refuses codex "-c model" -c=model=small
  refuses codex "--config model" --search --config 'model = "small"'
  refuses codex "--config model" --config=model=small
  start codex -c model_provider=own -c "$effort=low" --effort low
  expect_code 0
  expect_in_order --model big
  expect_in_order -c "$effort=low"
  rm "$T/arguments"
  export PL_MODEL='' PL_EFFORT=high
  refuses codex --effort --effort low
  refuses codex --effort --effort=low
  refuses codex "-c $effort" -c "$effort=low"
  refuses codex "--config $effort" "--config=$effort=low"
  start codex -m small -c "plan_mode_reasoning_effort=low"
  expect_code 0
  expect_in_order -m small
}

# claude_can and codex_can <installed>
claude_can() {
  printf '%s\n' "installed: $1" "models: any" "efforts: low, medium, high, xhigh, max" \
    "interactive: turn, screen" "resume: yes" "tokens: yes" "cost: yes"
}
codex_can() {
  printf '%s\n' "installed: $1" "models: any" "efforts: low, medium, high, xhigh, max, ultra" \
    "interactive: turn, screen" "resume: yes" "tokens: yes" "cost: no"
}

# Also without what a session needs, and before anything else that is asked.
capabilities() { # <tool>
  local tool=$1 command
  agent "$tool"
  unset PL_TASK PL_STAGE PL_ALLOWED_COMMANDS
  export PL_CAPABILITIES=1 PL_USAGE_FILE=$T/usage
  PL_DRY_RUN=1 PL_EFFORT=huge starts "$tool"
  expect_code 0
  diff <("${tool}_can" yes) "$T/out" || fail "what $tool can do"
  not_started
  # A PATH without the tool, and one with a file of its name that is not a program.
  mkdir "$T/system"
  for command in bash env cat git sort; do ln -s "$(type -P "$command")" "$T/system/$command"; done
  PATH=$T/system starts "$tool"
  expect_code 0
  diff <("${tool}_can" no) "$T/out" || fail "$tool is not installed"
  touch "$T/system/$tool"
  PATH=$T/system starts "$tool"
  expect_code 0
  diff <("${tool}_can" no) "$T/out" || fail "$tool is not a program"
  [[ ! -e $T/usage ]] || fail "no usage"
}
test_claude_says_what_it_can_do() { capabilities claude; }
test_codex_says_what_it_can_do() { capabilities codex; }

# spl can ask from a terminal, where nothing comes on stdin and nothing ends it.
answers_without_a_prompt() { # <tool>
  local tool=$1 variable open
  agent "$tool"
  mkfifo "$T/open"
  exec {open}<>"$T/open"
  export PL_INTERACTIVE=screen
  for variable in PL_CAPABILITIES PL_DRY_RUN; do
    env "$variable=1" "$timeout" 10 "$root/adapters/$tool.sh" <&"$open" >"$T/out" || fail "$variable ends"
    [[ -s $T/out ]] || fail "an answer with $variable"
    not_started
  done
}
test_claude_answers_without_a_prompt() { answers_without_a_prompt claude; }
test_codex_answers_without_a_prompt() { answers_without_a_prompt codex; }

# What spl asks of the adapter is not for the agent, whose tests can start adapters too.
only_the_adapter_learns_it() { # <tool>
  local tool=$1
  speaker "$tool"
  unset PL_USAGE_FILE
  export PL_MODEL=big PL_EFFORT=high PL_INTERACTIVE=turn PL_RESUME=0199-a2
  starts "$tool"
  expect_code 0
  [[ $(<"$T/variables") == $'PL_ALLOWED_COMMANDS\nPL_STAGE\nPL_TASK' ]] || fail "not $(<"$T/variables")"
}
test_claude_does_not_learn_the_contract() { only_the_adapter_learns_it claude; }
test_codex_does_not_learn_the_contract() { only_the_adapter_learns_it codex; }

# For Claude Code this variable comes before --effort, so the session would not have the effort of the preview.
test_claude_takes_the_effort_of_the_route() {
  agent claude
  cat >"$T/bin/claude" <<'SH'
#!/usr/bin/env bash
echo "${CLAUDE_CODE_EFFORT_LEVEL-none}" >"$T/effort"
SH
  export CLAUDE_CODE_EFFORT_LEVEL=low
  start claude
  [[ $(<"$T/effort") == low ]] || fail "the variable of the person without a route"
  PL_EFFORT=high start claude
  [[ $(<"$T/effort") == none ]] || fail "no other effort than the one of the route"
}

# The figures of a session that goes on are also those of its earlier turns.
turn_with_usage() { # <tool> <words>
  local tool=$1 words=$2
  speaker "$tool"
  reader
  export PL_MODEL=big PL_INTERACTIVE=turn
  starts "$tool"
  expect_code 0
  expect_prompt
  expect_seen "$words"
  ! grep -q '"tokens_in":null' "$PL_USAGE_FILE" || fail "the tokens of the first turn"
  rm "$PL_USAGE_FILE"
  PL_RESUME=0199-a2 starts "$tool"
  expect_code 0
  expect_prompt
  expect_seen "$words"
  expect_argument 0199-a2
  grep -q '"tokens_in":null' "$PL_USAGE_FILE" || fail "no tokens of the second turn"
}
test_claude_reports_the_usage_of_a_turn() { turn_with_usage claude $'The test is committed.\nIt fails as it should.'; }
test_codex_reports_the_usage_of_a_turn() { turn_with_usage codex "Repo contains docs, sdk, and examples directories."; }

# The agent has the terminal, and the prompt is an argument. Nothing reads what it prints there, so its usage
# is unknown.
on_the_screen() { # <tool>
  local tool=$1 prompt words session
  agent "$tool"
  cat >"$T/bin/$tool" <<'SH'
#!/usr/bin/env bash
[[ -t 0 && -t 1 && -t 2 && -z ${PL_SESSION_FILE-} ]] || exit 3
printf '%s\n' "$@" >"$T/arguments"
exit 7
SH
  printf '%s\n' '- $HOME `date` \n *' '' 'two  words' >"$T/prompt"
  prompt=$(<"$T/prompt")
  export PL_INTERACTIVE=screen PL_MODEL=big PL_USAGE_FILE=$T/usage PL_USAGE_READER=$T/bin/$tool
  export PL_SESSION_FILE=$T/events
  for session in "" 0199-a2; do
    code=0
    PL_RESUME=$session python3 -c 'import os, pty, sys
sys.exit(os.waitstatus_to_exitcode(pty.spawn(sys.argv[1:])))' \
      bash -c 'exec "$1" --verbose <"$2"' - "$root/adapters/$tool.sh" "$T/prompt" </dev/null >"$T/out" || code=$?
    [[ $code == 7 ]] || fail "exit code 7, not $code: $(<"$T/out")"
    "${tool}_words" big "" screen "$session"
    expect_words "$tool on the screen"
    expect_usage "$tool" "$unknown"
    rm "$T/arguments" "$T/usage"
  done
}
test_claude_uses_the_terminal() { on_the_screen claude; }
test_codex_uses_the_terminal() { on_the_screen codex; }

no_terminal() { # <tool>
  local tool=$1
  agent "$tool"
  export PL_INTERACTIVE=screen PL_USAGE_FILE=$T/usage
  code=0
  python3 -c 'import os, sys
os.setsid()
os.execv(sys.argv[1], sys.argv[1:])' "$root/adapters/$tool.sh" </dev/null >"$T/out" 2>&1 || code=$?
  expect_code 1
  [[ $(<"$T/out") == "$tool.sh: there is no terminal for the session" ]] || fail "why, not $(<"$T/out")"
  not_started
  [[ ! -e $T/usage ]] || fail "no usage"
}
test_claude_needs_a_terminal_for_its_screen() { no_terminal claude; }
test_codex_needs_a_terminal_for_its_screen() { no_terminal codex; }

test_the_readme_has_the_variables() {
  local variable
  for variable in PL_MODEL PL_EFFORT PL_CAPABILITIES PL_DRY_RUN PL_INTERACTIVE PL_RESUME \
    PL_SESSION_FILE; do
    grep -q "^| .*\`${variable}[\`=]" "$root/README.md" || fail "$variable in the table of the adapters"
  done
}

# A spl that names an adapter of the test, which records what it gets.
route() {
  agent spl
  mkdir "$T/a line"
  cp -R "$root/adapters" "$T/a line/adapters"
  cat >"$T/bin/spl" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$SPL_FRAMEWORK_DIR" "$#" "$@" >"$T/question"
[[ -z $(cat) ]] || { echo "spl took the prompt" >&2; exit 9; }
[[ -z ${REFUSES:-} ]] || { echo "PL_ADAPTER=$T/other=1.sh"; echo "spl: no" >&2; exit 1; }
printf '%s\n' "PL_ADAPTER=${ADAPTER-$T/other=1.sh}" "PL_MODEL=${MODEL-a=b}" "PL_EFFORT="
SH
  cat >"$T/other=1.sh" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$T/arguments"
cat >"$T/stdin"
env >"$T/variables"
exit "${EXIT:-0}"
SH
  chmod +x "$T/bin/spl" "$T/other=1.sh"
}

start_route() { # <arguments>…
  printf '%s\n' '# Stage "2"' '' '- $HOME `date` \n *' >"$T/prompt"
  code=0
  "$T/a line/adapters/route.sh" "$@" <"$T/prompt" >"$T/out" 2>&1 || code=$?
}

test_route_starts_the_adapter_that_spl_names() {
  local words="two  words"
  route
  export PL_ROUTE_FILE=$T/routes PL_ROUTE_FEATURE=docs/tips PL_MODEL=old PL_EFFORT=old
  start_route --model big "$words" ''
  expect_code 0
  expect_prompt
  diff "$T/arguments" <(printf '%s\n' --model big "$words" '') || fail "the arguments"
  diff "$T/question" <(printf '%s\n' "$(cd "$T/a line" && pwd)" 9 route resolve --format env -- --model big "$words" '') ||
    fail "the question to spl"
  # The effort is set and empty, so that an older one does not count.
  for variable in PL_MODEL=a=b PL_EFFORT= PL_TASK=T01 PL_STAGE=2-test; do
    grep -qx "$variable" "$T/variables" || fail "$variable"
  done
  ! grep -E '^(PL_SPL|PL_ROUTE_FILE|PL_ROUTE_FEATURE|SPL_FRAMEWORK_DIR)=' "$T/variables" || fail "the session learns of the route"

  MODEL='' start_route
  grep -qx PL_MODEL= "$T/variables" || fail "an empty model"
  EXIT=7 start_route
  expect_code 7
}

test_route_takes_the_spl_that_started_the_loop() {
  route
  mv "$T/bin/spl" "$T/my spl"
  PL_SPL="$T/my spl" start_route
  expect_code 0
  expect_prompt
  ! grep PL_SPL "$T/variables" || fail "the session learns of spl"

  rm "$T/stdin"
  PATH=$T/bin:/usr/bin:/bin start_route
  expect_code 1
  [[ $(<"$T/out") == "route.sh: there is no program spl, which knows the route" ]] || fail "the reason: $(<"$T/out")"
  [[ ! -e $T/stdin ]] || fail "no session"
}

# A copy, or a script that starts it, can be the tool that spl names. That would never end.
test_route_does_not_start_itself() {
  local tool line="$T/a line/adapters"
  route
  cp "$line/route.sh" "$line/copy.sh"
  printf '#!/usr/bin/env bash\n"%s" "$@"\n' "$line/route.sh" >"$line/starts it.sh"
  chmod +x "$line/starts it.sh"
  for tool in copy "starts it"; do
    code=0
    ADAPTER="$line/$tool.sh" timeout 5 "$line/route.sh" </dev/null >"$T/out" 2>&1 || code=$?
    expect_code 1
    [[ $(<"$T/out") == "route.sh: the tool of the route starts route.sh again, so no session would start" ]] ||
      fail "the reason: $(<"$T/out")"
  done
}

# A session can test a loop: another project, or another session of this one.
test_a_session_can_start_another_with_a_route() {
  route
  mkdir "$T/other project"
  printf '#!/usr/bin/env bash\n%s\n' '
if [[ $PWD != *"other project" ]]; then cd "$T/other project"; elif [[ $PL_STAGE == 2-test ]]; then export PL_STAGE=3-build
else echo "$PL_STAGE in $PWD" >"$T/last"; exit; fi
exec "$T/a line/adapters/route.sh"' >"$T/other=1.sh"
  start_route
  expect_code 0
  [[ $(<"$T/last") == "3-build in $T/other project" ]] || fail "the last session"
}

test_route_starts_nothing_without_a_route() {
  route
  REFUSES=1 start_route
  expect_code 1
  [[ $(<"$T/out") == "spl: no" ]] || fail "only the reason of spl"
  ADAPTER='' start_route
  expect_code 1
  # Nothing would answer these, and an older adapter would start a session.
  for variable in PL_DRY_RUN PL_CAPABILITIES; do
    local -x "$variable=1"
    start_route
    expect_code 64
    unset "$variable"
  done
  ! grep -qx '# production-line-adapter: 2' "$root/adapters/route.sh" || fail "it has no contract"
  [[ ! -e $T/stdin ]] || fail "no session"
}

run_tests
