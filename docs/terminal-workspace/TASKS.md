# Tasks — terminal-workspace

A task is done when its test was seen failing and then passing,
and the quality gates pass.

<!-- Keep "- [ ] ID — title" on one line: ralph.sh reads it.
     "May change" is for Gate paths of PROJECT.md. Any other gate path stays as it is.
     "Affected files" is what else the task may change, besides its tests, TASKS.md and, if a command or a key
     changes, README.md.
     "Red exceptions" lists test IDs of the test report, each on its own line with "- ". -->

## Implementation

### Workspace and input

- [ ] T01 — Draw the screens inside a workspace

  Requirements: AC-01
  Depends on: none
  Risk: High
  Affected files: `spl/internal/tui/`, `spl/internal/app/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Navigation, main view, context panel and status bar, each in its own box. The screens of phases 1 and 2
    draw into the main box.
  - The status bar has the project, branch, feature, stage, number of blockers and next action. What does not
    fit is cut at its end, and the next action comes first.
  - Below 100 columns the context panel closes, and below 80 the navigation too. A key opens each of them over
    the main view.

  Verification:
  - Fails first: `TestTheWorkspaceFitsTheTerminal`.
  - Golden files of each view at 60x20, 80x24 and 160x50, and no line longer than the terminal at any size
    between 60x20 and 200x60.
  - The tests of the screens from phases 1 and 2 pass, apart from their golden files.

- [ ] T02 — Move between the views without touching running work

  Requirements: AC-02
  Depends on: T01
  Risk: High
  Affected files: `spl/internal/tui/`, `spl/internal/app/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - The ten views have a place in the navigation and a key. A view that a later task fills says what is there
    today.
  - Each view keeps its place, selection and typed text. Going back also restores the focus.
  - A running session goes on, and its state stays in the status bar in every view.

  Verification:
  - Fails first: `TestAnotherViewLeavesTheSessionAlone`.
  - With a simulated session, visit all views in random order: the session was started once, gets no signal,
    and ends as without the visits.
  - For each view, leave and come back: the picture is the same.

- [ ] T03 — Show the features, tasks and learnings

  Requirements: AC-02
  Depends on: T02
  Risk: Low
  Affected files: `spl/internal/tui/`, `spl/internal/app/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Features: every feature with its stage and next action. `enter` makes it the current one.
  - Tasks: every task with its box, risk, route, dependencies, and what still blocks it. `enter` shows its
    text and its attempts.
  - Learnings: every learning with its status, prevention and evidence.

  Verification:
  - Fails first: `TestTheTasksShowWhatBlocksThem`.
  - The values are those of `spl status` and `scripts/artifacts.sh` on the fixtures and on `docs/` of this
    repository.
  - A feature without a plan, one that is not valid, and one with 200 tasks.

- [ ] T04 — Find every action in the help and the command palette

  Requirements: AC-03
  Depends on: T02
  Risk: Medium
  Affected files: `spl/internal/tui/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - All actions are in one list, which the footer, the help and the palette use.
  - The palette finds an action by a part of its name, in any view, and names its key. It does what the key
    does, with the same questions.
  - An action that is not possible now says why.

  Verification:
  - Fails first: `TestEveryActionHasAKeyAndHelp`.
  - The test goes through the list and through the keys that each view handles, and fails if one side has
    more.
  - A key twice in one view fails. A decision from the palette still needs its own key on the preview.

- [ ] T05 — Use the mouse to get around

  Requirements: AC-04
  Depends on: T01, T04
  Risk: High
  Affected files: `spl/internal/tui/`, `docs/terminal-status.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - A click chooses or opens what is under it, the wheel scrolls the box under the pointer, and a divider can
    be dragged. It can also be moved with keys.
  - A click on an older picture than the last one does nothing.
  - A click on a decision opens its preview and never writes it.
  - A key turns the mouse off until `spl` is closed. T06 adds the setting.

  Verification:
  - Fails first: `TestAClickNeverDecides`.
  - Click every cell of every view: a decision opens its preview, and no file and no commit changes.
  - Click after a resize and after a scroll that was not drawn yet. The wheel over each box.
  - A test under a real terminal device: the reports of the mouse end with `spl`, also after a crash.
  - The report of this part in `docs/terminal-status.md`, as under Definition of Done.

### Settings and routing

- [ ] T06 — Read and change the settings safely

  Requirements: AC-05
  Depends on: T05
  Risk: High
  Affected files: `spl/internal/settings/`, `spl/internal/store/`, `spl/internal/project/`,
    `spl/internal/route/`, `spl/internal/app/`, `spl/internal/tui/`, `scripts/artifacts.sh`,
    `templates/RUN.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - `Read`, `Preview` and `Write` of the plan, for the four places. Only the lines of the setting change, and
    comments stay.
  - `RUN.md` and the `Route` of a task are committed alone, with the guards of a decision. `config.toml` is in
    no commit. A change to `PROJECT.md` sets it to PROPOSED.
  - The SHA of each commit that it makes is stored in `settings_commits`, in a new migration.
  - The policy, limits, the estimate for a session without figures, retention and mouse are settings with the
    defaults of the plan. The key of T05 still turns the mouse off for now, and the setting decides how `spl`
    starts.

  Verification:
  - Fails first: `TestWriteChangesOnlyItsLines`.
  - Files with comments, an unusual order and Windows line ends. A file that changed since it was read is
    refused.
  - Refused with `PL_TASK` or `PL_STAGE`, without a terminal, and with other files staged.
  - The SHA of a commit for a route and for a policy is in the database, and no other commit is. If it cannot
    be stored, the commit stays and `spl` says so.
  - `spl` starts without the mouse if the setting says so.
  - `artifacts_test.sh` has a case for an unknown policy.

- [ ] T07 — Show and edit the routes, and lead a person to a wrong one

  Requirements: AC-05, AC-07
  Depends on: T02, T06
  Risk: Medium
  Affected files: `spl/internal/tui/`, `spl/internal/app/`, `spl/internal/workflow/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Settings shows each adapter with its capabilities and if its program is installed, and for each stage and
    open task the route with the rule that wins.
  - A change shows the difference and the adapter's dry run, and one key writes it.
  - `spl settings [--json]` prints the same settings and routes, and changes nothing.
  - Stages 0 and 1 are one setting. If the files have two routes for them, the view shows both lines and what
    to do.
  - A route that is not valid is a blocker of the next action, and `enter` on it opens the line in Settings.
    The route and its rule are on the screen before and during a session. Continue never offers a choice.

  Verification:
  - Fails first: `TestAWrongRouteLeadsToItsSetting`.
  - One case for each problem of a route: no adapter, a program that is not installed, an unknown model or
    effort, two routes for planning, a malformed line.
  - No session was started in any of them.

- [ ] T08 — Offer presets and explain them

  Requirements: AC-06
  Depends on: T07
  Risk: Medium
  Affected files: `spl/internal/settings/`, `spl/internal/agents/`, `spl/internal/tui/`, `adapters/`,
    `docs/terminal-status.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Economy, Balanced, Quality and Cross-provider fill in a route for each stage, with one sentence that says
    why. Custom is what is there.
  - The models come from the words small, medium and large in the capabilities. No other package names a
    model.
  - A preset only uses tools whose program is installed. Without two of them, Cross-provider says so and
    changes nothing.

  Verification:
  - Fails first: `TestPresetsUseOnlyWhatTheAdaptersSupport`.
  - Each preset with both adapters, with one, and with one that names no sizes: every route passes the dry
    run.
  - `adapters_test.sh` has the new capabilities.
  - The report of this part in `docs/terminal-status.md`, as under Definition of Done.

### Sessions and recovery

- [ ] T09 — Give each session an identity and link the one that replaces it

  Requirements: AC-08
  Depends on: none
  Risk: Medium
  Affected files: `spl/internal/store/`, `spl/internal/session/`, `spl/internal/loop/`, `spl/internal/app/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - The table `sessions` of the plan, in a new migration. Each session has the ID of its tool if the tool
    gives one, its cause, and the one that it replaces.
  - A turn of a conversation belongs to the session that it goes on with. A retry is a session of its own.
  - Each session has its piece of work, tokens and cost, also in stages without a task. The tokens and cost of
    an attempt are the sum of its sessions. The column for the estimate of T17 is there and stays 0.

  Verification:
  - Fails first: `TestASessionNamesTheOneItReplaces`.
  - The migration of a database of phases 1 and 2 changes no other row.
  - Two attempts at one step, a retry, a conversation with three turns, stage 4 twice, and a tool without an
    ID.

- [ ] T10 — Save changes that are not in Git

  Requirements: AC-10
  Depends on: none
  Risk: High
  Affected files: `spl/internal/checkpoint/`, `spl/internal/redact/`, `spl/internal/gitx/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Snapshots as in the plan, with the staged, unstaged and new files apart, mode 0700, and no change in Git
    or in the worktree.
  - Ignored files are not in it. Files that were there before the session are only listed. A file with a
    recognized secret is left out and named, and then the snapshot is not complete.
  - `PutBack` restores the index and the worktree, and refuses if one of the files changed since.

  Verification:
  - Fails first: `TestASnapshotPutsBackTheSameState`.
  - Random states with staged, unstaged, new, deleted, renamed and executable files, links, and names with
    line breaks: `git status` and all bytes are the same after it was put back.
  - `ralph.sh` runs beside it and finds nothing changed. A made-up secret is in no file of the snapshot.
  - A damaged file in a snapshot is noticed.

- [ ] T11 — Save checkpoints that survive a crash

  Requirements: AC-09, AC-10
  Depends on: T06, T09, T10
  Risk: High
  Affected files: `spl/internal/checkpoint/`, `spl/internal/session/`, `spl/internal/store/`,
    `spl/internal/settings/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - A checkpoint at the start and end of a stage, after an accepted session or a valid Red, every five
    minutes, and when a session is interrupted. The interval does not wait for the agent.
  - It is written as in the plan. `Last` gives the last one that is valid.
  - Checkpoints of finished work are deleted after the days in the settings. The last three of open work stay,
    and the total of the plan holds. The last valid one of open work is never deleted.
  - A snapshot that is marked as set aside is not one of the three, and is never deleted to make room.

  Verification:
  - Fails first: `TestTheLastCheckpointSurvivesAKill`.
  - Kill `spl` at each step of the writing: the one before is read, and what is left is cleaned up later.
  - A session of ten checkpoints with 150 MB each keeps three, and one more piece of work does not pass the
    total. Without a change in between there is no new snapshot.
  - One that is set aside is still there after ten more checkpoints and with the total reached. It goes after
    its days, and when a person deletes it.
  - A full disk, and a file that changes while it is read. The session ends as without checkpoints.

- [ ] T12 — Compare the project with the checkpoint before going on

  Requirements: AC-11
  Depends on: T11
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/gitx/`, `spl/internal/workflow/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - `Compare` names each difference: branch, HEAD, commits without the trailer of the task, index, files,
    artifacts, protected files, the state of Ralph, and a lock or process that is still there.
  - With a difference nothing is written and nothing is started. Commits with the trailer of the task are left
    to `ralph.sh`, and a recorded settings commit of `spl` or a revert of the interrupted session is no
    difference, as in the plan.

  Verification:
  - Fails first: `TestADifferenceStopsTheRecovery`.
  - One case for each difference, and two at once. All files, the index and HEAD are the same afterwards.
  - A route that is corrected in Settings after the checkpoint: the recovery goes on. The same change
    committed by hand pauses.
  - After a revert of all commits of an interrupted stage 2, the recovery goes on. It pauses if the revert
    takes back only one of two, also changes another file, or names a commit of somebody else.
  - A rebase, a commit of a person on top, and a feature that was changed on another branch.

- [ ] T13 — Put half-written code aside and start the step again

  Requirements: AC-11, AC-12
  Depends on: T12
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/session/`, `spl/internal/loop/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - For stages 2, 3 and 6, on a key of the person: after a complete snapshot, exactly its paths go back to
    HEAD, and `ralph.sh` starts the step again.
  - If a stage 2 that was interrupted has committed a test, it pauses, with a key for complete tests, and one
    that puts half-written files aside and then shows the commands to revert the commits.
  - The snapshot is marked as set aside before the first file goes out of the worktree, and a new checkpoint
    follows the last one.
  - Nothing is taken out if the snapshot is not complete, there is no room for it, a file changed since, or a
    process of the session is still there. Then it pauses and names the reason.
  - The files of `ralph.sh` in the Git directory are not touched.

  Verification:
  - Fails first: `TestHalfWrittenCodeIsSetAside`.
  - With the real `ralph.sh`: stage 3 ends in the middle of an edit, the second run goes on with stage 3 alone
    and ends DONE. The same for stages 2 and 6.
  - Stage 2 commits one of two tests and ends: stage 3 does not start before the key. With a half-written
    third test, the files go aside, the commits are reverted, and stage 2 starts.
  - What was set aside can be put back after the step was started again and had twelve more checkpoints, with
    the edits of the person in it.
  - A person edits a file between the end and the key: nothing changes. Kill `spl` in the middle: the snapshot
    brings everything back.
  - New files that were there before the session stay.

- [ ] T14 — Show the sessions, and recover by hand

  Requirements: AC-10, AC-11
  Depends on: T02, T13
  Risk: Medium
  Affected files: `spl/internal/tui/`, `spl/internal/app/`, `spl/internal/recovery/`, `spl/cmd/spl/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Sessions shows each session with its route, cause, what it replaced, and its checkpoints. A checkpoint can
    be opened as a diff, put back, or deleted after a question.
  - One key makes a separate checkout beside the project, with a new branch, and puts the snapshot back there.
  - `spl sessions [--json]` and `spl sessions delete <id>`.

  Verification:
  - Fails first: `TestASeparateCheckoutLeavesTheOriginalAlone`.
  - The original worktree, index and branch are the same afterwards. A name that is taken gets a number.
  - After a delete, the files are gone and the row says that there was one.

- [ ] T15 — Go on with an interrupted session outside the loop

  Requirements: AC-13
  Depends on: T12
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/session/`, `spl/internal/agents/`,
    `spl/internal/redact/`, `scripts/session-text.sh`, `production-line.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - A session of stages 0, 1, 4, 5, 7, 8 and 9 goes on by its ID with the same tool. If the tool cannot do
    that or refuses, a new session gets the handoff.
  - The handoff of the plan, redacted, at most as long as asked for. What does not fit is left out from the
    diff first, and it says so. `production-line.md` says how a session reads one.
  - Tokens and cost of a resumed session are what this part added. If that cannot be told, they are unknown.
  - `ralph.sh` never gets a handoff.

  Verification:
  - Fails first: `TestAHandoffHasNoSecretAndNoTranscript`.
  - Stop stage 4 in the middle, once with a tool that can resume and once with one that cannot: one
    `REVIEW.md` and two linked sessions.
  - Golden handoffs. Made-up secrets of each kind in the diff, the request and the output of the agent.
  - A session that is resumed twice counts its tokens once.

- [ ] T16 — Ask before another tool gets the project

  Requirements: AC-15
  Depends on: T07, T09
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/store/`, `spl/internal/app/`, `spl/internal/tui/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Settings shows for each tool of a chain what it would get, and one key allows it for this project. Another
    key takes it back.
  - Without a permission a tool cannot take over. `RUN.md`, `config.toml` and a session cannot give one.

  Verification:
  - Fails first: `TestOnlyAKeyAllowsATool`.
  - Refused with `PL_TASK` or `PL_STAGE`, and without a terminal. A clone of the project has no permission.
  - Taken back while a retry waits: no switch.

- [ ] T17 — Hold a task to its limits

  Requirements: AC-16
  Depends on: T06, T09
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/session/`, `spl/internal/loop/`,
    `spl/internal/store/`, `spl/internal/metrics/`, `spl/internal/agents/`, `spl/internal/tui/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Tokens, dollars, retries and switches are counted over all sessions of a piece of work, as the plan
    defines it, also after `spl` was started again.
  - A tool without a cost counts for the tokens. If no limit is set for them, the answer is that there is
    none.
  - A turn that ends without figures counts for the limit with the estimate of the settings, or with a higher
    figure that it had shown before. A tool that never started counts nothing.
  - The estimate is stored apart from what was reported. Known figures, estimates and what is left are three
    numbers on the screen, and Settings says how many sessions without figures fit in the limit.
  - The screen says that one session can go over a limit.

  Verification:
  - Fails first: `TestAnUnknownUseIsNotZero`.
  - A table with known, partial and unknown figures for each limit. A session at exactly the limit.
  - A failed session of the simulated tool that reports no tokens: 5,000,000 are reserved, its own tokens stay
    unknown, and the next session starts only if the limit has room. The same for one that was killed with
    `spl`, for a conversation in which one of three turns has no figures, and for another value in the
    settings.
  - A session that showed more than the estimate, and a tool that never started.
  - Two sessions of which the second is not started, for a task, for planning, and for stage 4. A second
    review starts at zero.

- [ ] T18 — Follow the recovery policy

  Requirements: AC-14, AC-15, AC-16
  Depends on: T13, T15, T16, T17
  Risk: High
  Affected files: `spl/internal/recovery/`, `spl/internal/session/`, `spl/internal/loop/`,
    `spl/internal/route/`, `spl/internal/tui/`, `adapters/route.sh`, `docs/terminal-status.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - `Decide` as in the table of the plan, and the three policies. The stricter one of the project and the
    person counts.
  - A retry waits as in the plan, can be cancelled, and holds no lock. A switch takes the next candidate for
    this task and stage only.
  - Each switch and its reason is on the screen, in the events and in the database.
  - Nothing but the ways to end in the table leads to a switch.

  Verification:
  - Fails first: `TestAThirdToolFinishesTheTask`.
  - With no retries allowed: a quota in stage 3 with half-written code, then an outage, and the third
    simulated tool finishes: one task, three linked sessions of stage 3, two switches, and the Red evidence
    from before.
  - The same with three retries: each one is a linked session, and there are still two switches.
  - The same with sessions that fail and report no tokens: Automatic still switches, and pauses when the
    estimates have used up the limit. Without a limit for tokens it pauses at once. The screen gives the
    reason each time.
  - A quota in stage 2 after a committed test pauses also with Automatic.
  - A table with every way to end, policy, permission and limit. No switch after failed tests, a rejected Red,
    a protected file, a cancel or an unknown failure.
  - With Ask, nothing happens until the key. With Pause, the state is the same as after phase 2.
  - The report of this part in `docs/terminal-status.md`, as under Definition of Done.

### Planning

- [ ] T19 — Plan a feature in the workspace

  Requirements: AC-17
  Depends on: T02
  Risk: Medium
  Affected files: `spl/internal/tui/`, `spl/internal/app/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Planning creates a feature, takes a request of several lines, and shows the conversation with the
    questions of the agent. A pasted text stays one message.
  - A draft that was not sent is still there after another view, and after `spl` was closed.
  - An adapter that needs its own screen is named before the session starts.

  Verification:
  - Fails first: `TestAFeatureIsPlannedWithoutLeaving`.
  - From an empty project directory to a proposed plan on each fixture, with a request of 30 lines and two
    questions.
  - Text with control characters from the agent does not change the screen.

- [ ] T20 — Compare the versions of a plan and decide

  Requirements: AC-17
  Depends on: T19
  Risk: Medium
  Affected files: `spl/internal/tui/`, `spl/internal/app/`, `spl/internal/diffs/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - `PLAN.md` and `TASKS.md` are shown together, each task beside its criteria. After feedback the difference
    to the last version is shown first.
  - Approve, Request changes and Reject are keys on a preview that names both files and the commit. The
    feedback is the next turn.
  - The request and all versions with their feedback can be opened.

  Verification:
  - Fails first: `TestOnlyTheApprovedVersionRuns`.
  - Send a plan back, compare, reject the second, approve the third: the loop refuses to start after each but
    the last.
  - The plan changes on disk while the preview is open: the key is refused.

- [ ] T21 — Go on with planning that ended early

  Requirements: AC-13, AC-17
  Depends on: T15, T19
  Risk: Medium
  Affected files: `spl/internal/workflow/`, `spl/internal/app/`, `spl/internal/tui/`, `docs/terminal-status.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - If a session ends before both files are there, the view says what is approved, what is written and what is
    missing.
  - Continue starts from there: requirements that are approved are not asked again, and a pending question is
    shown again.

  Verification:
  - Fails first: `TestPlanningGoesOnFromTheLastApproval`.
  - End the session before the requirements, after their approval, and after `PLAN.md` alone. Close `spl` in
    each case.
  - A conversation in which the agent says that the person approved: the approval is still missing.
  - The report of this part in `docs/terminal-status.md`, as under Definition of Done.

### Execution, review and learning

- [ ] T22 — Watch a task while it runs

  Requirements: AC-07, AC-18
  Depends on: T02, T07, T12
  Risk: Medium
  Affected files: `spl/internal/tui/`, `spl/internal/app/`, `spl/internal/session/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - Continue runs from any view. The main view follows the log, the changed files, the diff, the checks and
    the Red evidence. The panel has the route, duration, tokens and cost.
  - What is unknown until the end says so. The log is redacted.
  - Opening or closing a view, or a second Continue, never starts a second session.

  Verification:
  - Fails first: `TestTheLiveViewStartsNothing`.
  - A simulated session that edits files for a while: the diff on the screen follows within two seconds.
  - Continue twice at once starts one session. A log of 100 MB and a worktree with 8,000 changed files keep
    the keys fast.

- [ ] T23 — Review, fix, verify and learn in the workspace

  Requirements: AC-19
  Depends on: T20, T22
  Risk: High
  Affected files: `spl/internal/tui/`, `spl/internal/app/`, `spl/internal/workflow/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - A finding, a fix task and a learning are each decided beside the diff or evidence that they are about.
  - Continue goes through fix planning, fixes, verification, Learn and Apply learnings, and stops at each
    decision.
  - A learning that a session marked ENFORCED shows its mechanism, commit and verification. If the commit does
    not exist or one of them is missing, it is a blocker.

  Verification:
  - Fails first: `TestAFeatureGoesFromOnboardingToLearning`.
  - On each of the three fixtures with simulated agents: no prompt is copied, no file is edited by hand, and
    no agent is chosen on the way.
  - Every decision is a commit of its own with only its files, and nothing was pushed or merged.

- [ ] T24 — Count switches, recoveries and one task once

  Requirements: AC-20
  Depends on: T18
  Risk: Medium
  Affected files: `spl/internal/metrics/`, `spl/internal/app/`, `spl/internal/tui/`, `spl/internal/store/`
  May change: none
  Red exceptions: none

  Expected behavior:
  - The metrics and exports have the switches with their causes, how long a recovery took, how many ended
    well, and the cost of all sessions of a task.
  - A task is finished only if the loop accepted it, by the events of phase 2. That also settles R-008.
  - The asked and the reported route are both in the exports.

  Verification:
  - Fails first: `TestOneTaskOverThreeSessionsCountsOnce`.
  - The run of T18: one task, not a first pass, two switches, and a total that is partial if one cost is
    unknown.
  - A session with an estimate is unknown in the metrics and exports, neither 0 nor 5,000,000.
  - The histories of R-008. Exports of phase 1 keep the names of their fields.

- [ ] T25 — Explain the workspace in the README

  Requirements: AC-21
  Depends on: T08, T14, T21, T23, T24
  Risk: Low
  Affected files: `README.md`, `spl/cmd/spl/`, `docs/terminal-status.md`
  May change: none
  Red exceptions: none

  Expected behavior:
  - The supported tools and what each one can do, the limits, all settings with their defaults, each way in
    which a session can end with what to do, and one feature from start to end.
  - It says that no real agent was tried, unless a person allowed it by then.

  Verification:
  - Fails first: `TestTheReadmeHasEverySetting`.
  - The test compares the README with the settings, views, policies, causes and commands of the code.
  - The walkthrough is run as written, on the Go fixture with the simulated agent.
  - The report of this part in `docs/terminal-status.md`, as under Definition of Done.
