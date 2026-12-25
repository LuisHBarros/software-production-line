#!/usr/bin/env bash
# scripts/artifacts.sh [feature-dir]
# Checks IDs, statuses and references in PROJECT.md and LEARNINGS.md, and in the files of
# <feature-dir> that exist. Prints each problem as "file:line: message" and then fails.
set -euo pipefail
shopt -s inherit_errexit # an error while checking must not look like "no problems"

die() { echo "artifacts: $*" >&2; exit 1; }

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"

# Every check runs awk with these functions, and with the path of the file in $file.
# shellcheck disable=SC2016 # code for awk
common='
  function problem(line, text) { print ENVIRON["file"] ":" line ": " text }
  function trim(text) { gsub(/^[[:space:]]+|[[:space:]]+$/, "", text); return text }
  function value(text) { sub(/^[^:]*:/, "", text); return trim(text) }
  function heading_id(  id) { id = $2; sub(/[^A-Z0-9-].*/, "", id); return id }
  # Is this one word of the list?
  function has(list, word) { return word ~ /^[^ ]+$/ && index(" " list " ", " " word " ") > 0 }
  function known(name, word) { return has(ENVIRON[name], word) }
'

# ids <kind> <file>: every ID of a kind, such as AC, that the file names. In one line.
ids() {
  [[ -f $2 ]] || return 0
  kind=$1 awk '
    BEGIN { id = "^" ENVIRON["kind"] "-[0-9]+$" }
    {
      count = split($0, words, /[^A-Za-z0-9-]+/)
      for (i = 1; i <= count; i++) if (words[i] ~ id) printf "%s ", words[i]
    }' <"$2"
}

# findings <REVIEW.md>: the IDs in its headings.
findings() {
  [[ -f $1 ]] || return 0
  awk "$common"'/^###? R-[0-9]+/ { printf "%s ", heading_id() }' <"$1"
}

# learnings_of <REVIEW.md>: the IDs of the findings that lead to a learning.
learnings_of() {
  [[ -f $1 ]] || return 0
  awk "$common"'
    /^##? / { id = "" }
    /^###? R-[0-9]+/ { id = heading_id() }
    id != "" && /^- Leads to:/ && value($0) == "learning" { printf "%s ", id }' <"$1"
}

# The line of a setting, or 1 if there is none.
line_of() {
  key="- $2:" awk '
    index($0, ENVIRON["key"]) == 1 { line = NR; exit }
    END { print line ? line : 1 }' <"$1"
}

# require <file> <key>…: reports the settings that are missing.
require() {
  local file=$1 key value
  for key in "${@:2}"; do
    value=$(setting_in "$file" "$key")
    [[ -n $value ]] || echo "$file:$(line_of "$file" "$key"): $key is missing"
  done
}

# check_status <file>: a status that is there is PROPOSED or APPROVED.
check_status() {
  local status
  status=$(setting_in "$1" Status)
  case $status in
    PROPOSED | APPROVED | '') ;;
    *) echo "$1:$(line_of "$1" Status): unknown Status $status: use PROPOSED or APPROVED" ;;
  esac
}

check_project() {
  require "$1" Status "Discovered at" Check "Test report" "Base branch" "Test paths" \
    "Gate paths" "Allowed commands" Sources Features Learnings
  check_status "$1"
}

check_plan() {
  require "$1" Status
  check_status "$1"
  # Only in this section: others may have a list with one line for each criterion.
  file=$1 awk "$common"'
    /^##? / { criteria = /^## Acceptance Criteria/ }
    criteria && /^[-*] AC-[0-9]+/ {
      id = heading_id()
      if (id in seen) problem(NR, id " is already on line " seen[id])
      else seen[id] = NR
    }' <"$1"
}

# check_tasks <TASKS.md> <PLAN.md> <REVIEW.md>
check_tasks() {
  local criteria findings learnings
  criteria=$(ids AC "$2")
  findings=$(findings "$3")
  learnings=$(learnings_of "$3")
  # First the file itself, and then what task_fields prints about it.
  file=$1 plan=$2 review=$3 criteria=$criteria findings=$findings learnings=$learnings \
    awk "$common"'
    !fields && /^- \[[ x]\] (T|FIX-)[0-9]+ +[^ ]/ {
      id = substr($0, 7)
      sub(/ .*/, "", id)
      if (id in seen) problem(NR, id " is already on line " seen[id])
      else {
        seen[id] = NR
        order[++tasks] = id
      }
      next
    }
    !fields && /^[[:space:]]*([-*+]|[0-9]+[.)])[[:space:]]+\[ \]/ {
      problem(NR, "an open box that is not a task: write \"- [ ] T01 — title\"")
    }
    !fields { next }

    {
      split($0, part, "\t")
      id = part[1]; field = part[2]; start = part[3]; line = part[4]; text = part[5]
      count = split(text, words, /[^A-Za-z0-9-]+/)
    }
    # An empty value or a scenario is fine. Without a test the reason is needed.
    field == "Regression test" && text != "" && !(start in tested) {
      tested[start] = 1
      if (tolower(text) ~ /^none([^a-z]|$)/ && text !~ /^none — [^ <]/)
        problem(line, "no regression test without a reason: write \"none — <reason>\"")
    }
    # An ID can have < and > in it, as in Store<Key>. A placeholder has nothing around them.
    field == "Red exceptions" && text ~ /^<[^<>]*>$/ {
      problem(line, "Red exceptions has a placeholder: write none, or one test ID on each line")
    }
    field == "Requirements" {
      for (i = 1; i <= count; i++)
        if (words[i] ~ /^AC-[0-9]+$/ && !known("criteria", words[i]))
          problem(line, words[i] " is not in " ENVIRON["plan"])
    }
    field == "Finding" {
      for (i = 1; i <= count; i++) {
        if (words[i] !~ /^R-[0-9]+$/) continue
        has_finding[id] = 1
        if (!known("findings", words[i]))
          problem(line, words[i] " is not in " ENVIRON["review"])
        if (known("learnings", words[i]))
          problem(line, words[i] " leads to a learning in " ENVIRON["review"] ", not to a fix")
      }
    }
    field == "Depends on" {
      if (!(start in needs)) needs[start] = 0
      for (i = 1; i <= count; i++) {
        if (words[i] == "none") needs[start] = 1
        if (words[i] !~ /^(T|FIX-)[0-9]+$/) continue
        needs[start] = 1
        if (!(words[i] in seen)) problem(line, "there is no task " words[i])
      }
    }

    END {
      for (i = 1; i <= tasks; i++)
        if (order[i] ~ /^FIX/ && !(order[i] in has_finding))
          problem(seen[order[i]], order[i] " has no Finding")
      for (start in needs)
        if (!needs[start])
          problem(start, "Depends on has no task: write none if there is none")
    }' - fields=1 <(task_fields <"$1") <"$1" | sort -t: -k2,2n -s
}

check_review() {
  file=$1 awk "$common"'
    function end_finding() {
      if (id != "" && !decided) problem(id_line, id " has no Decision")
      id = ""
    }
    /^###? R-[0-9]+/ {
      end_finding()
      id = heading_id()
      if (id in seen) problem(NR, id " is already on line " seen[id])
      else seen[id] = NR
      id_line = NR
      decided = 0
      next
    }
    /^##? / { end_finding() }
    id != "" && /^- Decision:/ {
      decided = 1
      if (!has("PENDING APPROVED REJECTED DEFERRED", value($0)))
        problem(NR, "unknown Decision " value($0))
    }
    id != "" && /^- Leads to:/ && value($0) != "learning" {
      problem(NR, "unknown value \"" value($0) "\" of Leads to: use learning, or leave out the line")
    }
    END { end_finding() }' <"$1"
}

# check_verification <VERIFICATION.md> <REVIEW.md>
check_verification() {
  local findings
  findings=$(findings "$2")
  file=$1 review=$2 findings=$findings awk "$common"'
    function end_finding() {
      if (id != "" && !verified) problem(id_line, id " has no Status")
      id = ""
    }
    /^###? R-[0-9]+/ {
      end_finding()
      id = heading_id()
      if (id in seen) problem(NR, id " is already on line " seen[id])
      else seen[id] = NR
      if (!known("findings", id)) problem(NR, id " is not in " ENVIRON["review"])
      id_line = NR
      verified = 0
      next
    }
    /^##? / { end_finding() }
    id != "" && /^(- )?Status:/ {
      verified = 1
      if (!has("RESOLVED PARTIALLY_RESOLVED UNRESOLVED INVALID BLOCKED", value($0)))
        problem(NR, "unknown Status " value($0))
    }
    END { end_finding() }' <"$1"
}

check_learnings() {
  file=$1 awk "$common"'
    function missing(text) {
      gsub(/`/, "", text)
      return text == "" || tolower(text) == "none" || text ~ /^<.*>$/
    }
    function end_learning() {
      if (id == "") return
      if (status == "") problem(id_line, id " has no Status")
      if (occurrences != cited)
        problem(occurrences_line, "Occurrences is \"" occurrences "\", the evidence has " cited)
      if (status == "ENFORCED") {
        if (missing(mechanism)) problem(id_line, id " is ENFORCED without a Mechanism")
        if (missing(commit)) problem(id_line, id " is ENFORCED without an Enforcement commit")
        if (!verified) problem(id_line, id " is ENFORCED without a Verification")
      }
      id = ""
    }
    # A finding is once in the file: as evidence, or in the list of those without a learning.
    function cite(end,  finding) {
      finding = trim(substr($0, 3, end - 2))
      if (finding in cited_on) problem(NR, finding " is already on line " cited_on[finding])
      else cited_on[finding] = NR
    }
    /^##? / { without = /^## Without a learning/ }
    without && /^- / && match($0, /\/R-[0-9]+/) { cite(RSTART + RLENGTH - 1) }
    /^## L-[0-9]+/ {
      end_learning()
      id = heading_id()
      if (id in seen) problem(NR, id " is already on line " seen[id])
      else seen[id] = NR
      id_line = occurrences_line = NR
      status = occurrences = mechanism = commit = section = ""
      cited = verified = 0
      next
    }
    /^##? / { end_learning() }
    id == "" { next }
    /^### / { section = trim(substr($0, 5)); next }
    section == "" && /^- Status:/ {
      status = value($0)
      if (!has("PROPOSED APPROVED REJECTED DEFERRED ENFORCED", status))
        problem(NR, "unknown Status " status)
    }
    section == "" && /^- Occurrences:/ { occurrences = value($0); occurrences_line = NR }
    section == "" && /^- Mechanism:/ { mechanism = value($0) }
    section == "" && /^- Enforcement commit:/ { commit = value($0) }
    section == "Evidence" && /^- / && match($0, /\/R-[0-9]+/) {
      cited++
      cite(RSTART + RLENGTH - 1)
    }
    section == "Verification" {
      text = $0
      sub(/^[[:space:]]*[-*] /, "", text)
      if (!missing(trim(text))) verified = 1
    }
    END { end_learning() }' <"$1"
}

check_all() {
  local learnings
  check_project "$dir/PROJECT.md"
  learnings=$(setting_in "$dir/PROJECT.md" Learnings)
  if [[ -f $learnings ]]; then check_learnings "$learnings"; fi

  [[ -n $feature ]] || return 0
  local plan=$feature/PLAN.md tasks=$feature/TASKS.md review=$feature/REVIEW.md
  local verification=$feature/VERIFICATION.md
  if [[ -f $plan ]]; then check_plan "$plan"; fi
  if [[ -f $tasks ]]; then check_tasks "$tasks" "$plan" "$review"; fi
  if [[ -f $review ]]; then check_review "$review"; fi
  if [[ -f $verification ]]; then check_verification "$verification" "$review"; fi
}

cd "$(git rev-parse --show-toplevel)"
(($# <= 1)) || die "usage: artifacts.sh [feature-dir]"
feature=${1-}
feature=${feature%/}
(($# == 0)) || [[ -d $feature ]] ||
  die "there is no directory $1 (path from the repository root)"
dir=$(project_dir)

problems=$(check_all)
[[ -z $problems ]] || { echo "$problems"; exit 1; }
