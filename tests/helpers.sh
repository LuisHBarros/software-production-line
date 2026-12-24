# shellcheck shell=bash
# shellcheck disable=SC2016 # code for the stubs, expanded there
# Sourced by every tests/*_test.sh, which defines functions called test_* and ends with
# run_tests. Each one runs in its own subshell and in its own temporary directory, $T.

# shellcheck disable=SC2034 # the test files use it
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
unset PRODUCTION_LINE_DIR

run_tests() {
  local name=${0##*/} tests t work failed=0
  mapfile -t tests < <(declare -F | sed -n 's/^declare -f \(test_.*\)/\1/p')
  ((${#tests[@]})) || { echo "$name: there are no tests"; return 1; }
  work=$(mktemp -d)
  # shellcheck disable=SC2064 # $work is local
  trap "rm -rf '$work'" EXIT
  for t in "${tests[@]}"; do
    while (($(jobs -rp | wc -l) >= 6)); do wait -n; done
    mkdir "$work/$t"
    {
      set +e
      (
        set -euo pipefail
        T=$work/$t
        cd "$T"
        "$t"
      ) >"$work/$t.log" 2>&1
      echo $? >"$work/$t.code"
    } &
  done
  wait
  for t in "${tests[@]}"; do
    [[ $(<"$work/$t.code") == 0 ]] && continue
    failed=$((failed + 1))
    echo "--- FAIL $name $t"
    sed 's/^/    /' "$work/$t.log"
  done
  echo "$name: $((${#tests[@]} - failed)) of ${#tests[@]} passed"
  ((failed == 0))
}

# A repository on a feature branch. Its check passes if every tests/<id> has the same
# content in src/<id>, so a test can fail and pass without any language.
project() {
  git init -q -b master "$T/project"
  cd "$T/project"
  git config user.name test
  git config user.email test@example.com
  git config commit.gpgsign false
  mkdir -p docs/f src tests
  touch src/.keep tests/.keep
  project_md docs "Features: docs"
  echo "# Plan" >docs/f/PLAN.md
  cat >check.sh <<'SH'
#!/usr/bin/env bash
for t in tests/*; do
  [[ -f $t ]] || continue
  cmp -s "$t" "src/${t##*/}" || { echo "check: $t fails"; exit 1; }
done
SH
  chmod +x check.sh
  tasks "- [ ] T01 — First"
  git add -A
  git commit -qm "start"
  git switch -qc feature/x
  stubs
}

tasks() { printf '%s\n' "$@" >docs/f/TASKS.md; }

# The stubs, first in PATH. on <stage> <code> replaces what the agent does in a stage.
stubs() {
  export STUB=$T/stub
  mkdir -p "$STUB/bin"
  : >"$STUB/sessions"
  on test 'echo "$id" >"tests/$id"; commit'
  on build 'cp "tests/$id" "src/$id"; tick; commit'
  on fix 'echo "$id" >"tests/$id"; commit; cp "tests/$id" "src/$id"; tick; commit'
  cat >"$STUB/bin/claude" <<'SH'
#!/usr/bin/env bash
prompt=$(cat)
id=$(grep -oEm1 '\b(T[0-9]+|FIX-[0-9]+)\b' <<<"$prompt" | head -n 1)
case $prompt in
  *"Implement tests for"*) stage=test ;;
  *"approved fix task"*) stage=fix ;;
  *) stage=build ;;
esac
echo "$id $stage" >>"$STUB/sessions"
tick() { sed -i "s/^- \[ \] $id /- [x] $id /" docs/f/TASKS.md; }
commit() { git add -A && git commit -qm "$id $stage"; }
. "$STUB/$stage"
SH
  printf '#!/usr/bin/env bash\nexec ./check.sh\n' >"$STUB/bin/make"
  printf '#!/usr/bin/env bash\n' >"$STUB/bin/golangci-lint"
  chmod +x "$STUB"/bin/*
}

# An empty repository, for the tests that need no loop. Goes to its root.
repository() {
  git init -q -b main "$T/repo"
  cd "$T/repo"
}

# project_md <directory> ["Key: value"…]: a complete PROJECT.md, with these settings changed.
project_md() {
  local file=$1/PROJECT.md change
  mkdir -p "$1"
  cat >"$file" <<MD
# Project

- Status: APPROVED
- Discovered at: 0123456789abcdef0123456789abcdef01234567

## Settings

- Check: ./check.sh
- Base branch: main
- Test paths: tests/
- Gate paths: check.sh
- Allowed commands: bash
- Sources: check.sh
- Features: $1/features
- Learnings: $1/LEARNINGS.md

## Tests

- Conventions: one file for each function (check.sh:1)
MD
  for change in "${@:2}"; do
    change=$change awk '
      BEGIN { new = ENVIRON["change"]; key = "- " substr(new, 1, index(new, ":")) }
      index($0, key) == 1 { $0 = "- " new } { print }' "$file" >"$file.new"
    mv "$file.new" "$file"
  done
}

on() { printf '%s\n' "$2" >"$STUB/$1"; }

# Runs the loop. Afterwards $code is its exit code and $out all that it printed.
ralph() {
  code=0
  out=$(PATH="$STUB/bin:$PATH" "$root/scripts/ralph.sh" "$@" 2>&1) || code=$?
  echo "$out"
}

# The same for any other command.
run() {
  code=0
  out=$("$@" 2>&1) || code=$?
  echo "$out"
}

fail() { echo "expected: $*"; exit 1; }
expect_code() { [[ $code == "$1" ]] || fail "exit code $1, not $code"; }
expect_out() { [[ $out == *"$1"* ]] || fail "the output has: $1"; }
expect_sessions() {
  [[ $(paste -sd, "$STUB/sessions") == "$1" ]] ||
    fail "sessions $1, not $(paste -sd, "$STUB/sessions")"
}
