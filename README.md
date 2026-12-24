# Software Production Line

Prompts, templates and scripts that take a feature from an idea to verified code with
Claude Code. Each stage is one prompt, and leaves a file or a commit for the next one.
You decide in between; the agent only recommends.

The rules for the agent are in [production-line.md](production-line.md).
The scripts are adapted to go-museion. To use them elsewhere, see
[Another project](#another-project).

## Quick start

Start Claude Code at the root of the project you work on, not in this folder. `--add-dir`
lets it read this folder without asking.

```sh
git switch -c feature/bookmarks
claude --add-dir ~/Projects/software-production-line
```

Then name the stage and fill in what it needs:

> Read production-line.md in ~/Projects/software-production-line, then follow
> prompts/0-requirements.md there. The feature request: readers can save bookmarks.

Answer its questions. Then approve the requirements **in the same session**, because until
stage 1 writes them into `PLAN.md` they exist only in that chat:

> Approved. Now follow prompts/1-plan.md. FEATURE_DIR is docs/bookmarks.

From stage 2 on, use a new session for each stage:

> Read production-line.md in ~/Projects/software-production-line, then follow
> prompts/2-test.md there. FEATURE_DIR is docs/bookmarks, TASK_ID is T01.

## Stages

| Stage | Needs | Leaves | Then you |
| --- | --- | --- | --- |
| [0 Requirements](prompts/0-requirements.md) | The feature request | An answer in the chat | Approve the requirements |
| [1 Plan](prompts/1-plan.md) | `FEATURE_DIR` | `PLAN.md`, `TASKS.md` | Approve the plan |
| [2 Test](prompts/2-test.md) | `FEATURE_DIR`, `TASK_ID` | A commit with failing tests | |
| [3 Build](prompts/3-build.md) | `FEATURE_DIR`, `TASK_ID` | A commit that makes them pass | |
| [4 Review](prompts/4-review.md) | `FEATURE_DIR` | `REVIEW.md` | Set the `Decision` of each finding |
| [5 Fix planning](prompts/5-fix-planning.md) | `FEATURE_DIR` | Fix tasks in `TASKS.md` | Approve the tasks by committing them |
| [6 Fix execution](prompts/6-fix-execution.md) | `FEATURE_DIR`, `TASK_ID` | A commit with a failing test, one with the fix | |
| [7 Verification](prompts/7-verification.md) | `FEATURE_DIR` | `VERIFICATION.md` | Merge, or go back to stage 5 |
| [8 Learn](prompts/8-learn.md) | `FEATURE_DIR` | Proposals in `docs/LEARNINGS.md` | Set the `Status` of each one |
| [9 Apply learnings](prompts/9-apply-learnings.md) | `LEARNING_IDS` | Lint rules, scripts or tests | |

- Stages 2 and 3 run once for each task, and stage 6 once for each fix task.
- Stage 4 answers with the report. Add "in direct-write mode" and it writes `REVIEW.md`.
- Findings start as `PENDING`, and stage 5 plans only those that you change to `APPROVED`.
  The other answers are `REJECTED` and `DEFERRED`. Learnings work the same way, from
  `PROPOSED`.
- To repeat a task, change its box in `TASKS.md` back to `- [ ]`.

```mermaid
flowchart TD
    R[Requirements] --> A[Plan]
    A --> P{Human Approval}
    P --> B[Test]
    B --> C[Build]
    C --> D[Check]
    D --> E[Review]
    E --> F[Human Triage]
    F --> X[Fix Planning]
    X --> Y{Human Approval}
    Y --> G[Fix Execution]
    G --> H[Verification]
    H --> I{Approved?}
    I -->|No| X
    I -->|Yes| J[Learn]
    J --> K[Learning Proposals]
    K --> L{Human Approval}
    L -->|Approved| M[Apply Learnings]
    L -->|Deferred| N[LEARNINGS.md]
    M --> O[Validate Prevention]
    O --> N
    N --> R
    M -.-> B
    M -.-> D
    M -.-> E
```

`templates/` has the structure of each file that a stage writes. `examples/` has short
samples, for an imaginary bank. Where the two differ, the template is right.

## Scripts

Run both from the project you work on.

`scripts/check.sh` runs the quality gates, `make lint` and `make cover-check`. It fails if
golangci-lint is not installed, where `make lint` alone would skip it.

`scripts/ralph.sh <feature-dir> [max-tasks]` does the open tasks of `TASKS.md` without you,
at most 10 unless you say otherwise:

```sh
~/Projects/software-production-line/scripts/ralph.sh docs/bookmarks 3
```

- `T01` tasks go through stages 2 and 3, `FIX-001` tasks through stage 6. Each stage is a
  new `claude -p` session, so three tasks can take six sessions.
- It finds a task by its line: `- [ ] T01 — title` or `- [ ] FIX-001 — title`.
- It needs a branch other than `master` and no uncommitted changes to tracked files.
- It stops at the first task that is not committed, ticked and passing `check.sh`. It never
  pushes.
- **The sessions edit files and run `go`, `make` and `git commit` without asking.** Approve
  the plan first, and read the commits afterwards.

## Another project

These parts are only right for go-museion:

| File | What to change |
| --- | --- |
| `scripts/check.sh` | The commands of the quality gates |
| `scripts/ralph.sh` | The `master` branch, and the commands that the sessions may run |
