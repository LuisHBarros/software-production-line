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
  expect_seen "two  words"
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
  expect_seen "two  words"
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
  expect_seen "two  words"
  [[ $(<"$T/problems") == "a problem" ]] || fail "nothing else on stderr"
}
test_claude_without_a_place_for_its_usage() { no_place_for_the_usage claude; }
test_codex_without_a_place_for_its_usage() { no_place_for_the_usage codex; }

run_tests
