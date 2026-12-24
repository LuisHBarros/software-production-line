---
name: project-discovery
description: Find out how a repository is built, checked, tested and organized, and write it to PROJECT.md for the production line, with a source for every fact. Use it to start with the production line in a new or existing project, or to refresh PROJECT.md after its build, checks, CI or conventions changed or because the loop says that a source changed.
---

# Project discovery

Write what is true about this repository, and show where you saw it. A gap is better than a
guess: the scripts use the settings, and later sessions believe the facts.

## Rules

- Every fact names its source: a file and line, `build.yml:12`, or a command that you ran, with
  its result. What you conclude, remember or expect has no source.
- What has no source goes only under Assumptions, with what would confirm it. Do not fill a
  section because it is there. Write "none found" and where you looked.
- What the documentation says and what the configuration does can differ. The configuration is
  the fact. Report the difference.
- Run commands that only read, and the build, lint and test commands of the project. Ask before
  you run one that installs something, uses the network, starts a service or changes data.
  Never deploy, publish or migrate.
- Never copy a password, key or token into the file, only the name of the variable.
- Write only `PROJECT.md`, and a check script if the project needs one. Do not repair the
  project, and do not commit.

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

Find the command that runs all quality gates. Compare it with CI: a check that only runs there
is a gap to report. If there is no single command, or it needs shell operators, write a script
at `.production-line/check.sh`, or next to `PROJECT.md` if that is in `docs/`, from
[the check template](../../templates/check.sh). It contains only commands that the project
already has, and it fails if a tool is missing. Make it executable.

Run it once on the current commit. Note the exit code and the time, and compare
`git status --short` before and after.

## 4. Settings

One line each, `- Key: value`. The scripts read them, so a value has no comment or source. Put
the source in the section that describes it.

| Setting | Value |
| --- | --- |
| `Status` | `PROPOSED`, always |
| `Discovered at` | The full SHA of `git rev-parse HEAD` |
| `Check` | The command from step 3, from the root of the repository, without quotes or shell operators |
| `Base branch` | The branch that work is merged into. Its source is the remote, CI or the documentation, not its name |
| `Protected branches` | Other branches that nobody commits to directly, for example `release/*` |
| `Test paths` | Pathspecs of all tests, their helpers, test data and snapshots, or `none` if tests are inside source files |
| `Gate paths` | Pathspecs of what defines the checks: build file, configuration of linters, tests and coverage, CI, hooks, check scripts |
| `Allowed commands` | The commands that a session needs to build and test. Approval lets sessions run them without asking, so keep the list short, without commands that deploy, publish or push |
| `Sources` | The files that define commands, gates and conventions. A later change to one of them makes this file outdated |
| `Features` | `.production-line/features`, or `docs` for a project that already uses it |
| `Learnings` | `.production-line/LEARNINGS.md`, or `docs/LEARNINGS.md` |
| `Stage timeout` | Only if 60 minutes for a session are not right |
| `Check timeout` | Only if 30 minutes for the check are not right. Compare with the time from step 3 |

Check every item of `Test paths` and `Gate paths` by itself, because a wrong one protects
nothing and nobody notices:

1. `git ls-files -- '<item>'` must list files. A folder such as `testdata/` matches only at the
   root. For a folder at any depth, use `:(glob)**/testdata/**`.
2. No listed file may be production code.
3. Look the other way round. Search `git ls-files` for tests and gate files, by name, folder and
   content, that no item covers.
4. A file can be a gate and also change in normal work, for example a package manifest. Keep it
   under `Gate paths` and report that such tasks need `May change`.

Every file under `Sources` must be committed in `Discovered at`, without changes since. A check
script that you have just written is therefore not a source. The loop protects it anyway.

## 5. What would stop the loop

The loop runs without a person: it wants a commit with failing tests, then one that passes, and
it stops at anything unexpected. Look for each of these, and report every one that applies, with
its source and what the person can do:

- The checks fail now, or sometimes, or need a tool that is not installed.
- The checks need the network, a database, a container, a service or a secret. Say if it is
  available here, and if an agent in a sandbox can reach it.
- The checks change tracked files, for example because they format the code, or leave new files
  that Git does not ignore.
- The checks do not run the tests, or skip a tool or test silently if something is missing.
- The checks ask for input, or take longer than `Check timeout`.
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
assumptions as questions, and the settings that deserve a careful look: `Check`,
`Allowed commands`, `Test paths` and `Gate paths`. Only a person approves the file. Approving it
approves the commands that sessions may run. The person then commits it, with the check script.

## Refresh

1. List what changed: `git diff --name-only <Discovered at> HEAD -- <each file in Sources>`. If
   the commit does not exist any more, compare every source with the file.
2. Read those changes, and look for new files that should be a source.
3. Correct only what differs. Keep the other facts and what a person added as they are. Remove a
   fact whose source is gone.
4. Run the checks again, repeat the test of the two path settings, and go through step 5.
5. Update `Discovered at`, and set the status back to `PROPOSED`, even if only the commit
   changed. Report each difference, so that the person can approve it quickly.
