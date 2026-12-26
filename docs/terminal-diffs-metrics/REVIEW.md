# Review — terminal-diffs-metrics

- Base: main, 5914c8ceccb50e02f5daaadda32b7ba49dc46b86
- Merge base: 5914c8ceccb50e02f5daaadda32b7ba49dc46b86
- Reviewed commit: 1337c8bbb73f79246c07601df7016bbb388d9b6c
- Scope and limitations: the whole phase, T01 to T20, after each task had its own review. This review
  looked above all at what one task cannot show: the parts together, and what several tasks changed.
  All code of `spl/` without its tests was read, and the tests only where a finding or a criterion needed
  them. The guide in `How to use it/` was not read, since agents may not open it. No real agent was
  started. Not tried: macOS (it compiles) and Windows (it does not compile, and nobody promised it).
  How a task that is only partly imported counts is no finding: Luis chose what is built. No
  uncommitted changes. Changed gate paths: `spl/go.mod` and `spl/go.sum`, see R-011. Tests removed,
  skipped or weakened: none. `scripts/`, `prompts/`, `skills/` and `templates/` are as in the base.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | `TestStatus`, `TestHome`, `TestNextHasARuleForEachStage`, and both kinds of directories tried by hand. The home screen shows what was true when it was opened: R-001 |
| AC-02 | MET | Golden files at 60x20 and 120x40 for each screen, and a run in a real terminal of both sizes |
| AC-03 | MET | `TestDiffViews`, `TestCompareAt`, and the points of a feature with a review and a fix, tried by hand |
| AC-04 | MET | `TestReadReview`. By hand: after a fix above line 8 the finding is stale and Enter opens line 12 |
| AC-05 | MET | `TestLoopRecordsHowARunEnds`, `TestLoopRecordsWhatTheSessionWasAskedFor`. One model can have two names: R-007 |
| AC-06 | MET | `TestLoopRecordsTheTokensAndTheCost`, `TestLoopStoresNoSecret`, `TestLoopRecordsADecisionOfAPerson`. A rare decision is missed: R-009 |
| AC-07 | MET | `TestMetricsViews`, `TestTheExportsHaveTheFiguresOfTheScreen`, `TestCost`. Gaps beside it: R-004, R-005, R-007, R-008 |
| AC-08 | MET | CI ran the whole gate, with the loop on the three fixtures without spl. The files of the reviewed commit are those that it checked |

The contract `spl metrics` without `--export`, under API and Data Contracts, is not met: R-002.

## Verification evidence

- Executed: all Go tests of `spl/` on the reviewed commit, in parts. All pass. `go vet`, `gofmt -l` and
  staticcheck: nothing but the wording of one error text.
- Executed: a whole feature with `spl` in a copy of the Go fixture and `tests/fixtures/agent.sh`: status, a
  loop to LIMIT, status, a loop to DONE, status, findings, diffs, metrics, the evidence of an attempt, both
  exports and an import. Each answer fits what the loop did.
- Executed: `spl import` and the metrics screen on this branch itself, in a copy: 86 attempts and 3
  decisions, and all 20 tasks left out of the rate, as Luis chose.
- Executed: 15 changes made on purpose in copies. Three changed messages of the loop and ten changes in
  `spl/internal/app` each made a test fail. Two changes of `templates/` and `scripts/artifacts.sh` did not:
  R-010.
- Executed: `tests/adapters_test.sh`, `tests/text_test.sh` and `tests/settings_test.sh`. All pass.
  In `tests/stacks_test.sh` 43 of 44 pass: the TypeScript fixture needs a newer
  Node.js than the 22 of this machine, and passes in CI.
- Executed: a program to reproduce each finding, except R-003 and R-011, which the files show.
- CI: GitHub Actions `check` and SonarCloud passed on 5e87f74fb6d8098db4bcd86b98029eaa89d01339, which has
  the same files as the reviewed commit (`git diff` is empty).
- Inspection only: what the real Claude Code and Codex print. The tests have recorded and made-up outputs.

## Findings

### R-001 — The home screen never reads the status again

- Severity: P2
- Confidence: High
- File: spl/internal/tui/tui.go:61
- Requirement: AC-01
- Decision: APPROVED

**Problem** — The app reads the status once when it opens, and again only if a person chooses a feature from
the list. No key reads it again, and neither does the way back from the findings, the metrics or a diff. These
screens read their own data each time, so the app can show a new finding and the old next action.
**Impact** — Who leaves spl open while an agent or the loop works sees an old next action and old blockers,
and nothing says that they are old. Only a new start of spl helps if the branch names the feature.
**Reproduction** — Open `spl` on a branch that names its feature, with the next action `7-verification`. In
another terminal set a decision in `REVIEW.md` to `PENDING`. Go to the findings and back. The home screen
still says `7-verification`, and `spl status` says `decide`.
**Expected behavior** — The home screen reads the status again when a person comes back to it, and with a key
that the help names. The footer has no room for another key at 60 columns.
**Regression test** — Change the decision between two reads: after the findings and Esc, and after the key,
the home screen has the new next action.

### R-002 — spl metrics without --export prints only the usage text

- Severity: P2
- Confidence: High
- File: spl/cmd/spl/metrics.go:22
- Requirement: PLAN.md:179, `spl metrics [--feature --risk --stage --model] [--export json|csv]`
- Decision: APPROVED

**Problem** — In the approved contract `--export` can be left out. The command then prints the usage text and
ends with exit code 2. T18 has only the export, and T17 only the screen, so no task made this part.
**Impact** — The figures cannot be read as text, for example in a script, in CI or over a connection
without a full terminal. A person has to open the app or read JSON or CSV.
**Reproduction** — `spl metrics` in any project. Also with a filter, such as `spl metrics --stage 3-build`.
**Expected behavior** — It prints the figures of the screen as text, with the same filters. If that is not
wanted, `PLAN.md` says that `--export` is required.
**Regression test** — A golden test of `spl metrics` on the seeded database, whose figures are those of the
screen.

### R-003 — No text for a person says how to install or use spl, and the help of spl import is out of date

- Severity: P2
- Confidence: High
- File: README.md:29
- Requirement: PLAN.md, Problem: "This phase ships the first usable `spl` build"
- Decision: APPROVED

**Problem** — `README.md` names spl only in the table for adapters. Installation says "There is nothing to
build" and does not name Go. Nothing says how to build spl, which commands and screens it has, what
`SPL_FRAMEWORK_DIR` is for, that history is only recorded by `spl loop`, or that an import has to come before
the merge. No task of the plan had this text. `spl/cmd/spl/main.go:71` says that `spl import` adds sessions,
but since pull request 42 it also adds decisions.
**Impact** — Who has the framework does not learn that spl exists. Who runs `ralph.sh` as the README says has
no metrics, and loses the history of a branch that is merged without an import.
**Reproduction** — `grep -n spl README.md` finds two lines, both about variables of an adapter.
**Expected behavior** — A section in `README.md` with the build, the commands, where the database is and when to
import, and `spl/` in the tree under Architecture. The help of `spl import` names the decisions.
**Regression test** — A test that each command in the usage text of spl is also in `README.md`.

### R-004 — Nothing marks an imported attempt, on the screen or in the exports

- Severity: P3
- Confidence: High
- File: spl/internal/tui/metricsview.go:104
- Requirement: AC-07, and PLAN.md, Proposed Design: "The screen and the exports say how many tasks are left out"
- Decision: APPROVED

**Problem** — The figures say how many imported tasks they leave out. The list of attempts, the screen of an
attempt and both exports do not say which ones that are (`exportedAttempt`, spl/internal/metrics/export.go:106).
An imported attempt also stands above newer ones, because the list has the order in which rows were added,
although spl/internal/tui/metrics.go:21 calls that the newest first.
**Impact** — A person sees "1 imported task, left out" beside attempts that all look alike, and cannot check
the rate. Who works with an export gets another rate than spl if they count its rows.
**Reproduction** — Run T01 with `ralph.sh`, FIX-001 with `spl loop`, then `spl import`. The attempts of T01
come first in the list, look like those of FIX-001, and have no field in the exports that says it.
**Expected behavior** — An imported attempt says so in the list, on its screen and in a field of both
exports, and the list goes by the start.
**Regression test** — Golden files with an attempt of an import that is older than a recorded one.

### R-005 — A filter with a typing error exports zeros as if nothing had happened

- Severity: P3
- Confidence: High
- File: spl/internal/metrics/metrics.go:155
- Requirement: AC-07
- Decision: APPROVED

**Problem** — APIs that are easy to use wrongly. `spl metrics --export json --feature tips` ends with exit
code 0, 0 attempts and no message, because the feature is called `.production-line/features/tips` there.
Trailers and branches use the short name. The same happens with `--stage test` or `--risk low`.
**Impact** — The export of a wrong value cannot be told from one of a feature without any history.
**Reproduction** — The three commands above, after a run of the feature.
**Expected behavior** — A value that no attempt or intervention has gets a warning on stderr that lists the
ones there are. The export stays as it is, because a feature can be new.
**Regression test** — A wrong value of each filter gives the warning, and a right one gives none.

### R-006 — Error messages of the command line print control characters from files

- Severity: P3
- Confidence: High
- File: spl/cmd/spl/main.go:78
- Requirement: the rule of `app.Visible`, spl/internal/app/text.go: text from Git and files is made safe before it is printed
- Decision: APPROVED

**Problem** — `failed` prints an error as it is. Errors quote values of `REVIEW.md`, `PROJECT.md` and file
names. The normal output and all screens replace what a terminal would obey, and this path does not. The
warning in `spl/cmd/spl/loop.go:22` is the same.
**Impact** — A file in a cloned repository can change the title or the colors of the terminal, or hide a
part of the message, when somebody runs `spl diff` or `spl status` there.
**Reproduction** — Put ESC `[31mred` into the reviewed commit of a `REVIEW.md`, and run
`spl diff reviewed head`. The escape sequence is in stderr. It is the same with `Base branch` and `spl status`.
**Expected behavior** — Every message goes through `app.Visible`, line by line.
**Regression test** — The two cases above have no control character in stderr but line breaks.

### R-007 — One model has two names in the metrics

- Severity: P3
- Confidence: High
- File: spl/internal/loop/usage.go:65
- Requirement: AC-05, AC-07
- Decision: DEFERRED

**Problem** — If the arguments name a model, that word is stored, such as `opus`. Otherwise it is what the
agent says, such as `claude-opus-5-20260101`. The agent says its full name in both cases, and spl drops it in
the first one. This was chosen in T14, so that a session that crashed has the same name as the others.
**Impact** — The filter by model shows the same model as two, each with a part of the attempts and the
cost. And `opus` is a newer model after the next release, so its figures mix two models.
**Reproduction** — A stub of `claude` that names its model, a loop with `-- --model opus` for T01 and one
without arguments for FIX-001. The filter has two models, with $1.00 and $0.50.
**Expected behavior** — The figures of one model stand together, and what was asked for stays known. That
needs a rule for a session that crashed, and maybe a column. The routing of phase 2 needs the same rule.
**Regression test** — The two loops above have one model in the filter.

### R-008 — An open task can count as finished in the metrics

- Severity: P3
- Confidence: High
- File: spl/internal/metrics/history.go:200
- Requirement: AC-07, T16: "tasks accepted at attempt 1 over tasks finished"
- Decision: DEFERRED

**Problem** — The metrics take a session for another task as a sign that the loop accepted the one before. That
is wrong if a person puts a new task before one that failed, or opens an earlier one again. The comment of
`later` in the same file names this limit, and `PLAN.md` does not.
**Impact** — Until the task runs again, the first-pass rate is too low and the cost per task is divided by one
task too many, while `spl status` says that the task is open.
**Reproduction** — T01 fails in stage 3. Revert its tests, put a new T02 before it and run T02. The metrics
have 2 finished tasks and 50 %, and `TASKS.md` has one ticked box. After T01 has run, the figures are right.
**Expected behavior** — Only a task that the loop accepted counts as finished. The events that phase 2 plans
for the loop say that, so the guess is no longer needed then.
**Regression test** — The history above has 1 finished task and 100 % before T01 runs again.

### R-009 — A second approval of PROJECT.md is not recorded after a squash merge

- Severity: P3
- Confidence: High
- File: spl/internal/loop/decisions.go:164
- Requirement: AC-06, T15
- Decision: DEFERRED

**Problem** — `takenBack` looks for the commit that took a decision back only among commits that the base
branch does not have. If an approved branch is squashed into the base, and `PROJECT.md` goes back to
`PROPOSED` on the base itself, the approval on the next branch looks like the old one in another commit.
**Impact** — One explicit decision is missing in the metrics, without a warning. Git still has it.
**Reproduction** — Approve `PROJECT.md` on a branch, run the loop, merge with `--squash`, set `PROPOSED` on
main, approve again on a new branch and run the loop. One decision is stored. With a merge commit, or with the
refresh on the new branch, there are two.
**Expected behavior** — Both decisions are stored.
**Regression test** — The history above, with a squash and with a merge commit.

### R-010 — The list of what to change together does not name the Go code that has the same rules

- Severity: P3
- Confidence: High
- File: CLAUDE.md:82
- Requirement: CLAUDE.md, Change these together
- Decision: APPROVED
- Leads to: learning

**Problem** — Conventions that could be automated. `spl/internal/project`, `artifacts` and `workflow` repeat the
rules of the scripts for settings, task lines, fields, statuses and stages, as the plan wants. `CLAUDE.md`
lists what belongs together for each of these, and names spl only for adapters and for the last line of the
loop. Tests catch a changed message of the loop and a changed `lib.sh`. They do not catch a new status or
field in `templates/` or `scripts/artifacts.sh`.
**Impact** — An agent that follows the list changes the framework and leaves spl behind. spl then gives a
wrong next action, and the gate passes.
**Reproduction** — In a copy, let `scripts/artifacts.sh` accept the decision `DUPLICATE`, and rename the line
Decision in `templates/REVIEW.md`. The tests of `artifacts`, `workflow` and `diffs` pass. With `DUPLICATE` in a
`REVIEW.md`, `artifacts.sh` finds nothing wrong, and `spl status` asks for that decision for ever.
**Expected behavior** — The list names the Go packages, and a test compares the statuses and fields that
`artifacts.sh` and the templates have with those that spl knows.
**Regression test** — Both changes above make a test fail.

### R-011 — The library teatest was added to a gate path that no task allows to change

- Severity: P3
- Confidence: High
- File: spl/go.mod:11
- Requirement: PROJECT.md, Gate paths, and CLAUDE.md: "which only a person changes, also for a new library"
- Decision: REJECTED

**Problem** — Commit 616280e adds teatest, golden and go-udiff to `spl/go.mod` and `spl/go.sum`. A session of an
agent wrote it, and every task says `May change: none`. Luis chose "Add teatest" in the chat and merged pull
request 14 himself, but no file says so. This review has to list such a change.
**Impact** — None for who uses spl: only tests import the three. The files alone do not show that a person
allowed it.
**Reproduction** — `git diff 5914c8c 1337c8b -- spl/go.mod spl/go.sum`
**Expected behavior** — A person confirms the change. Rejecting this finding does that, and no code changes.
**Regression test** — None.

## Risks and optional improvements

Without a decision, nothing below becomes a fix.

- **Before the loop can run here again:** `spl/go.mod` is a Source of `PROJECT.md` and changed, so `ralph.sh`
  refuses to start, and `spl status docs/terminal-guided-execution` says so. `PROJECT.md` needs a refresh with
  project-discovery and an approval of Luis. That is before stage 6, if it runs with the loop.
- **The plan changed after its approval:** b13f7c7, 399a768, bcdcd98 and 5e87f74 changed `PLAN.md`, and its
  status stayed `APPROVED`. By `production-line.md` it goes back to `PROPOSED`. Luis chose each change in the
  chat, so this is only to know.
- `app.Wrap` needs 12 s for one word of 200,000 characters, and the screen stands still. 20,000 characters take
  0.1 s. No real text with such a word was found: the reasons of a failure have spaces, also with thousands of
  tests. The cause is `split` in spl/internal/app/text.go, which measures the rest of the word again for each part.
- A log with a cut private key at least every 64 KB is searched again and again. With 20 MB of it the loop
  ended 12 s later and the log had 14 bytes, with a warning. Without such keys the same 20 MB were complete.
  No secret gets out. The cause is `safeEnd` in spl/internal/redact/redact.go, which goes back from key to key.
- Logs are never removed, and one can have 100 MB. A command to delete old ones would help.
- No code outside the tests uses `AddAttempt`, `AddIntervention`, `AddInterventions` and `Attempts` of the store,
  and `List` of the project. The table `search` is empty until a later phase fills it.
- Most functions of `app` take a context, but Git commands go on when it ends. The app does not need it yet,
  and the web interface will.
- After the libraries are used, `go mod tidy` would take away `// indirect` from ten of them. That changes a
  gate path, so it is for a person.

Architecture, by kind: findings under APIs that are easy to use wrongly (R-005) and Conventions that could be
automated (R-010). Nothing with enough evidence under complex abstractions, invalid states, dependencies,
workarounds, module boundaries and patterns to copy. `TestTheTUICallsOnlyApp` also failed for a new package
below `internal/tui` that imports the store, and no code outside `spl/internal/agents` names an agent.

## Recommendation

REQUEST_CHANGES — R-002 leaves out a part of the approved contract. No finding has P0 or P1, no criterion is
UNMET, and nothing loses data of a project or shows a secret. A person decides on each finding, then stage 5
plans the approved ones.
