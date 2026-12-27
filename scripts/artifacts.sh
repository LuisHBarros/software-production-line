#!/usr/bin/env bash
# scripts/artifacts.sh [feature-dir]
# Checks IDs, statuses, references and routes in PROJECT.md, LEARNINGS.md and RUN.md, and in the files
# of <feature-dir> that exist. Prints each problem as "file:line: message" and then fails.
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
  # The candidates of a route, always written in the same way, or nothing if it is malformed. A tool is a name and
  # no path, and nothing can look like an option.
  function route(text,  all, part, count, i, found) {
    count = split(text, all, ";")
    for (i = 1; i <= count; i++) {
      if (split(all[i], part, ",") != 3) return ""
      if (trim(part[1]) !~ /^[A-Za-z0-9][A-Za-z0-9._-]*$/) return ""
      if (trim(part[2]) !~ /^(-|[A-Za-z0-9][][A-Za-z0-9._:\/@+-]*)$/) return ""
      if (trim(part[3]) !~ /^(-|[A-Za-z0-9][][A-Za-z0-9._:\/@+-]*)$/) return ""
      found = found trim(part[1]) "," trim(part[2]) "," trim(part[3]) ";"
    }
    return found
  }
  function malformed(line, name) {
    problem(line, name " has a malformed route: write \"<tool>, <model>, <effort>\", with \";\" before each " \
      "fallback candidate and \"-\" for what another rule decides")
  }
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

unknown_status() { # <file> <status> <those that it can have>
  echo "$1:$(line_of "$1" Status): unknown Status $2: use $3"
}

# check_status <PROJECT.md>: a status that is there is PROPOSED or APPROVED.
check_status() {
  local status
  status=$(setting_in "$1" Status)
  case $status in
    PROPOSED | APPROVED | '') ;;
    *) unknown_status "$1" "$status" "PROPOSED or APPROVED" ;;
  esac
}

check_project() {
  require "$1" Status "Discovered at" Check "Test report" "Base branch" "Test paths" \
    "Gate paths" "Allowed commands" Sources Features Learnings
  check_status "$1"
}

# check_run <RUN.md>: the routes of the sessions. Under Routing there are only rules, comments and empty lines, so
# that nobody takes a line for a rule that counts for nothing.
check_run() {
  local stages
  stages=$(cd "$here/../prompts" && printf '%s ' [0-9]-*.md)
  file=$1 stages=${stages//.md/} awk "$common"'
    # The text without its comments, which can go on over several lines. comment is the line where one starts.
    function without_comments(text,  at, rest) {
      while (text != "") {
        at = index(text, comment ? "-->" : "<!--")
        if (!comment) rest = rest (at ? substr(text, 1, at - 1) : text)
        if (!at) break
        text = substr(text, at + (comment ? 3 : 4))
        comment = comment ? 0 : NR
      }
      return rest
    }
    # Two rules for the one conversation of stages 0 and 1.
    function compare(name, other) {
      if (routes[name] != "" && routes[other] != "" && routes[name] != routes[other])
        problem(seen[name], name " has another route than " other " on line " seen[other] one_rule)
    }
    function check_conversation(  first, second) {
      first = "Stage 0-requirements"
      second = "Stage 1-plan"
      one_rule = ". They share a conversation: write only the rule Planning"
      if ("Planning" in seen) {
        if (first in seen) compare(first, "Planning")
        if (second in seen) compare(second, "Planning")
      } else if (first in seen && second in seen) compare(second, first)
      else if (first in seen) problem(seen[first], first " has no " second " beside it" one_rule)
      else if (second in seen) problem(seen[second], second " has no " first " beside it" one_rule)
    }
    {
      text = without_comments($0)
      gsub(/`/, "", text)
    }
    text ~ /^##? / { routing = trim(text) == "## Routing"; next }
    trim(text) == "" { next }
    {
      item = text ~ /^- [^:]+:/
      name = substr(text, 3)
      sub(/:.*/, "", name)
      gsub(/[[:space:]]+/, " ", name)
      name = trim(name)
      kind = of = name
      sub(/ .*/, "", kind)
      if (!sub(/^[^ ]* /, "", of)) of = ""
      rule = name == "Planning" || (kind == "Risk" && has("High Medium Low", of)) || \
        (kind == "Stage" && known("stages", of))
    }
    !routing {
      if (item && rule) problem(NR, name " is not under ## Routing")
      next
    }
    !item {
      problem(NR, "not a rule: write \"- <rule>: <tool>, <model>, <effort>\", or put it in a comment")
      next
    }
    !rule && kind == "Risk" && of != "" { problem(NR, "unknown risk " of ": use High, Medium or Low"); next }
    !rule && kind == "Stage" && of != "" {
      stages = trim(ENVIRON["stages"])
      gsub(/ /, ", ", stages)
      problem(NR, "unknown stage " of ": use " stages)
      next
    }
    !rule { problem(NR, "unknown rule " name ": use Planning, Risk <risk> or Stage <stage>"); next }
    name in seen { problem(NR, name " is already on line " seen[name]); next }
    {
      seen[name] = NR
      routes[name] = route(value(text))
      if (routes[name] == "") malformed(NR, name)
    }
    END {
      if (comment) problem(comment, "a comment that does not end")
      check_conversation()
    }' <"$1" | sort -t: -k2,2n -s
}

# check_plan <PLAN.md or REQUIREMENTS.md>: a person can also reject these.
check_plan() {
  local status
  require "$1" Status
  status=$(setting_in "$1" Status)
  case $status in
    PROPOSED | APPROVED | REJECTED | '') ;;
    *) unknown_status "$1" "$status" "PROPOSED, APPROVED or REJECTED" ;;
  esac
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
    field == "Route" {
      if (!(id in routed)) {
        routed[id] = start
        routes[start] = ""
      }
      if (routed[id] == start) routes[start] = routes[start] " " text
      else if (line == start) problem(line, "the Route of " id " is already on line " routed[id])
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
      for (id in routed)
        if (route(routes[routed[id]]) == "") malformed(routed[id], "Task " id)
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
  if [[ -f .production-line/RUN.md ]]; then check_run .production-line/RUN.md; fi

  [[ -n $feature ]] || return 0
  local plan=$feature/PLAN.md tasks=$feature/TASKS.md review=$feature/REVIEW.md
  local verification=$feature/VERIFICATION.md requirements=$feature/REQUIREMENTS.md
  if [[ -f $requirements ]]; then check_plan "$requirements"; fi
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
