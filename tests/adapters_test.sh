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

run_tests
