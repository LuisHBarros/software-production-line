# Project-agnostic production line

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

The line only works for go-museion with Claude Code. To use it elsewhere you edit five
prompts and both scripts, so every project needs its own copy. The loop also reports success
in cases where it should stop (see [Existing Architecture](#existing-architecture)). Making
it general without fixing that would spread the problem to every project.

## Requirements

The numbers are the sections of the request.

1. Remove what is specific to go-museion, Go, databases, Claude Code, directories and
   branch names from the core.
2. Project Discovery writes `PROJECT.md`: facts apart from assumptions, nothing invented,
   approved by a person, reused, and refreshed when the project's configuration changes.
3. Seven skills in the `SKILL.md` format, each procedure in one place only.
   `architecture-review` was added to the request afterwards.
4. The framework owns the workflow; the project owns its context, gates and artifacts, in
   `.production-line/` by default. Projects that use `docs/` keep working.
5. `check.sh` runs a command that the project configures. It never skips a check silently,
   and the gates are protected during implementation.
6. The loop is separate from the agent, with adapters for Claude Code, Codex and others.
   Better baseline, failure handling, timeouts, test integrity, Git checks, recovery and
   reports.
7. Stages 0 to 9 stay, with explicit inputs and outputs and stable IDs.
8. Learn does not depend on a language or linter, and running it twice changes nothing.
9. Documentation, and automated tests with Go, Python and TypeScript projects.

## Acceptance Criteria

Core

- AC-01: `production-line.md`, `prompts/`, `skills/`, `templates/` and `scripts/` name no
  project, language, build, lint or test tool, database or fixed branch, and no agent except
  the default one of `ralph.sh`. A test fails if a listed word comes back.
- AC-02: The same core completes a `T` task and a `FIX` task in a Go, a Python and a
  TypeScript project, with the real test runner of each and a fake agent. No file of the
  core differs between the runs.

Onboarding

- AC-03: Discovery fills in the template of `PROJECT.md`. Every fact names its source (a
  file and line, or a command that was run). What has no source is only under Assumptions.
- AC-04: The loop starts no session if `PROJECT.md` is missing, is not `APPROVED`, lacks a
  required setting, or a file in `Sources` changed since `Discovered at`. It says which.

Gates

- AC-05: `scripts/check.sh` runs the `Check` command of `PROJECT.md` and returns its exit
  code. It fails with a message if the command is not set, not found or not executable.
- AC-06: The loop stops if a session changes a gate path, an approved artifact, or anything
  in `TASKS.md` except the box of its task. A gate path under `May change` in the approved
  task is allowed.

Loop

- AC-07: A new agent needs one new file in `adapters/` and no other change.
- AC-08: The loop does not start on a detached HEAD, the base branch or a protected branch.
  It stops if a session changes the branch, rewrites history, merges, changes the Git
  configuration or hooks, or leaves uncommitted or new untracked files. `git push` fails
  inside a session, with the one exception under Risks.
- AC-09: No session starts if the checks already fail.
- AC-10: The loop stops if the checks pass after stage 2, or fail after stage 3 or 6. Stage
  3 cannot change tests. A fix has a commit with only the test, on which the checks fail, and
  a later one without test changes, unless its task says `Regression test: none — <reason>`.
- AC-11: A session or check over its time limit ends with all its processes. Ctrl-C ends the
  loop and the session within 5 seconds.
- AC-12: After an interruption at any point, the next run does not repeat a committed stage
  and never discards uncommitted work.
- AC-13: The last line is `ralph: DONE`, `ralph: LIMIT` or `ralph: FAILED`, with the task,
  the stage and the reason. The exit code is 0, 0 and 1. An open box that is not in the task
  format, or a task whose dependency is open, is a failure.

Approval

- AC-14: The loop starts no session if `PLAN.md` is not `APPROVED`, and runs no fix whose
  finding is not `APPROVED` in `REVIEW.md`. No prompt, skill or script sets `APPROVED`,
  `REJECTED` or `DEFERRED`.

Skills, stages and learning

- AC-15: The seven skills follow the Agent Skills specification: the name equals the folder,
  the description has at most 1024 characters, the file has fewer than 500 lines. Every
  prompt states its inputs, outputs and when to stop. Every link resolves.
- AC-16: Stages keep their numbers, file names and placeholders. The formats of `AC-01`,
  `T01`, `FIX-001`, `R-001` and `L-001` do not change. `scripts/artifacts.sh` accepts a
  complete set of artifacts and rejects duplicate IDs, unknown statuses and broken references.
- AC-17: Running Learn again on the same feature changes nothing. `artifacts.sh` rejects a
  finding cited twice in `LEARNINGS.md`, or `Occurrences` different from the evidence count.
- AC-18: Learn and Apply Learnings take the prevention mechanisms from `PROJECT.md`.
  `ENFORCED` needs a mechanism, a commit and evidence that it caught the mistake.
- AC-21: `architecture-review` looks for the eight kinds of problem under Proposed Design. A
  finding has the evidence for its kind; without it, it is only a suggestion. On a fixture
  with one planted problem of each kind, it finds all eight.
- AC-22: An approved finding with `Leads to: learning` gets no fix task, does not count as
  unresolved in stage 7, and is taken by stage 8. Without the field a finding leads to a fix,
  as today.

Compatibility and documentation

- AC-19: A project with its features in `docs/<feature>/` only adds `PROJECT.md` and the
  status of the plan. It moves no files.
- AC-20: `README.md` covers architecture, installation, onboarding, manual use, skills,
  adapters, the loop, configuration, migration and extension points.

## Business Invariants

- Only a person sets `APPROVED`, `REJECTED` or `DEFERRED`.
- The loop never pushes, merges, rewrites history or discards uncommitted work.
- Each stage is a fresh session. State passes through files and commits only.
- A check that cannot run is a failure.
- Every rule in today's prompts ends up in exactly one place, or is listed in this plan as
  changed.

## Existing Architecture

Ten prompts, five templates, six examples and two scripts. Files carry the state between
sessions. `ralph.sh` (64 lines) sends the text of stages 2, 3 and 6 to `claude -p`. There are
no automated tests. That design is sound and stays; the coupling and the checks change.

### Coupling, and where it goes

| Today | Where | New place |
| --- | --- | --- |
| `make lint`, `make cover-check`, golangci-lint | `check.sh`, `ralph.sh:36` | The project's own check, `Allowed commands` |
| `master` | `ralph.sh:21`, `4-review.md:14` | `Base branch`, `Protected branches` |
| "What must change together" in `CLAUDE.md` | `1-plan.md:16` | `PROJECT.md`, Change together |
| `Dialect` tests, SQLite, PostgreSQL, MySQL | `2-test.md:31`, `templates/TASKS.md:20` | `PROJECT.md`, Tests |
| `lint/rules.go`, `.golangci.yml`, cache clean, `.claude/rules/` | `8-learn.md:8`, `9-apply-learnings.md:18` | `PROJECT.md`, Prevention mechanisms |
| `CLAUDE.md` as the only instructions | Stages 4, 5, 6 | `PROJECT.md`, Agent instructions |
| `claude -p` and its options | `ralph.sh:35` | `adapters/claude.sh` |
| `docs/<feature>/`, `docs/LEARNINGS.md` | `production-line.md:22`, stages 8, 9 | `Features`, `Learnings` |

No model is hardcoded today, so there is none to remove.

### Gaps in the loop

Seen on `fd9fb9f` with stubs in a throwaway repository. All but the last three end with
`no open tasks` and exit code 0.

| Case | Criterion |
| --- | --- |
| Detached HEAD, or a base branch called `main` | AC-08 |
| Stage 3 empties the tests | AC-10 |
| Stage 3 rewrites the `Makefile`, which defines the gates | AC-06 |
| A new file is never committed, so the commit is broken but the check passes | AC-08 |
| The tests of stage 2 never failed | AC-10 |
| A fix in one commit, or for a finding that is still `PENDING` | AC-10, AC-14 |
| A session ticks a task that nobody did, and it never runs | AC-06 |
| Open tasks in another format, such as `- [ ] **T1 (high).**`: no session runs | AC-13 |
| A task runs before the one it depends on | AC-13 |
| The checks already fail: two sessions run before it stops | AC-09 |
| Killed after stage 2: the next run repeats stage 2 | AC-12 |
| A session hangs: there is no time limit | AC-11 |

### Other limits, from reading the files

- Stage 2 forbids changes to production code and does not accept compilation errors as
  evidence. In a compiled language, a test of a new function can satisfy neither rule.
- Stage 8 looks for earlier reviews in `docs/*review.md`. That does not match
  `docs/<feature>/REVIEW.md`, the place where stage 4 leaves them.
- Nothing records that a person approved the plan.
- Stages 5 and 7 expect a code fix for every approved finding. One that needs a lint rule or
  an instruction instead would end as unresolved.
- Four examples lack fields of their templates (`review.md`, `fix-task.md`,
  `verification.md`, `engineering-learning.md`). The last one also uses a value for
  `Prevention` that its template does not have.

## Proposed Design

```text
software-production-line/            the framework, never edited for a project
  production-line.md                 rules of every stage, sent to every session
  prompts/0..9                       contract of a stage: inputs, outputs, when to stop
  skills/<name>/SKILL.md             procedures, usable alone or from a stage
  templates/  examples/
  scripts/ralph.sh                   the workflow
  scripts/check.sh                   runs the project's check
  scripts/artifacts.sh               checks IDs, statuses and references
  scripts/lib.sh                     reads the settings
  adapters/claude.sh  codex.sh       start one session of an agent
  tests/

target repository/
  .production-line/                  or docs/, as today
    PROJECT.md  LEARNINGS.md  check.sh
    features/<feature>/PLAN.md  TASKS.md  REVIEW.md  VERIFICATION.md
```

**Finding the project.** `$PRODUCTION_LINE_DIR` if set, then `.production-line/`, then
`docs/`: the first with a `PROJECT.md`. If there is none, the scripts stop and point to
discovery.

**PROJECT.md** holds the facts for people and agents, and a `Settings` section that the
scripts read, one `- Key: value` per line, like `- Decision: PENDING` today. Approving the
file approves the commands that sessions may run. If a file in `Sources` changed after
`Discovered at`, the loop stops and lists it. You then refresh the file, or update the commit
if nothing relevant changed.

**Prompts and skills.** A prompt keeps only its contract and names its skill. In a manual
session the agent opens the skill. The loop puts `production-line.md`, the prompt and its
skills into one text, so a session needs no access to this folder and no agent-specific skill
discovery. Skills of stages 2, 3 and 6 must therefore be complete in one file.

| Skill | Comes from | Used by |
| --- | --- | --- |
| project-discovery | New | Onboarding |
| test-driven-development | Stages 2, 3, 6 | 2, 3, 6 |
| systematic-debugging | Stages 5, 6 | 5, 6 |
| code-review | Stage 4 | 4 |
| architecture-review | New, and "complexity" from stage 4 | 4 |
| fix-verification | Stage 7 | 7 |
| engineering-learn, with `references/apply.md` | Stages 8, 9 | 8, 9 |

Skills for one technology stay in the project, or in a plugin of the agent. `PROJECT.md` lists
them under Agent instructions.

**Architecture review** asks a different question. Code review: does the branch do what was
asked, and what breaks? Architecture review: what makes the next mistake easy?

| It looks for | A finding needs |
| --- | --- |
| Abstractions that are too complex | The simpler form, and what it would lose |
| APIs that are easy to use wrongly | A wrong call that the compiler and the tests accept |
| Invalid states that can be represented | Such a value, and the code that has to guard against it |
| Dependencies that do not fit the architecture | The dependency, and the rule in `PROJECT.md` or `PLAN.md` that it breaks |
| Workarounds that keep coming back | At least two places, and their common cause |
| Conventions that could be automated | A violation that nothing caught, and the mechanism in `PROJECT.md` that could |
| Module boundaries that could be protected | The boundary, and that nothing fails when it is crossed |
| Patterns that future agents could copy | Where they are, how often, and what to copy instead |

It is part of stage 4 and writes in the same report. It asks for changes only if the branch
breaks a written rule; the rest is for you to decide. A finding that is solved by a rule, a
test or an instruction says `Leads to: learning`, and goes to stage 8 instead of stage 5.

It also runs alone. On a plan that you have not approved yet, it answers in the chat. On a
component, it leaves a `REVIEW.md` in a directory of its own under `Features`: approved
findings go to stage 8, or become a new request for stage 0.

**The loop**, for each open task in the order of the file:

| Step | `T` task | `FIX` task |
| --- | --- | --- |
| Before the first | Artifacts valid and approved, branch allowed, tree clean, checks pass | The same |
| Session | Stage 2 | Stage 6 |
| Then | Git state, gates untouched, checks **fail** | Git state, gates untouched, a test commit and then a fix commit |
| Session | Stage 3 | |
| Then | Git state, gates and tests untouched, only its box ticked, checks **pass** | Only its box ticked, checks **fail** on the test commit and **pass** on the last |

These checks use Git and exit codes only, so they are the same for every language. The step
where the checks must fail also catches a `check.sh` that never fails.

**Recovery** uses the commits. Those of a stage end with a trailer, for example
`Production-Line: bookmarks/T01 test`. With it the loop knows that stage 2 is done and goes on
with stage 3. Uncommitted work stops the loop, which lists it and changes nothing.

A small state file in the Git directory, never committed, describes a session that the loop has
not accepted: its task and stage, and how Git was before it. The next run judges the session by
it, so a failure stays until a person commits on top or cleans up. The loop deletes the file when
it accepts the session. (Changed after the review, with the approval of R-001. The approved plan
had no state file.)

**Learn** counts occurrences from the evidence list instead of adding one. A finding that is
already cited, even by a rejected learning, is skipped.

## Alternatives Considered

The first option of each is what the tasks implement. Tell me which to change.

1. **Stage 2 may add empty declarations.** If a test cannot compile or import, stage 2 adds
   only the declaration that the plan names, with a body that fails. This relaxes "do not
   modify production code". The loop still stops if the checks pass afterwards. *Or keep the
   rule: stage 2 then stops at every new function in a compiled language.*
2. **The agent commits, as today.** Codex blocks `.git` in its sandbox, so its adapter has to
   open it. The loop compares the hooks and configuration after each session. *Or the loop
   commits: tighter, but it splits stage 6 into two sessions and gives manual and automatic
   runs different prompts.*
3. **The plan has a status**, and the loop wants `APPROVED`. Existing plans need one new line.
   *Or trust that nobody starts the loop too early, as today.*
4. **Settings in `PROJECT.md`.** One file to read and approve. *Or a separate shell file:
   easier to read for scripts, but a second source that can disagree, and it runs code.*
5. **shellcheck is required** for the tests of this repository only. *Or "if it is installed",
   as `CLAUDE.md` says today: the silent skip that this plan removes.*
6. **Architecture review is part of stage 4.** One session, and one report to decide on. *Or a
   stage of its own: more attention for each question, but one more session and approval for
   every feature, and the request keeps stages 0 to 9.*

## Affected Components

- New: `skills/`, `adapters/`, `tests/`, `scripts/lib.sh`, `scripts/artifacts.sh`,
  `templates/PROJECT.md`, `templates/check.sh`, `.claude-plugin/plugin.json`, and
  `.production-line/` for this repository itself.
- Rewritten: `scripts/ralph.sh`, `scripts/check.sh`, prompts 1 to 9, `README.md`,
  `production-line.md`, `CLAUDE.md`.
- Small changes: prompt 0, the five templates, the examples.

## API and Data Contracts

**Settings** in `PROJECT.md`. Lists are separated by commas. Paths are Git pathspecs.

| Key | Required | Example |
| --- | --- | --- |
| `Status` | yes | `PROPOSED`, `APPROVED` |
| `Discovered at` | yes | A full commit SHA |
| `Check` | yes | `.production-line/check.sh`, or `make check`. No shell operators |
| `Base branch` | yes | `main` |
| `Protected branches` | no | `release/*`. The base branch always is |
| `Test paths` | yes | `*_test.go, testdata/`, or `none` if tests are inside source files |
| `Gate paths` | yes | `Makefile, .github/workflows/` |
| `Allowed commands` | yes | `make, go` |
| `Sources` | yes | The files that define commands, gates and conventions |
| `Features`, `Learnings` | yes | `.production-line/features`, `.production-line/LEARNINGS.md` |
| `Stage timeout`, `Check timeout` | no | `60m`, `30m` (the defaults) |

With `Test paths: none` the loop cannot tell tests from code. It says in its report that test
integrity was not checked.

**Adapter:** `adapters/<name>.sh [arguments for the agent]`. The prompt comes on stdin, the
current directory is the project, and `PL_ALLOWED_COMMANDS` has one command per line. Exit
code 0 means that the session ended normally.

**Loop:** `ralph.sh [--agent <name or path>] <feature-dir> [max-tasks] [-- <agent arguments>]`.
Today's call still works, with Claude Code as the default. The model and similar options go
after `--`.

**Artifacts:** `PLAN.md` gets `- Status:`, a task can have `May change:`, `Regression test:` can
be `none — <reason>`, and a finding can have `- Leads to: learning`. Nothing else changes in
the formats.

## Failure Scenarios

| Scenario | Result |
| --- | --- |
| A check needs a tool that is not installed | Fails and names the tool |
| A task has to change `package.json`, which also defines the gates | `May change`, approved with the plan |
| A pre-commit hook runs the tests and refuses the commit of stage 2 | The loop stops. Discovery reports the hook before that. Nothing uses `--no-verify` |
| The agent reaches its usage limit or loses the login | The adapter returns an error, the loop reports the stage, the next run continues there |
| The computer stops while the loop checks the test commit of a fix | HEAD is detached. The next run stops and names the command to go back |
| The commit has no trailer | A warning: only recovery after that commit is not possible |

## Test Strategy

Plain Bash, with no test framework: `tests/run.sh` runs each `tests/*_test.sh` at the same
time, in its own temporary repository. It fails if it finds no tests.

- **Loop:** a stub agent plays every row of the table above. Each one must stop the loop.
- **Adapters:** stubs for `claude` and `codex` record their arguments and stdin.
- **Text:** links, skill headers, contracts, forbidden words, and artifacts good and bad.
- **Three stacks:** `go test`, `python3 -m unittest` and `node --test`, which runs TypeScript
  without packages. A missing runtime is a failure.
- **By hand, by you:** discovery, architecture review, Learn run twice, and both real agents.
  They need real sessions, which count towards your limits, so no automated test can cover
  them.

## Risks

- **The allowed commands are not a sandbox.** `make` or `go run` can do anything. The loop
  finds changed gates and hooks after a session, and blocks a normal `git push`, but not a
  push to a remote with its own `pushurl`. Use a container for code that you do not trust.
- **An approval is a line in a file.** The loop sees a change during a session, but cannot
  prove who wrote it before.
- **More check runs:** two for each `T` task instead of one, two for each fix, and one at the
  start. With a slow suite this takes noticeably longer.
- **Flaky tests** can stop the loop. It does not retry, because that would hide them.
- **Codex** has no list of allowed commands, only its sandbox. The sandbox also closes the
  network and `localhost`, so tests with a database need its network option.
- **Discovery is only as good as the model.** That is why every fact needs a source and a
  person approves the file.
- **Design findings can be a matter of taste.** That is why each kind needs its own evidence,
  and only a broken written rule asks for changes.
- **Rules can get lost while the prompts are split.** Phase 4 ends with a comparison of the
  old prompts and the new files, rule by rule.

## Migration and Rollback

What stops working until you act:

| Change | What to do |
| --- | --- |
| The scripts need `PROJECT.md` | Run discovery, read it, approve it |
| `check.sh` no longer knows `make` | Move its two `make` lines and the golangci-lint test to the project's own check |
| The loop needs an approved plan | Add `- Status: APPROVED` to `PLAN.md` |
| The loop needs its artifacts in Git | Commit `PROJECT.md`, `PLAN.md` and `TASKS.md` |
| The loop needs GNU `timeout` | Already there on Linux. On macOS, install coreutils |

Features in `docs/` stay where they are. go-museion has all of this to do, and nothing in that
repository changes as part of this plan.

Rollback: every task has its own commits on `feature/project-agnostic`. Until it is merged,
`main` works as before. After that, a worktree of `fd9fb9f` is the old version.

## Out of Scope

- A new CLI, a database, a service or an orchestration framework.
- Tasks in parallel, and automatic retries.
- Adapters other than Claude Code and Codex, and skills for one technology.
- CI for this repository.
- Changes in go-museion.

## Definition of Done

- Every criterion has a passing test, or a result noted by hand for AC-03, the first half of
  AC-17, the fixture of AC-21 and the real agents.
- `.production-line/check.sh` of this repository passes.
- An independent review (stage 4) has no open `P0` or `P1`.
