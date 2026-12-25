#!/usr/bin/env bash
# .production-line/check-loop-variables.sh [<framework root>]
# A shared variable of the loop is declared in the lowest file that reads it. shellcheck says
# nothing if the reading file, or one below, also assigns the variable, or for some tests of an
# empty string. This reads the sources of the chain, without running them.
set -euo pipefail

root=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}

# The files of the chain from top to bottom. Each one loads the next.
chain=()
file=$root/scripts/ralph.sh
while [[ -f $file ]]; do
  chain+=("$file")
  next=$(sed -nE 's|^\. .*/([a-z]+\.sh)"$|\1|p' "$file")
  file=${next:+$root/scripts/loop/$next}
done
((${#chain[@]} > 1)) || { echo "check-loop-variables: no chain in $root/scripts" >&2; exit 1; }

awk '
  # The line without comments and without what is in single quotes, which Bash takes as it is.
  # quote is the quote that is open, also from an earlier line.
  function code(line,    out, i, c, before) {
    out = ""
    comment = 0
    for (i = 1; i <= length(line); i++) {
      c = substr(line, i, 1)
      if (quote == "\047") { if (c == "\047") quote = ""; continue }
      if (quote == "$") { # $'\''…'\'', where a backslash hides the next character
        if (c == "\\") i++
        else if (c == "\047") quote = ""
        continue
      }
      if (c == "\\") { i++; continue }
      before = i == 1 ? " " : substr(line, i - 1, 1)
      if (c == "\"") quote = quote == "\"" ? "" : "\""
      else if (quote == "") {
        if (c == "\047") { quote = before == "$" ? "$" : "\047"; continue }
        if (c == "#" && before ~ /[[:space:];(]/) { comment = 1; break }
      }
      out = out c
    }
    return out
  }

  function read_of(name) {
    if (!(name in local)) reads[name, depth] = 1
  }

  function identifiers(text) {
    while (match(text, /[A-Za-z_][A-Za-z0-9_]*/)) {
      read_of(substr(text, RSTART, RLENGTH))
      text = substr(text, RSTART + RLENGTH)
    }
  }

  # $name, ${name…}, [[ -v name, and the bare names in arithmetic and in let.
  function find_reads(line,    rest, found, i, c, open) {
    rest = line
    while (match(rest, /(\$[{]?[#!]?|-v )[A-Za-z_][A-Za-z0-9_]*/)) {
      found = substr(rest, RSTART, RLENGTH)
      sub(/^(\$[{]?[#!]?|-v )/, "", found)
      read_of(found)
      rest = substr(rest, RSTART + RLENGTH)
    }
    rest = line
    while ((i = index(rest, "((")) > 0) {
      rest = substr(rest, i + 2)
      open = 2
      for (i = 1; i <= length(rest) && open; i++) {
        c = substr(rest, i, 1)
        if (c == "(") open++
        if (c == ")") open--
      }
      identifiers(substr(rest, 1, i - 1))
    }
    rest = line # subscripts, and the offset and length of a slice
    while (match(rest, /[A-Za-z0-9_]\[[^]]*\](:[^}]*)?/)) {
      found = substr(rest, RSTART + 1, RLENGTH - 1)
      rest = substr(rest, RSTART + RLENGTH) # before identifiers, which changes RSTART
      identifiers(found)
    }
    rest = line # the offset and length of a scalar slice, but not a default as in ${v:-x}
    while (match(rest, /[$][{][A-Za-z_][A-Za-z0-9_]*:[^-=?+}][^}]*/)) {
      found = substr(rest, RSTART, RLENGTH)
      rest = substr(rest, RSTART + RLENGTH)
      sub(/^[^:]*:/, "", found)
      identifiers(found)
    }
    rest = line
    while (match(rest, /(^[[:space:]]*|[;{&|] *|(then|do|else|!) +)let +[^;&|}]*/)) {
      found = substr(rest, RSTART, RLENGTH)
      rest = substr(rest, RSTART + RLENGTH)
      sub(/^.*let +/, "", found)
      identifiers(found)
    }
    rest = line # a bare name on the left of a comparison
    while (match(rest, /([[][[]|&&|[|][|]) +(! +)?[A-Za-z_][A-Za-z0-9_]* +-(eq|ne|lt|le|gt|ge) /)) {
      found = substr(rest, RSTART, RLENGTH)
      rest = substr(rest, RSTART + RLENGTH)
      sub(/ +-.. $/, "", found)
      sub(/.* /, "", found)
      read_of(found)
    }
    rest = line
    while (match(rest, /-(eq|ne|lt|le|gt|ge) +[A-Za-z_][A-Za-z0-9_]*/)) {
      found = substr(rest, RSTART, RLENGTH)
      sub(/^-.. +/, "", found)
      read_of(found)
      rest = substr(rest, RSTART + RLENGTH)
    }
  }

  # The text without substitutions and quoted strings, whose spaces would look like more words.
  function without_values(text) {
    while (sub(/[$][{][^{}]*[}]/, "", text)) {}
    while (sub(/[$]?[(][^()]*[)]/, "", text)) {}
    gsub(/"[^"]*"/, "", text)
    return text
  }

  # The names in the local and declare statements of a function. declare -g is not local.
  function add_locals(line,    rest, words, word, n, i) {
    rest = without_values(line)
    while (match(rest, /(^|[;{&|] *| )(local|declare) /)) {
      rest = substr(rest, RSTART + RLENGTH)
      words = rest
      sub(/[;&|}].*/, "", words)
      if (words ~ /(^| )-[A-Za-z]*g/) continue
      n = split(words, word, /[[:space:]]+/)
      for (i = 1; i <= n; i++)
        if (word[i] ~ /^[A-Za-z_][A-Za-z0-9_]*([+]?=|$)/) {
          sub(/[+]?=.*/, "", word[i])
          local[word[i]] = 1
        }
    }
  }

  # The names that a line at the top level declares: every argument of declare, and every
  # assignment at the start of a statement.
  function add_declared(line,    part, parts, word, n, i, j, declares) {
    parts = split(without_values(line), part, /;/)
    for (j = 1; j <= parts; j++) {
      sub(/^[[:space:]]+/, "", part[j])
      declares = sub(/^declare[[:space:]]+/, "", part[j])
      n = split(part[j], word, /[[:space:]]+/)
      for (i = 1; i <= n; i++) {
        if (declares && word[i] ~ /^-/) continue
        if (word[i] !~ (declares ? "^[A-Za-z_][A-Za-z0-9_]*(=|$)" : "^[A-Za-z_][A-Za-z0-9_]*=")) break
        sub(/=.*/, "", word[i])
        declared[word[i]] = depth
      }
    }
  }

  FNR == 1 {
    depth++
    name_of[depth] = FILENAME
    sub(/.*\//, "", name_of[depth])
    quote = ""
    inside = 0
    split("", local)
    pending = ""
  }

  {
    if (pending == "") quoted = quote != ""
    line = pending code($0)
    # A backslash at the end goes on with the statement on the next line.
    if (!comment && match($0, /\\+$/) && RLENGTH % 2) {
      pending = line " "
      next
    }
    pending = ""
    body = inside
    if (!inside && !quoted) {
      if (line ~ /^[A-Za-z_][A-Za-z0-9_]*\(\) *[{]/) {
        split("", local)
        body = 1
        inside = line !~ /[}][[:space:]]*$/
        sub(/^[^{]*[{]/, "", line)
      } else {
        split("", local)
        add_declared(line)
      }
    } else if (!quoted && line ~ /^[}]/) {
      inside = 0
      split("", local)
    }
    if (body) add_locals(line)
    find_reads(line)
  }

  END {
    for (name in declared)
      for (below = declared[name] + 1; below <= depth; below++)
        if ((name, below) in reads) {
          printf "check-loop-variables: %s is declared in %s, but %s below it reads it\n", \
            name, name_of[declared[name]], name_of[below]
          failed = 1
        }
    exit failed
  }
' "${chain[@]}"
