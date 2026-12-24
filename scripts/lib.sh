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
