# How to use it

This guide is for you, not for the agent. It takes one small feature through the whole line.
Everything here happens in *your* project. The reference is in the [README](../README.md).

## The idea in one minute

An agent writes good code more often if it does one small thing at a time, if somebody else
checks it, and if nothing depends on its memory. So the work is cut into stages. Each stage is a
new session that reads files, does one job and leaves a file or a commit.

You have three jobs: **approve, decide, merge.** The agent never does those.

## Once for each project

1. Start your agent in your project:

   ```sh
   cd ~/Projects/my-app
   claude --add-dir ~/software-production-line
   ```

2. Say:

   > Follow ~/software-production-line/skills/project-discovery/SKILL.md for this project.

3. Open `.production-line/PROJECT.md` and read these four lines carefully:

   | Line | Ask yourself |
   | --- | --- |
   | `Check` | Does this command run *all* my checks? |
   | `Allowed commands` | May a session run these without asking me? |
   | `Test paths` | Are all my tests in here, and nothing else? |
   | `Gate paths` | Is every file that defines my checks in here? |

   Then read Assumptions, and correct what is wrong.

4. Change `- Status: PROPOSED` to `- Status: APPROVED` and commit.

## For each feature

### 1. Say what you want

```sh
git switch -c feature/bookmarks
claude --add-dir ~/software-production-line
```

> Read production-line.md in ~/software-production-line, then follow prompts/0-requirements.md
> there. The feature request: readers can save bookmarks.

Answer the questions. If the requirements are right, go on **in the same session**:

> Approved. Now follow prompts/1-plan.md. FEATURE_DIR is .production-line/features/bookmarks.

### 2. Approve the plan

This is where your time is worth most: a wrong plan gives you correct code for the wrong thing.
In `PLAN.md`, read the acceptance criteria and the design. In `TASKS.md`, look at `May change`:
it lets a task change your quality gates.

For a second opinion before you approve, in a new session:

> Follow ~/software-production-line/skills/architecture-review/SKILL.md for the plan in
> .production-line/features/bookmarks/PLAN.md.

Then set `Status` to `APPROVED` in `PLAN.md` and commit.

### 3. Let it work

```sh
~/software-production-line/scripts/ralph.sh .production-line/features/bookmarks 1
```

Start with one task and read its commits: one with failing tests, one that makes them pass. If
you like what you see, run it again with a higher number. The last line says how it ended:

- `DONE`: all tasks are finished.
- `LIMIT`: it did as many as you allowed. Start it again to go on.
- `FAILED`: it says at which task and why. See [below](#if-it-stops).

### 4. Review

In a **new** session, because an agent does not find its own mistakes easily:

> Read production-line.md in ~/software-production-line, then follow prompts/4-review.md there,
> in direct-write mode. FEATURE_DIR is .production-line/features/bookmarks.

Open `REVIEW.md` and change every `Decision: PENDING`:

| Decision | Meaning |
| --- | --- |
| `APPROVED` | It is a real problem. Fix it, or learn from it if it says `Leads to: learning` |
| `REJECTED` | It is not a problem |
| `DEFERRED` | It is one, but not now |

Commit the file. If no approved finding needs a fix, skip step 5: you can go on if the review says
`APPROVE`.

### 5. Fix and verify

New session, `prompts/5-fix-planning.md`. It adds fix tasks to `TASKS.md`. Read them and commit:
that is your approval. Then start the loop again, as in step 3.

New session, `prompts/7-verification.md`. It writes `VERIFICATION.md`. Commit it, then look at the
result of each finding:

- `RESOLVED`: nothing to do.
- `UNRESOLVED` or `PARTIALLY_RESOLVED`: go back to stage 5, which plans a new fix.
- `BLOCKED`: something was missing to verify it. Provide it and repeat stage 7.

### 6. Learn

New session, `prompts/8-learn.md`. It proposes how to stop the same mistake from coming back. In
`LEARNINGS.md`, approve the good ideas, reject the others and commit. Then
`prompts/9-apply-learnings.md` builds the approved ones: `LEARNING_IDS is L-001, L-002`.

Do not skip this. It is why the next feature is easier.

### 7. Merge

Do it after step 6, so that the rules arrive together with the feature. If you merged earlier, make a
new branch before stage 9, because it commits.

## If it stops

It stops on purpose, and your files stay as they are.

| It says | Do this |
| --- | --- |
| `PROJECT.md is not APPROVED`, `PLAN.md is not APPROVED` | Read the file, set the status, commit |
| `changed since PROJECT.md was written` | Ask for a refresh with project-discovery, then approve it |
| `uncommitted changes` | Look at them with `git status`. Commit them or put them away with `git stash` |
| `is the base branch` | `git switch -c feature/<name>` |
| `the checks fail`, before the first session | Your project is broken without the agent, or an interrupted session left new files. Look at `git status` and repair it |
| `the checks fail`, after a stage | Read the last commit. Correct it yourself, tick the box and commit, or [repeat the task](#repeat-a-task) |
| `the checks pass without the implementation` | The new tests prove nothing. Look at them, then [repeat the task](#repeat-a-task) |
| `changed protected files` | A session changed your gates. If that is right, add `May change` to the task yourself and commit. If not, repeat the task |
| `changed tests` | The build changed a test instead of the code. If the reason is not good, repeat the task. If it is, [accept it](#accept-a-session) |
| `no commit changes a test` | Is the folder of the new tests under `Test paths`? If not, add it. If yes, repeat the task |
| `another loop or its session is still running` | Wait for it, or end it |
| `is not committed` | Commit the file that it names |
| `new files that are not committed` | Commit them or delete them. To keep one as it is, [accept it](#accept-a-session) |
| `the Git configuration or a hook changed` | Look at `git config --list --show-origin` and at your hooks. Undo the change. If it was yours, [accept it](#accept-a-session) |
| `changes hidden from Git` | Show them again with `git update-index --no-assume-unchanged --no-skip-worktree <file>` |
| `took longer than` | Raise `Stage timeout` or `Check timeout` in `PROJECT.md` |

Read the warnings too, above all about deleted tests and about files that are not committed.

Then start the loop again. It goes on where it stopped. **A commit of yours on top of the agent's
means that you have seen its work**, so read it first. Without one, the loop stops again for the
same reason until the problem is gone.

### Accept a session

If you looked at what it did and it is right as it is:

```sh
git commit --allow-empty -m "accept the changed test"
```

If the loop was killed, or the computer stopped, start the loop once before you do this. It has to
look at the session first.

### Repeat a task

Revert all commits of the task, its tests too, the newest first. The loop needs passing checks
before it starts a task:

```sh
git log --oneline            # find the commits of the task
git revert <build> <test>
```

Its box must be `- [ ]` again.

## Small jobs

Not everything needs ten stages. The skills also work alone, for example:

> Follow ~/software-production-line/skills/systematic-debugging/SKILL.md. The upload fails for
> files over 2 GB.

> Follow ~/software-production-line/skills/code-review/SKILL.md for this branch against main.

## What it costs

A task takes two sessions. The loop runs your checks twice for it, and the sessions run them about
three times more. Sessions count towards the limits of
your plan. Use `1` as the number of tasks until you trust it in a project.

- What the loop does not protect you from: without the state file, a rejected fix is accepted if there is a commit on top.
- Migration: a task that already has its test commit from before Test report existed must start again, so revert or remove its commits.
