#!/usr/bin/env bash
# scripts/red.sh <before> <after> [<exceptions>]
# Decides if red is valid from two test reports: one from before the tests of a task were
# written, and one with them. The file with exceptions has one test ID on each line. Changes
# nothing. The exit code is 0 if red is valid. Otherwise it is 1, with one reason on each line.
set -euo pipefail

die() { echo "red: $*" >&2; exit 1; }

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

(($# == 2 || $# == 3)) || die "usage: red.sh <before> <after> [<exceptions>]"
for file in "$@"; do
  [[ -f $file && -r $file ]] || die "$file is not a file that can be read"
done

valid=1
for file in "$1" "$2"; do
  reason=$(invalid_reason <"$file")
  [[ -z $reason ]] || { echo "$file is not valid: $reason"; valid=0; }
done
((valid)) || exit 1

# Every line gets the name of its file, because a file can be empty. IDs are only compared as
# whole texts, and are at the end of each reason, because they can have any characters.
{
  awk '{ print "before\t" $0 }' <"$1"
  awk '{ print "after\t" $0 }' <"$2"
  [[ $# == 2 ]] || awk '{ print "exception\t" $0 }' <"$3"
} | LC_ALL=C awk '
  function reject(text) { print text; rejected = 1 }
  {
    tab = index($0, "\t")
    file = substr($0, 1, tab - 1)
    line = substr($0, tab + 1)
    if (file == "exception") { exception[line] = 1; next }
    tab = index(line, "\t")
    if (!tab) next # complete
    result = substr(line, 1, tab - 1)
    id = substr(line, tab + 1)
    if (file == "before") { before[id] = result; old[++olds] = id }
    else { after[id] = result; now[++nows] = id }
  }
  END {
    for (i = 1; i <= olds; i++) {
      id = old[i]
      if (before[id] == "failed" || before[id] == "error")
        reject(before[id] " already before the change: " id)
      if (!(id in after) && !(id in exception)) reject("an earlier test is gone: " id)
    }
    for (i = 1; i <= nows; i++) {
      id = now[i]
      result = after[id]
      if (result == "failed") {
        if (!(id in before) || before[id] == "passed") red = 1
      } else if (result == "error") reject("error, the test could not run: " id)
      else if (id in exception) continue
      else if (!(id in before)) reject("a new test did not fail, it is " result ": " id)
      else if (result == "skipped" && before[id] != "skipped")
        reject("an earlier test became skipped: " id)
    }
    if (!red) reject("no test failed that is new or that passed before")
    exit rejected
  }'
