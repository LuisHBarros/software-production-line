# Verification — terminal-diffs-metrics

- Reviewed commit: 1337c8bbb73f79246c07601df7016bbb388d9b6c
- Verified commit: 6589ecd537e3a8a96047a3aaf0533b8525bcc6cd
- Executed on the verified commit: all 456 Go tests of `spl/`, in parts, `go vet ./...`, `gofmt -l` and `bash -n`
  on all scripts. All pass. `tests/run.sh`: 659 of 661 pass. The two others fail only because of this machine:
  `test_typescript_completes` needs a newer Node.js than 22, and `test_warns_without_flock` meets a wrapper around
  `rm`. Both pass in CI.
- Executed on both commits: the same scripts with a build of each, in copies of the Go fixture, with a stub in
  place of the agent. They reproduce R-001, R-002, R-004, R-005 and R-006.
- Executed at the test commit of each fix, in a worktree of its own: the regression tests, seen failing.
- CI, not run here: `check` and SonarCloud passed on 7b2b0f13, which has the same files as the verified commit
  (`git diff` is empty). ShellCheck is only from there: the 0.9 of this machine reports infos that the version of
  CI does not. No script changed since the review.
- Inspection only: every change to the code since the review, and the original failure of R-003.
- Not tried: a real agent, macOS and Windows. `How to use it/` was not read, since agents may not open it.

This session wrote and reviewed none of the fixes.

## R-001 — The home screen never reads the status again

Status: RESOLVED

Evidence:
- Original failure, run in a real terminal of 60x20 and 120x40: `REVIEW.md` changed while the findings were open,
  and after Esc the home screen still said `7-verification`. The key `r` did nothing.
- Now it says `decide` after Esc from the findings, the metrics and a diff, and after `r`. After an error it shows
  the status again with `r` once the cause is gone. The help names `r`, and the footer fits at both sizes.
- Every way back goes through `pressCover` in `spl/internal/tui/tui.go`, so no screen can miss it.
- 139,400 random steps with late answers, errors and other branches, on the code with all six fixes: no wrong screen.

Regression test:
- Yes. At `072ba50` 14 tests fail beside those of the two golden files, for the reported reason.
- `2211e27` changed one test after the fix, without a trailer. The tests as they are now fail in the same places
  with the old `tui.go` and `keys.go`. One case no longer looks at the home screen after Esc without an error,
  which `TestTheWayBackReadsTheStatusAgain` does.

Remaining risks:
- Each `r` starts a read, and none stops the one before. The review of the fix measured about 230 Git processes
  after holding the key for 6 s. It ends by itself. Not measured again here.

## R-002 — spl metrics without --export prints only the usage text

Status: RESOLVED

Evidence:
- Original failure, run: `spl metrics` and `spl metrics --stage 3-build` print the usage text and end with 2.
- Now both print the figures and end with 0. In the same project they are those of the metrics screen and of the
  JSON, with the marks for partial and estimated costs and the tasks left out.
- The screen and the command take them from one place, `Figures` in `spl/internal/app/metricstext.go`.
- A missing or wrong format, an option that is there twice, an unknown one and one argument too many still end
  with 2 and print nothing on stdout. A broken database ends with 1.

Regression test:
- Yes. At `26c3390` four tests fail, each with the usage text and exit code 2.

Remaining risks:
- None.

## R-003 — No text for a person says how to install or use spl, and the help of spl import is out of date

Status: RESOLVED

Evidence:
- Original failure, read: in the README only the two lines on variables of an adapter name `spl`, and the usage text
  of `spl import` names only sessions.
- Now `README.md` has the section "The terminal app". Every command in its `sh` blocks was run as it stands there,
  from a new clone in an empty home directory: build, version, status, diff, loop, import, metrics and the export.
  Each ends with 0 and does what the text says. The database and the logs are where it says, with mode 600 for logs.
- It says that only `spl loop` records costs and that an import comes before the merge. `spl/` is in the tree under
  Architecture, Installation names the section, and the usage text names the decisions.
- What it says about filters, imported attempts and the key `r` fits what the other five fixes do.

Regression test:
- Yes. At `4ed254e` two tests fail: there is no section, and the line of the import has no decisions.

Remaining risks:
- The clone command in Installation takes `main`, which has `spl` only after the merge of this branch.
- The test does not notice a command in the README that `spl` no longer has.
- Nobody could check if the guide in `How to use it/` needs a line about `spl`.

## R-004 — Nothing marks an imported attempt, on the screen or in the exports

Status: RESOLVED

Evidence:
- Original failure, run: T01 with `ralph.sh`, FIX-001 with `spl loop`, then an import. The two older attempts of
  T01 stood above FIX-001 without a mark, and no field of the exports named them.
- Now FIX-001 is at the top. The attempts of T01 say `imported` in the list and on their own screen, and have
  `imported` true in JSON and CSV. That of FIX-001 has false. Enter on the third line opened the third attempt.
- The task that the figures leave out is the one with the mark.

Regression test:
- Yes. At `a675c08` three tests fail: the order in the list, its golden files, and the field in the exports.

Remaining risks:
- With a filter for the risk, stage or model, an export can hide the imported session that is the reason why a task
  is left out of the cost per task. The README says so.

## R-005 — A filter with a typing error exports zeros as if nothing had happened

Status: RESOLVED

Evidence:
- Original failure, run: `--feature tips`, `--stage test`, `--risk low` and `--model gpt` end with 0 and no message.
- Now each gives one line on stderr with the values that there are, for the text and for both exports. The exit code
  is still 0. The right value of each gives none, and neither do two values that exist but never together.
- A feature with `./` before it, `/` after it or as an absolute path gives no warning, also from a subdirectory and
  from another worktree.

Regression test:
- Yes. At `fbf8b91` three tests fail, because stderr is empty.

Remaining risks:
- The warning lists every value in one line, however many there are.

## R-006 — Error messages of the command line print control characters from files

Status: PARTIALLY_RESOLVED

Evidence:
- Original failure, run: `spl diff reviewed head` with ESC in the reviewed commit, and `spl status` with ESC in
  `Base branch`, print it on stderr.
- Both are safe now. So are the version, the JSON of the status and every other command that was tried, with ESC,
  U+009B and U+202E in branches, files, commit subjects, settings, decisions and arguments. Only what `ralph.sh`
  itself prints passes through `spl loop` unchanged, as planned. A program still reads the right branch from the JSON.
- **One message of spl still prints such characters:** the warning in `spl/internal/agents/session.go:73`, that the
  tokens and the cost of a session are unknown. It has the path of the usage file, which is in the Git directory. In
  a submodule that path has a name from `.gitmodules` of the cloned repository.
- Reproduction, run on both commits with the same result: clone a repository with a submodule whose
  name has ESC, run `spl loop` in the submodule, and let the session put a directory in place of
  `spl/usage-*/usage.jsonl`. stderr has `spl: warning: …/modules/red` with the raw ESC.
- The finding expects that every message goes through `app.Visible`, and FIX-003 that no output of `spl` itself has
  such a character. FIX-003 found four places in `spl/cmd/spl` and did not look in `internal/agents`.
- The message in line 103 of the same file is printed the same way. It has only the path of the agent from `PATH`, so
  no file of a repository can change it. Read, not run.

Regression test:
- Yes, for the places that were fixed: at `22507c8` four tests fail. No test covers the warning above.

Remaining risks:
- Small. The warning needs a usage file that cannot be written, and `ralph.sh` prints the same path as it is, which
  the plan allows. `internal/agents` cannot import `app`, so a correction needs another way to the same function.
- A file name with a line break makes a second line in an error.

## New defects

None. The open message of R-006 is older than the fixes.

The fixes were also tried together: the text, both exports and the screen on the same imported and recorded
attempts, warnings beside each format, and the home screen after the changed metrics screen.

## Recommendation

REQUEST_CHANGES — R-001 to R-005 are resolved. R-006 is still open in one warning,
`spl/internal/agents/session.go:73`. It is P3 and hard to reach, but the finding covers it.

R-010 leads to a learning and has no section. R-007 to R-009 are deferred, and R-011 is rejected.
