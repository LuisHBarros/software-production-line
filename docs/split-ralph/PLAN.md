# Split ralph.sh

- Status: APPROVED

<!-- Only a person changes the status to APPROVED. -->

## Problem

`scripts/ralph.sh` has 1,285 lines and 90 functions: the flow of the loop, the conditions to start,
the state of a session, the rules for commits, the verdict on a red, recovery, the text of a session,
Git and processes. About 40 shared variables connect them, and nothing says who sets which. A small
change needs an understanding of the whole file.

## Requirements

1. Split `ralph.sh` into files with one responsibility each.
2. `ralph.sh` stays the entry point and shows the order of the loop.
3. Each file says what it is for. Each shared variable is explained where it is declared, and a
   function that uses a local variable of its caller says so.
4. The functions move almost unchanged. The loop behaves as it does today.

## Acceptance Criteria

- AC-01: The existing tests pass, and no assertion in them changes.
- AC-02: `ralph.sh` and `scripts/loop/` define each function once. `ralph.sh` has only the arguments
  and the flow.
- AC-03: Loading a file of the loop only defines functions and variables. It prints nothing and
  changes nothing outside the shell.
- AC-04: A session that changes or deletes the files of the loop does not affect the loop that runs.
- AC-05: If a file of the loop is missing, the loop ends with an error before any session.
- AC-06: The loop works from another project, and with spaces or `&` in the path of the framework.
- AC-07: `CLAUDE.md`, `README.md`, `PROJECT.md` and `LEARNINGS.md` name the right files.
- AC-08: `.production-line/check.sh` passes without a new suppressed warning.
- AC-09: Each file starts with its purpose, and each shared variable has a comment.

## Business Invariants

- Arguments, messages, exit codes, trailers and what an adapter gets stay the same.
- The state file keeps its format, so the new loop can continue a run that the old one left.
- Every end of the loop still stops the processes, goes back to the branch, keeps the failure and
  releases the lock.
- The verdict on a red and its evidence file stay the same.

## Existing Architecture

- `ralph.sh` already has sections with comments. They are close to the new files.
- `lib.sh` is shared by `ralph.sh`, `check.sh`, `test-report.sh` and `artifacts.sh`. It stays.
- `fail` ends the loop from anywhere through `end`, which calls functions of several sections.
- Some functions use local variables of their caller. `save_evidence` and `red_reasons` read those of
  `judge_red`. `check_fix`, `judge_red` and `judge_red_below` hide `tests` and `earlier_project`
  behind local ones, which `read_earlier_test_paths` then sets.
- `usage` prints line 2 of its own file, so it has to stay in `ralph.sh`.
- Bash reads all of `ralph.sh` before `main` starts, so a session can change it. The new files must be
  loaded before `main` for the same reason.
- `check.sh` runs shellcheck on every file alone. It warns about a variable that is only read, or only
  set, in the file and in those that it loads.

## Proposed Design

**A chain.** Each file of `scripts/loop/` loads only the one below it, and `ralph.sh` loads the top.

| From top to bottom | Responsibility |
| --- | --- |
| `scripts/ralph.sh` | The arguments and the flow: `main`, `run_task`, `read_arguments`, `usage` |
| `loop/start.sh` | The settings, and what must be true before the first session and before a task |
| `loop/recovery.sh` | What an earlier run left |
| `loop/checks.sh` | Run `Check` and `Test report`, and protect their commands |
| `loop/verdict.sh` | Judge the red of a task |
| `loop/session.sh` | Run a session, check what it did, and its state |
| `loop/commits.sh` | What a commit of a session may change |
| `loop/prompt.sh` | The text and the allowed commands of a session |
| `loop/tasks.sh` | The tasks in `TASKS.md` and their trailers |
| `loop/git.sh` | Lists of files, the Git settings, older commits and stashes |
| `loop/process.sh` | The lock, time limits and stopping processes |
| `loop/end.sh` | Every end of the loop: `end`, `fail`, `warn`, `keep_failure`. Loads `lib.sh` |

**The rule for variables.** A shared variable is declared in the lowest file that reads it. A file may
use only the variables that it or a file below declares, so no shellcheck warning has to be suppressed.
Functions have no such rule: `fail` calls up the chain, which
works because everything is loaded before `main` starts.

**What checks the rule.** Shellcheck notices a variable that is used too low.
`.production-line/check-loop-variables.sh` notices one that is declared too high, but only in the usual
forms, because it reads the sources as text:

- Declarations at the top level: `v=` and `declare`, also several on one line.
- Reads: `$v`, `${v…}`, `-v v`, and bare names in `(( ))`, in subscripts, in the offset and length of a
  slice, in `let` as a command of its own, and beside `-eq`, `-lt` and the like on the line of the `[[`,
  `&&` or `||` before them.
- Locals: `local` and `declare` in a function.

Not covered, even though they look like the forms above: slices of `$1` or `$@`, a slice with `${…}` inside
it, a bare name after an inner `]` in a subscript, a bare name on a later line than its `((`, and a
comparison inside parentheses in `[[ ]]`. These are the known cases, and there can be others.

Other forms are outside the rule's check: it may miss them or report them wrongly. The review of a change
to the loop has to look at those.

**What changes besides the place,** each time so that a variable is read where the rule wants it:

- `judge_earlier_red` returns by itself if `judged` has the task. Today `main` asks before the call.
- `keep_failure` no longer declares `problem` as local. The loop is ending, so nobody reads it later.
- `here` is set in `end.sh`, from the path of that file.
- Shared variables that had no declaration get an empty one.

**How it was tried.** A script made this split in a copy outside the repository. There shellcheck
reported nothing, also after each of the five steps in `TASKS.md`, and all tests passed unchanged. A
comparison of all functions showed only the changes above. The time to start was the same.

## Alternatives Considered

- **Ten files, with `end`, `fail` and `warn` in `ralph.sh`,** as approved with the requirements. Every
  file needs `fail`, and shellcheck does not see that `step` is read there. So `end.sh` is an eleventh
  file.
- **One file with all variables, loaded by the others.** Tried: shellcheck warns about most of them,
  because it does not see who reads them.
- **Every file loads all that it uses.** Tried: the files need each other in a circle, and shellcheck
  did not finish within two minutes.
- **`ralph.sh` loads all files by name, or with a pattern.** By name, each file alone has warnings.
  With a pattern, a missing file is not noticed either.
- **Parameters in place of shared variables.** Cleaner, but it rewrites most functions. Out of scope.

## Affected Components

- New: `scripts/loop/` with eleven files, and `tests/loop_files_test.sh`.
- `scripts/ralph.sh`, `CLAUDE.md`, `README.md`, `tests/text_test.sh`.
- By a person or project-discovery, after the loop: `.production-line/PROJECT.md`, whose section
  Architecture says that `session_text` is in `scripts/ralph.sh`.
- By stage 8, after the loop: `docs/LEARNINGS.md`, where the mechanism of L-003 says that
  `command_files` and `require_same_command` are in `scripts/ralph.sh`.
- No change: `lib.sh`, `check.sh`, `test-report.sh`, `red.sh`, `artifacts.sh`, the adapters, the prompts
  and the templates. No message changes, so the guide for people needs no update for them.

## API and Data Contracts

- A file of the loop can be loaded alone: `. scripts/loop/tasks.sh`. It needs no variable from outside,
  and gives the functions and variables of its own and of the files below.
- The tests may call these functions, which exist today: `limited`, `took_too_long`, `list`,
  `list_committed`, `except`, `next_task`, `box`, `is_ticked`, `with_links`, `save_session`,
  `replace_recorded`, `recorded`, `check_box`, `only_earlier_tests_failed`, `list_way`,
  `read_test_paths`.
- They keep their parameters. No declaration is needed in stage 2.

## Failure Scenarios

- A file is missing or cannot be read: `set -e` ends the loop while it loads. Bash names the file.
- A session deletes or changes `scripts/loop/`: the functions are in memory already. `check.sh`,
  `test-report.sh`, `red.sh`, `artifacts.sh` and `lib.sh` are read again on each call, as today.
- The old loop was interrupted, and the new one starts: it finds the same state file and trailers.
- The loop fails before a setting was read: `end` finds an empty variable in place of an unset one.

## Test Strategy

- The existing tests of the loop prove that the behavior is the same.
- `tests/loop_files_test.sh`: loading, a missing file, a session that deletes the files, the place of
  the functions and the comments. It also calls some functions directly, with one file loaded.
- These tests check that the file exists before they load it. Otherwise a missing function ends with
  the code 127, which the report calls an `error` and not a `failed`.
- `tests/text_test.sh`: the documents name the new directory.
- The review compares all functions before and after, with `declare -f`.

## Risks

- **A change in a moved function that no test notices.** The comparison in the review finds it.
- **The place of a variable follows shellcheck and not only its meaning.** For example, `tests` is
  declared in `end.sh`, because the last warning reads it. The comment says who sets it.
- **The files are not independent.** They still share variables. The split makes that visible, and does
  not remove it.
- **Open branches that change `ralph.sh`** get conflicts. `feature-verification` does not change it.

## Migration and Rollback

- Projects change nothing. The command and its arguments are the same.
- Who copied only some files of `scripts/` needs `scripts/loop/` too.
- To go back, revert the commits. State files work in both directions.

## Out of Scope

- Fixes and new features, also the open question about rule 4 of the verdict in `LEARNINGS.md`.
- Splitting `artifacts.sh` or `lib.sh`.
- Fewer shared variables.

## Definition of Done

- Every acceptance criterion has a test or a named check, and the new tests were seen failing first.
- `.production-line/check.sh` passes.
- The comparison of all functions shows only the changes under Proposed Design.
- `PROJECT.md` is refreshed and approved again, and L-003 names the new file.
