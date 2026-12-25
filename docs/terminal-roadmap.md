# SPL terminal roadmap

Planning only. Build a Go terminal application with Bubble Tea and Lip Gloss. From a project
checkout, `spl` should show the next action, the selected tool and model, and the evidence behind
each decision. A developer should be able to finish a feature without copying prompts or editing
approval fields by hand. The web frontend belongs to v2.

## Extend the existing workflow

Keep Git and Markdown authoritative for project settings, tasks, approvals and findings. Read
`PROJECT.md` to locate artifacts. Preserve the existing prompts, skills, adapters and standalone
Bash workflow. Keep all workflow decisions in Go services shared by the CLI, TUI and future web UI.

Use `scripts/ralph.sh` for task execution. Respect its lock, Red validation and recovery rules.
Distinguish DONE, LIMIT and FAILED even when the exit code is zero. Reuse the artifact, check and
test-report scripts.

## V1 delivery order

1. Ship advanced diffs and metrics in the first usable build
   ([terminal-diffs-metrics](terminal-diffs-metrics/PLAN.md))
   - Show the project, branch, feature, next action and blockers. Support a narrow terminal and
     keyboard-only navigation.
   - Compare the merge base, reviewed SHA, fix commits and current worktree. Offer unified and
     side-by-side views, syntax highlighting, file and hunk navigation, search, whitespace toggles
     and jumps from findings. Flag stale findings when the revision changes.
   - Record run, task, stage, attempt, revision, adapter, model, effort, timestamps and outcome
     from day one. Track retries, human interventions, tokens and cost when available. Redact
     secrets and keep missing values distinct from zero.
   - Filter by feature, risk, stage and model. Show sample size, first-pass rate, median and p95
     duration, cost per accepted task and drill-down to evidence. Count expected Red separately
     from failed runs. Export JSON or CSV.
2. Guide execution and decisions
   ([terminal-guided-execution](terminal-guided-execution/PLAN.md))
   - Add onboarding, feature creation and Continue. Keep Requirements and Plan in one interactive
     session until approved requirements are saved. Start later stages fresh.
   - Route through a local adapter using `PL_STAGE` and `PL_TASK`. Resolve tool, model and effort
     by task override, risk rule, stage and user default, in that order. Preview the route and
     stop on unsupported options.
   - Stream logs, support cancellation and show recovery instructions. Review diffs alongside
     findings. Save explicit decisions atomically, detect concurrent edits and validate artifacts
     before proceeding.
3. Terminal backlog before v1 is complete ([terminal-backlog](terminal-backlog/PLAN.md))
   - Agent Evals. Run versioned tasks on the existing Go, Python and TypeScript fixtures. Grade
     behavior with independent acceptance checks. Include a false Red, a rejected finding and a
     repeated Learn run.
   - Task Replay. Capture the starting SHA, task inputs, framework version, prompt and skill
     versions, routing and environment metadata. Replay in a disposable checkout. Compare
     correctness, diff, latency and cost across trials. Never overwrite the original run.
   - Managed parallel runs. Schedule independent features on separate branches and worktrees.
     Cap concurrency, coordinate shared resources and queue conflicting tasks. Verify
     cancellation of one run leaves the others intact.

## Storage

Use local SQLite from the first build for run history, events and metrics. Keep approvals in Git.
Start with SQL and full-text search. Benchmark semantic retrieval only if known duplicate findings
are missed. Consider Neo4j if multi-hop dependency and impact queries become a recurring need.
Keep either extension optional.

## Implementing with a cloud agent

Give the agent one approved task at a time, an isolated branch, the approved plan and a time
budget. Use simulated adapters in CI. Require explicit authorization for paid runs or sending
repository data to a remote executor. Return a patch, test results and unresolved risks. Stop at
human approval gates. Never self-approve, merge or push automatically.

In practice: `ralph.sh <feature-dir> 1` with `Stage timeout` set, on a branch per feature.

## Release check

Complete a feature on all three stacks without changing the framework. Demonstrate a cross-tool
run, a stale review, a rejected Red, a replay and two concurrent features. Show that the original
shell workflow still passes.

| Demo | How it is shown | Built by |
| --- | --- | --- |
| Three stacks | `spl continue` until DONE on the Go, Python and TypeScript fixtures, simulated agent in CI and one authorized real run | guided-execution T13, backlog T04 |
| Cross-tool run | `RUN.md` sends `2-test` to one tool and `3-build` to another; the attempts show both | guided-execution T05 |
| Stale review | Review at one SHA, a fix commit, the finding is flagged stale and the jump lands on the moved line | diffs-metrics T10 |
| Rejected Red | The false-Red eval ends `FAILED ... red is not valid`; metrics count it as a rejected Red, not as an expected one | backlog T04, diffs-metrics T16 |
| Replay | Three trials of one attempt in disposable worktrees, compared; the original rows are unchanged | backlog T06, T07 |
| Two concurrent features | Two worktrees run, one is cancelled, the other ends DONE | backlog T10 |
| Shell workflow | `.production-line/check.sh` passes and `ralph.sh` ends DONE on a fixture with no `spl` on `PATH` | every task |

## Before phase 1: prerequisites a person does

The loop cannot build Go here yet: `PROJECT.md` allows no Go command, `Test paths` is `tests/`
and the test report only knows the Bash tests. These steps change gate paths and the rules, so a
person makes them, with an interactive session, not the loop.

1. Amend `CLAUDE.md`:
   - `spl/` is a Go module with its own `go.mod`. The shell framework stays without a build.
   - `spl` may write `APPROVED`, `REJECTED` or `DEFERRED` only when a person presses a key in an
     interactive terminal, and refuses when `PL_TASK` or `PL_STAGE` is set or stdin is not a
     terminal. It commits only that file and never pushes.
   - What depends on one agent lives in `adapters/` and in `spl/internal/agents/`.
2. Extend `.production-line/check.sh` with `go vet ./...` and `go test ./...` in `spl/`, and
   `tests/report.sh` with the results of the Go tests (one line per test, `go test -json`).
3. Refresh `PROJECT.md` with project-discovery: `Test paths: tests/, spl/**/*_test.go`,
   `Allowed commands` adds `go test, go vet, gofmt`, `Sources` adds `spl/go.mod`. Approve it.
   Test helpers and simulated agents of `spl` go in `spl/internal/testrepo` and `spl/cmd/`,
   outside `Test paths`, because stage 3 may not change a test path.
4. Add CI: one workflow that runs `.production-line/check.sh` with the simulated agent only,
   no secrets. Add `.github/workflows/` to `Gate paths`.
5. Approve the plan of phase 1 and commit it.
