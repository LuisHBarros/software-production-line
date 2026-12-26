# Verification — terminal-diffs-metrics

- Reviewed commit: 1337c8bbb73f79246c07601df7016bbb388d9b6c
- Verified commit: 89a95643cbbece904e74a6d6e04af103dcea7328
- The first verification was at 6589ecd537e3a8a96047a3aaf0533b8525bcc6cd and found R-006 only partly resolved. FIX-007
  came after it. In `spl/`, only the seven files of that fix differ between the two commits. This second one
  verified R-006 again and looked for effects of FIX-007 on the other findings. What was run only at the first
  commit says so.
- Executed on the verified commit: all 459 Go tests of `spl/`, in parts, `go vet ./...`, `gofmt -l`, `bash -n` on all
  scripts, and `text_test.sh`, `artifacts_test.sh` and `adapters_test.sh`. All pass.
- Executed on the reviewed and the verified commit: the same scripts with a build of each, in copies of the Go
  fixture, with a stub in place of the agent. They reproduce R-001, R-002, R-004, R-005 and R-006.
- Executed at the test commit of each fix, in a worktree of its own: the regression tests, seen failing. Those of
  FIX-001 to FIX-006 only during the first verification.
- CI, not run here: `check`, with the other shell tests and ShellCheck, and SonarCloud passed on a9eb92d8, the last
  commit of FIX-007. The verified commit differs from it only in `docs/terminal-status.md`.
- Inspection only: every change to the code since the review, and the original failure of R-003.
- Not tried: a real agent, macOS and Windows. `How to use it/` was not read, since agents may not open it.

Neither of the two sessions that verified wrote a fix.

## R-001 — The home screen never reads the status again

Status: RESOLVED

Evidence:
- Original failure, run in a real terminal of 60x20 and 120x40: `REVIEW.md` changed while the findings were open,
  and after Esc the home screen still said `7-verification`. The key `r` did nothing.
- Now it says `decide` after Esc from the findings, the metrics and a diff, and after `r`. After an error it shows
  the status again with `r` once the cause is gone. The help names `r`, and the footer fits at both sizes.
- Every way back goes through `pressCover` in `spl/internal/tui/tui.go`, so no screen can miss it.
- At 6589ecd, 139,400 random steps with late answers, errors and other branches: no wrong screen. No file of
  `spl/internal/tui` has changed since.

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
  at 6589ecd, from a new clone in an empty home directory: build, version, status, diff, loop, import, metrics and
  the export. Each ends with 0 and does what the text says. The database and the logs are where it says, with mode
  600 for logs.
- It says that only `spl loop` records costs and that an import comes before the merge. `spl/` is in the tree under
  Architecture, Installation names the section, and the usage text names the decisions.
- `README.md` and the usage text have not changed since. `spl` still has the same commands and options.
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

Status: RESOLVED

Evidence:
- Original failure, run: `spl diff reviewed head` with ESC in the reviewed commit, and `spl status` with ESC in
  `Base branch`, print it on stderr. Both are safe since FIX-003.
- The first verification found one message that was still raw: the warning of `spl/internal/agents/session.go` that the
  tokens and the cost of a session are unknown. FIX-007 found two more, that an agent cannot start and that nothing
  differs between two points of `spl diff`.
- Reproduction of the first, run on the reviewed commit, before FIX-007 and now: clone a repository with a submodule
  whose name in `.gitmodules` has ESC, run `spl loop` in the submodule, and let the session put a directory in place
  of `spl/usage-*/usage.jsonl`. The first two print the raw ESC, on stdout, because `ralph.sh` puts the stderr of
  its sessions there. Now the warning says `…/modules/red?[31m?]0;title?/spl/usage-…`.
- The other two, run on both sides of FIX-007: `spl usage` with an agent that is not there or may not be executed, and
  `spl diff` with a branch that has U+009B and U+202E in its name. They were raw, and are safe now.
- The cause is gone: `spl/internal/visible` has the rule and imports nothing of `spl`, so `internal/agents` can use it
  too. `app.Visible` and `app.VisibleLines` call it. Both messages of a session go through `say`.
- Other places with the same cause: every place in `spl/` that prints was read, and what the screens draw. No raw one
  was found. ESC, U+009B and U+202E in branches, files, commit subjects, settings, decisions, findings, paths and
  arguments were tried, and every command ran with some of them. In a real terminal of 60x20 and 120x40 the screens
  for the status, the findings, the metrics, an attempt with its log, and the diff had such texts too. No such
  character reached it.
- What is not a text of `spl` passes through as before: the output of a loop whose agent prints ESC, U+202E and a
  single byte 0x9B on stdout and stderr is the same with the builds before and after FIX-007, but for a duration.

Regression test:
- Yes. At `22507c8` four tests fail (first verification). At `16d6e18` the three tests of FIX-007 fail, each because
  of the raw character. `a9eb92d` changed no test.

Remaining risks:
- `ralph.sh` itself prints the path of the Red evidence and the arguments as they are, also through `spl loop`. The
  plan allows it.
- A file name with a line break makes a second line in an error.
- `spl/internal/metrics/export.go` has its own copy of the rule, with the same result. A change has to go to both.

## New defects

None. FIX-007 changes only how the three messages show such characters. In the two messages of a session a tab is four
spaces now, as in the other errors.

The package `spl/internal/visible` is not in the list under Proposed Design in `PLAN.md`. No rule of the project is
against it: it imports nothing of `spl`, and `internal/tui` still imports only `app`. FIX-007 in `TASKS.md` describes
it.

The fixes were also tried together: the text, both exports and the screen on the same imported and recorded
attempts, warnings beside each format, and the home screen after the changed metrics screen.

## Recommendation

APPROVE — R-001 to R-006 are resolved, and the fixes introduced no defect.

R-010 leads to a learning and has no section. R-007 to R-009 are deferred, and R-011 is rejected.
