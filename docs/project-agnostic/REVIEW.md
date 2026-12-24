# Review — project-agnostic

- Base: main, fd9fb9f5a0fc4cfd15e96f24bf08bb10cae862f8
- Merge base: fd9fb9f5a0fc4cfd15e96f24bf08bb10cae862f8
- Reviewed commit: fdc2b6a9fe724cde0fafa144039f3a9ff98d399e
- Scope and limitations: the whole branch. Two independent reviews looked at 5e87d98, one at the
  scripts and tests, one at the texts. They reported 19 problems. 18 were corrected afterwards and
  are not listed: every reproduction of the scripts was run again on the reviewed commit, and the
  corrections of the texts were only read. No separate review looked at the corrections.
  `scripts/check.sh` was rewritten as planned in T03. No tests were removed, skipped or weakened.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| AC-01 | MET | `tests/text_test.sh`, `project_words` |
| AC-02 | MET | `tests/stacks_test.sh`: Go, Python and TypeScript with their real test runners |
| AC-03 | UNVERIFIED | Two trials, on a Go and a TypeScript project, invented nothing; one wrong fact was found and corrected. Not tried on all fixtures or with both agents |
| AC-04 | MET | `tests/loop_start_test.sh`, `tests/settings_test.sh` |
| AC-05 | MET | `tests/check_test.sh` |
| AC-06 | UNMET | Holds within one run (`tests/loop_protected_test.sh`), but not when the loop is started again: R-001 |
| AC-07 | UNVERIFIED | `tests/adapters_test.sh` with stubs. No real session was started |
| AC-08 | UNMET | Holds within one run (`tests/loop_git_test.sh`), but not when the loop is started again: R-001 |
| AC-09 | MET | `tests/loop_checks_test.sh` |
| AC-10 | UNMET | Holds within one run (`tests/loop_checks_test.sh`, `tests/loop_fix_test.sh`), but not when the loop is started again: R-001 |
| AC-11 | MET | `tests/loop_limits_test.sh`. Processes that leave the process group are only found on Linux |
| AC-12 | MET | `tests/loop_resume_test.sh` |
| AC-13 | MET | `tests/loop_report_test.sh`, `tests/loop_start_test.sh` |
| AC-14 | MET | `tests/loop_start_test.sh`, `tests/text_test.sh` |
| AC-15 | MET | `tests/text_test.sh` |
| AC-16 | MET | `tests/artifacts_test.sh`, `tests/text_test.sh` |
| AC-17 | UNVERIFIED | `tests/artifacts_test.sh` for the counts. Learn was not run twice |
| AC-18 | MET | `tests/artifacts_test.sh` for the fields. The skill was only read |
| AC-19 | MET | The Python project keeps its features in `docs/` (`tests/stacks_test.sh`) |
| AC-20 | MET | `README.md`. Its commands for the scripts were run on the Go project with stub agents |
| AC-21 | MET | One blind run on the fixture found the eight planted problems, with their evidence |
| AC-22 | MET | `tests/artifacts_test.sh` for the scripts. The stages were only read |

## Verification evidence

- Executed: `.production-line/check.sh`, exit code 0, 358 tests.
- CI: unavailable, this repository has none.
- Inspection only: stages 0 to 9 as prompts, and both adapters with a real agent.

## Findings

### R-001 — Starting the loop again hides some failures

- Severity: P1
- Confidence: High
- File: scripts/ralph.sh, `check_last_task` and `run_session`
- Requirement: AC-06, AC-08, AC-10
- Decision: APPROVED

**Problem** — The loop records nothing about a session that it did not accept. The next run judges
only the commits, by the stage in the trailer that the session wrote, and takes the current Git
settings and untracked files as given.
**Impact** — A person who starts the loop again without reading why it failed gets `DONE` for a
weakened test, a changed gate, a file that is not committed or a changed Git configuration.
**Reproduction** — In stage 3, tick the box and do one of these: change a test in a commit with the
trailer `T01 test`; change a gate in a commit without a trailer; leave a new file uncommitted; set
`core.hooksPath`. The first run ends with `FAILED`, the second with `DONE`. If the loop is killed
before it looks at the session, the file that is not committed is never reported.
**Expected behavior** — The same failure, until a person commits on top or cleans up.
**Regression test** — The four cases and the kill, each with a second run, in
`tests/loop_resume_test.sh`.

The correction needs a small state file in the Git directory: the task, the stage, HEAD, the Git
settings and the untracked files before each session, deleted when the loop accepts the result.
`PLAN.md` says that recovery uses no state file, so approving this finding changes the plan too.

## Risks and optional improvements

- A defect that stage 7 finds has no ID of a finding, so stage 5 cannot plan it. It needs a review.
- Bash 4.4 and macOS were not tried.
- The `Discovered at` of a `PROJECT.md` must stay in the history. A squash or rebase merge removes
  it, and then the loop asks for a new discovery.
- `Stage timeout` is for a whole session, which runs the checks several times.

## Recommendation

REQUEST_CHANGES — because of R-001. Decide on it, and do one real task with each agent before you
rely on the loop.
