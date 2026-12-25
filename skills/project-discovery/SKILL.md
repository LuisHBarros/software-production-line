---
name: project-discovery
description: Find out how a repository is built, checked, tested and organized, and write it to PROJECT.md for the production line, with a source for every fact. Use it to start with the production line in a new or existing project, or to refresh PROJECT.md after its build, checks, CI or conventions changed or because the loop says that a source changed.
---

# Project discovery

Write what is true about this repository, and show where you saw it. A gap is better than a
guess: the scripts use the settings, and later sessions believe the facts.

## Rules

- Every fact names its source: a command that you ran, with its result, or a file with a line.
  Where lines move often, name a section, target or function instead. Do not cite `TASKS.md` or
  `REVIEW.md`.
- A conclusion is a fact only if it follows from the lines that you cite, all of them. What you
  remember or expect has no source.
- What has no source goes only under Assumptions, with what would confirm it. Do not fill a
  section because it is there. Write "none found" and where you looked.
- If the documentation and the configuration differ, the configuration is the fact. Report it.
- Run commands that only read, and the build, lint and test commands of the project. Ask before
  you run one that installs something, uses the network, starts a service or changes data.
  Never deploy, publish or migrate.
- Never copy a password, key or token into the file, only the name of the variable.
- Write only `PROJECT.md`, and a check script and a report script if the project needs them. Do
  not repair the project, and do not commit.

## 1. Find the place

- If a `PROJECT.md` exists in `$PRODUCTION_LINE_DIR`, `.production-line/` or `docs/`, in this
  order, go on with [Refresh](#refresh).
- If the features of the project already are in `docs/<feature>/`, with a `PLAN.md` or
  `TASKS.md`, write `docs/PROJECT.md` and move nothing.
- Otherwise write `.production-line/PROJECT.md`. Check with `git check-ignore` that Git does
  not ignore it.

Use the structure of [the template](../../templates/PROJECT.md).

## 2. Read the project

Start with `git ls-files`, which shows what really belongs to the project. Then read, as far as
they exist:

- build files, package manifests, lock files and tool versions
- configuration of formatters, linters, type checkers, tests and coverage
- CI workflows, which often show the complete list of checks
- instructions for people and agents, contribution guides and decision records
- hooks: `git config --get core.hooksPath`, the hooks folder, and files of hook managers
- containers, migrations, generated code and the services that the code connects to
- some tests of each kind, some source files of each module, and `git log` for the conventions
  of commits and branches

For each section of the template, write the facts that a later session needs to plan, test,
build or review. Do not describe what it sees by opening the file.

- **Architecture and boundaries:** which module may depend on which, and what enforces it.
- **Tests:** conventions, how to run one test, and the matrix: which environments exist, which
  tests need them, and which tests are skipped without them.
- **Change together:** what breaks if only one part changes, for example a schema and the code
  that is generated from it.
- **Prevention mechanisms:** where lint rules, scripts, tests and written instructions are, and
  what to do after changing one, for example clear a cache.
- **Agent instructions:** the instruction files that later sessions must read, and skills for
  the technology of the project.

## 3. Run the checks

Find the command that runs all quality gates, and compare it with CI. If there is no single
command, or it needs shell operators, write a script from
[the check template](../../templates/check.sh) to `check.sh` next to `PROJECT.md`. It contains
only commands that the project already has, and fails if a tool is missing. Make it executable.

Run it once on the current commit, and compare `git status --short` before and after. Write the
exit code and the time under Quality gates. If it needs the network, a service or an install and
nobody answers your question, run the gates that do not. Record which passed and which were not
run, and list those under Assumptions.

The loop also needs the result of each test, to see that a new test really ran and failed. If no
command of the project writes them in the format of
[the report template](../../templates/test-report.sh), write a script from it to `test-report.sh`
next to `PROJECT.md`, and make it executable:

- It runs every test that the checks run, and fails if a tool is missing.
- It takes the results from output of the test runner that is made for programs, if there is any,
  and not from text for people.
- The ID has what makes a test unique, such as its file or package, and nothing that changes from
  run to run, such as a time.
- A file or package that does not load is an `error`. It must not be left out or be `failed`.
- It writes `complete` only after the test runner has ended and every result is there.

## 4. Settings

One line each, `- Key: value`. The scripts read them, so a value has no comment or source. Put
the source in the section that describes it.

| Setting | Value |
| --- | --- |
| `Status` | `PROPOSED`, always |
| `Discovered at` | The full SHA of `git rev-parse HEAD` |
| `Check` | The command from step 3, from the root of the repository, without quotes or shell operators |
| `Test report` | The command that runs all tests and writes the result of each one to `$PL_TEST_REPORT`, with the same rules as `Check`. [The report template](../../templates/test-report.sh) describes the format |
| `Base branch` | The branch that work is merged into, from the remote, CI or the documentation. Without those, the only or the longest-lived branch, also listed under Assumptions |
| `Protected branches` | Other branches that nobody commits to directly, for example `release/*` |
| `Test paths` | Pathspecs of all tests, their helpers, test data and snapshots, or `none` if tests are inside source files |
| `Gate paths` | Pathspecs of what defines the checks: build file, configuration of linters, tests and coverage, CI, hooks, check scripts. Leave out a check or report script that is not committed yet: the loop protects the files in `Check` and `Test report` anyway |
| `Allowed commands` | What a session needs to build and test. Each item is the beginning of a command line, one or more words, and every command that starts with it runs without asking. If a program can also deploy, publish, migrate or install, take the narrow form: `<program> test`, not `<program>` |
| `Sources` | The files whose change usually alters commands, gates or conventions. Each change stops the loop until a person approves again, so take a file that also changes in normal work, such as a README or a manifest, only if a setting depends on it |
| `Features` | `.production-line/features`, or `docs` for a project that already uses it |
| `Learnings` | `.production-line/LEARNINGS.md`, or `docs/LEARNINGS.md` |
| `Stage timeout` | Only if 60 minutes for a session are not right |
| `Check timeout` | Only if 30 minutes for the check, and for the test report, are not right. Compare with the time from step 3 |

Check every item of `Test paths` and `Gate paths` by itself, because a wrong one protects
nothing and nobody notices:

1. `git ls-files -- '<item>'` must list files. A folder such as `testdata/` matches only at the
   root. For a folder at any depth, use `:(glob)**/testdata/**`.
2. No listed file may be production code.
3. Look the other way round. Search `git ls-files` for tests and gate files, by name, folder and
   content, that no item covers.
4. A gate file can also change in normal work, such as a package manifest, or be a test, which
   goes under both settings. Report it: a task that changes it needs `May change`.

Every file under `Sources` must be committed in `Discovered at`, without changes since. A new
check or report script is therefore not a source.

Then try the report with [the script of the loop](../../scripts/test-report.sh), from the root of
the project. It prints the report, or the reason why it is not valid:

1. Run it twice. Both runs must have the same IDs and results, every test that the test runner
   counts, and no `failed` or `error`. `git status --short` must not change.
2. Add a test that fails, one that is skipped and a file with tests that does not load, each in
   its own new file. They must be `failed`, `skipped` and `error`. If one stops the others from
   running, try them one at a time.
3. Delete these files, and compare `git status --short` with before.

## 5. What would stop the loop

The loop runs without a person: it wants a commit with failing tests, then one that passes, and
it stops at anything unexpected. Look for each of these problems, which stop the loop or weaken
it. They go into your report, not into the file, with the source and what the person can do:

- The checks fail now, or sometimes, or need a tool that is not installed.
- The checks need the network, a database, a container, a service or a secret. Say if it is
  available here, and if an agent in a sandbox can reach it.
- The checks change tracked files, for example because they format the code, or leave new files
  that Git does not ignore.
- The checks do not run the tests, pass with no tests at all, do not see a test in another
  folder, or skip a tool or test silently if something is missing.
- The result changes without a change of the code, for example with a tool at its latest version
  or a list of known vulnerabilities.
- The test report is not valid, has a test that fails, or changes tracked files.
- The test report differs between two runs, because a test is flaky or an ID changes. That makes
  a red invalid.
- The test report has tests that are skipped here, because something that they need is missing. A
  new test of that kind is no valid red.
- A gate runs only in CI.
- The checks or the test report ask for input, or take longer than `Check timeout`.
- A commit hook runs the tests or the checks. It refuses the commit with the failing tests of
  stage 2.
- A hook changes files, or refuses the commit messages or their trailer. A signature needs a
  password.
- Tests are inside source files. With `Test paths: none` nobody checks that the build leaves
  them alone.
- The current branch is the base branch or a protected one, or there are uncommitted changes.
- An existing `PLAN.md` has no `- Status:` line, or an open box in a `TASKS.md` is not in the
  format `- [ ] T01 — title`.

## 6. Hand over

Read the finished file once more against its sources: open each file and line that you cite. Move
to Assumptions what you do not find there.

Run [the artifact check](../../scripts/artifacts.sh) from the root of the project, alone and once
with the directory of each existing feature. Correct what it reports about `PROJECT.md`, and
report the rest: it stops the loop.

Leave `Status: PROPOSED` and stop. Report where the file is, what would stop the loop, the
assumptions as questions, and the settings that deserve a careful look: `Check`, `Test report`,
`Allowed commands`, `Test paths` and `Gate paths`. Only a person approves the file. Approving it
approves the commands that sessions may run. The person then commits it, with the check script
and the report script.

## Refresh

1. List what changed: `git diff --name-only <Discovered at> HEAD -- <each file in Sources>`. If
   the commit does not exist any more, compare every source with the file.
2. Read those changes, and look for new files that should be a source. If a required setting is
   missing, such as `Test report` in an older file, add it with steps 3 and 4.
3. Open every other citation in the file again, because facts also come from files that are not
   under `Sources`.
4. Correct only what differs. Keep the other facts and what a person added as they are. Remove a
   fact whose source is gone.
5. Run the checks and the test report again, repeat the test of the two path settings, and go
   through step 5.
6. Update `Discovered at`, and set the status back to `PROPOSED`, even if only the commit
   changed. Report each difference, so that the person can approve it quickly.
