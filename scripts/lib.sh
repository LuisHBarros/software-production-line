# shellcheck shell=bash
# Sourced by the other scripts, which have already changed to the root of the project.
# Reads PROJECT.md. The functions print errors to stderr and return 1; they never exit.

# The directory that has PROJECT.md.
project_dir() {
  local dir=${PRODUCTION_LINE_DIR:-}
  if [[ -n $dir ]]; then
    # Relative, because the callers compare it with the paths of Git.
    dir=${dir%/}
    dir=${dir#"$PWD"/}
    [[ -f $dir/PROJECT.md ]] || {
      echo "no PROJECT.md in $dir, the value of PRODUCTION_LINE_DIR" >&2
      return 1
    }
    echo "$dir"
    return
  fi
  for dir in .production-line docs; do
    [[ -f $dir/PROJECT.md ]] && { echo "$dir"; return; }
  done
  echo "no PROJECT.md in .production-line/ or docs/: run project-discovery first" >&2
  return 1
}

# setting <key>: the value of the first line "- <key>: value".
setting() {
  local dir value
  dir=$(project_dir) || return 1
  value=$(setting_in "$dir/PROJECT.md" "$1") || return 1
  [[ -n $value ]] || { echo "$dir/PROJECT.md: the setting $1 is missing" >&2; return 1; }
  printf '%s\n' "$value"
}

# optional_setting <key> <default>
optional_setting() {
  local dir value
  dir=$(project_dir) || return 1
  value=$(setting_in "$dir/PROJECT.md" "$1") || return 1
  printf '%s\n' "${value:-$2}"
}

# Use the same fresh lookup in the loop and the command wrappers.
command_path() { hash -r; type -P -- "$1"; }

# project_command <setting>: the words of the command in it, one per line. It is an error if the
# command cannot run. These messages start with the name of the script that asks.
project_command() {
  local value command path name=${0##*/}
  name=${name%.sh}
  value=$(setting "$1") || return 1
  # No shell reads the command, so these would not do what the person who approved it expects.
  [[ $value != *[\;\&\|\<\>\$\(\)\"\']* ]] || {
    echo "$name: $1 has shell operators or quotes: $value. Put them in a script and run that" >&2
    return 1
  }
  read -ra command <<<"$value"
  path=$(command_path "${command[0]}") || {
    echo "$name: ${command[0]} was not found or is not executable" >&2
    return 1
  }
  [[ -f $path && -x $path ]] || {
    echo "$name: ${command[0]} is not an executable file" >&2
    return 1
  }
  printf '%s\n' "${command[@]}"
}

# invalid_reason: why the test report on stdin is not valid, or nothing if it is. Without a
# locale, so that the same report gets the same answer everywhere.
invalid_reason() {
  LC_ALL=C awk '
    function invalid(text) { if (reason == "") reason = "line " (NR - 1) " " text }
    function check(line,   tab, result, id) {
      tab = index(line, "\t")
      result = tab ? substr(line, 1, tab - 1) : line
      id = tab ? substr(line, tab + 1) : ""
      if (result !~ /^(passed|failed|error|skipped)$/) {
        gsub(/[[:cntrl:]]/, "?", result)
        invalid("has an unknown result: " result)
      } else if (id == "") invalid("has an empty ID")
      else if (id ~ /[[:cntrl:]]/) invalid("has an ID with a control character")
      else if (id in seen) invalid("has an ID that is there twice: " id)
      seen[id] = 1
    }
    # The last line is no test.
    NR > 1 { check(last) }
    { last = $0 }
    END {
      if (last != "complete") reason = "the last line of the report is not: complete"
      else if (NR == 1) reason = "the report has no test"
      if (reason != "") print reason
    }'
}

# items <list>: the items of a list separated by commas, one per line.
items() {
  tr ',' '\n' <<<"$1" | sed -E 's/^[[:space:]]+//; s/[[:space:]]+$//; /^$/d'
}

# setting_in <file> <key>: the value, or nothing if it is missing or a <placeholder>.
setting_in() {
  key="- $2:" awk '
    index($0, ENVIRON["key"]) == 1 {
      value = substr($0, length(ENVIRON["key"]) + 1)
      gsub(/`/, "", value)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      if (value !~ /^<.*>$/) print value
      exit
    }' <"$1"
}

# task_fields: the fields of every task in the TASKS.md on stdin. Prints for each of their lines,
# separated by tabs: the task, the field, the line where the field starts, this line, the text,
# and the text exactly as it is in the file.
# The text can start after empty lines. It ends at the next field, heading or empty line.
task_fields() {
  awk '
    function print_line(text,   exact) {
      exact = text
      gsub(/`/, "", text)
      gsub(/[[:space:]]+/, " ", text)
      sub(/^ ?([-*+] )? */, "", text)
      sub(/ $/, "", text)
      if (text != "") started = 1
      print id "\t" field "\t" start "\t" NR "\t" text "\t" exact
    }
    /^- \[[ x]\] (T|FIX-)[0-9]+ +[^ ]/ {
      id = substr($0, 7)
      sub(/ .*/, "", id)
      field = ""
      next
    }
    /^#/ || /^[[:space:]]*([-*+]|[0-9]+[.)])[[:space:]]+\[ \]/ { field = ""; next }
    /^[[:space:]]*[A-Z][A-Za-z ]*:/ {
      field = $0
      sub(/^[[:space:]]+/, "", field)
      sub(/:.*/, "", field)
      start = NR
      started = 0
      if (id != "") print_line(substr($0, index($0, ":") + 1))
      next
    }
    /^[[:space:]]*$/ { if (started) field = ""; next }
    id != "" && field != "" { print_line($0) }'
}

# task_field <task> <field>: the lines of one of them.
task_field() {
  task_fields | id=$1 name=$2 awk -F '\t' '
    $1 == ENVIRON["id"] && $2 == ENVIRON["name"] && $5 != "" { print $5 }'
}

# red_exceptions <task>: the test IDs in its field Red exceptions, one per line. Backticks and
# spaces stay, also at the start and at the end, because they can be a part of an ID.
red_exceptions() {
  task_fields | id=$1 LC_ALL=C awk -F '\t' '
    $1 == ENVIRON["id"] && $2 == "Red exceptions" {
      first = $3 == $4
      sub(/^[^\t]*\t[^\t]*\t[^\t]*\t[^\t]*\t[^\t]*\t/, "")
      sub(/\r$/, "")
      if (/^[[:space:]]*$/ || (first && /^[[:space:]]*none[[:space:]]*$/)) next
      if (first) sub(/^[[:space:]]/, "")
      else {
        sub(/^[[:space:]]+/, "")
        sub(/^[-*+][[:space:]]/, "")
      }
      print
    }'
}

# decision <finding>: its Decision in the REVIEW.md on stdin.
decision() {
  id=$1 awk '
    /^##? / { inside = 0 }
    /^###? R-[0-9]+/ { sub(/[^A-Z0-9-].*/, "", $2); inside = $2 == ENVIRON["id"] }
    inside && /^- Decision:/ { sub(/^- Decision:[[:space:]]*/, ""); sub(/[[:space:]]+$/, ""); print }'
}

# ids <pattern>: the words on stdin that match it, one per line.
ids() { tr -cs 'A-Za-z0-9-' '\n' | { grep -xE "$1" || true; }; }
