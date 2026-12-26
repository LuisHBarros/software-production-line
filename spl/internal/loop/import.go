package loop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Imported is what an import found and added.
type Imported struct {
	Branch   string          // empty if HEAD is on none
	Base     string          // the base branch, whose commits do not count
	Commits  int             // those with a trailer of the feature, also if the database had their sessions
	Attempts []store.Attempt // those that were added, the oldest first
}

// Import adds the attempts that the commits of a branch show and the database does not have. The feature is its
// directory, relative to the root of the worktree.
//
// Git shows only what a session committed. Two sessions for the same stage without a commit of somebody else in
// between look like one. What Git does not say is nil, also the end of a session, because nobody knows its start.
func Import(ctx context.Context, root, feature string) (*Imported, error) {
	found, err := project.Find(root)
	if err != nil {
		return nil, err
	}
	base, err := found.Setting("Base branch")
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	const tries = 10
	for range tries {
		var imported *Imported
		if imported, err = importInto(ctx, db, root, base, feature); !errors.Is(err, store.ErrChanged) {
			return imported, err
		}
	}
	return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
}

func importInto(ctx context.Context, db *store.Store, root, base, feature string) (*Imported, error) {
	i := &importer{repository: gitx.Repository{Root: root}, base: base, feature: feature, tasks: map[string]map[string]artifacts.Task{}}
	last, err := i.readDatabase(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
	}
	branch, head, err := i.repository.Head()
	if err != nil {
		return nil, err
	}
	if err := i.readGit(head); err != nil {
		return nil, err
	}
	if err := i.readLoop(); err != nil {
		return nil, err
	}
	imported := &Imported{Branch: branch, Base: base, Commits: len(i.ours)}
	i.findKnown()
	sessions := i.sessions()
	if len(sessions) == 0 {
		return imported, nil
	}
	if err := i.readTasks(); err != nil {
		return nil, err
	}
	now, secrets := time.Now(), redact.New(os.Environ())
	for _, one := range sessions {
		imported.Attempts = append(imported.Attempts, i.attempt(one, now, secrets))
	}
	run := store.Run{Kind: store.Import, Feature: feature, Branch: branch, Worktree: root,
		StartSHA: imported.Attempts[0].BeforeSHA, EndSHA: &head, StartedAt: now, EndedAt: &now}
	if err := db.AddImport(ctx, &run, imported.Attempts, last); err != nil {
		return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
	}
	return imported, nil
}

// importer finds the sessions in the commits.
type importer struct {
	repository gitx.Repository
	base       string
	feature    string
	recorded   []*recorded // what the database has about the feature
	refused    stage       // the session that the loop has not accepted, or empty

	*history
	line  []*commit         // those that HEAD has, each one after its parents
	ours  []*commit         // those of them that a session of the feature made
	place map[*commit]int   // in the line
	known map[*commit]bool  // those whose session the database has
	texts map[string]string // TASKS.md, by the commit
	tasks map[string]map[string]artifacts.Task
}

// stage is a stage of a task.
type stage struct{ task, name string }

// stageOf says which stage makes such a commit, as check_last_task in scripts/loop/recovery.sh.
func (c *commit) stageOf() stage {
	switch {
	case strings.HasPrefix(c.Task, "FIX-"):
		return stage{c.Task, workflow.FixExecution}
	case c.Step == "test":
		return stage{c.Task, workflow.Test}
	}
	return stage{c.Task, workflow.Build}
}

// recorded is an attempt that the database has.
type recorded struct {
	store.Attempt
	stage
	imported bool
	gone     bool           // HEAD does not have what it left, for example after a rebase
	made     map[int64]bool // when somebody made its commits, as far as Git still has them, in seconds
}

// readDatabase returns the ID of the last attempt.
func (i *importer) readDatabase(ctx context.Context, db *store.Store) (last int64, err error) {
	attempts, err := db.AllAttempts(ctx)
	if err != nil {
		return 0, err
	}
	runs, err := db.Runs(ctx) // after the attempts, because a loop can add a run and its first attempt in the meantime
	if err != nil {
		return 0, err
	}
	kinds := map[int64]store.RunKind{}
	for _, run := range runs {
		if run.Feature == i.feature {
			kinds[run.ID] = run.Kind
		}
	}
	for _, one := range attempts {
		last = one.ID
		if kind := kinds[one.RunID]; kind != "" && one.Task != nil {
			i.recorded = append(i.recorded, &recorded{Attempt: one, stage: stage{*one.Task, one.Stage},
				imported: kind == store.Import, made: map[int64]bool{}})
		}
	}
	return last, nil
}

// readGit reads the commits of the branch, and those that the attempts name.
func (i *importer) readGit(head string) error {
	named := []string{head}
	for _, one := range i.recorded {
		named = append(named, one.BeforeSHA)
		if one.AfterSHA != nil {
			named = append(named, *one.AfterSHA)
		}
	}
	past, err := i.repository.Past(i.base, named)
	if err != nil {
		return err
	}
	i.history = newHistory(earlier{}, past)
	others := slices.DeleteFunc(named, func(sha string) bool { return sha == "" || i.commits[sha] != nil })
	if i.missing, err = i.repository.Missing(others); err != nil { // the rest is in the base branch
		return err
	}
	i.walk("", head, func(one *commit) { one.inHead = true })
	i.place, i.known = map[*commit]int{}, map[*commit]bool{}
	for _, one := range slices.Backward(i.order) {
		if one.inHead {
			i.place[one] = len(i.line)
			i.line = append(i.line, one)
			if i.isOurs(one) {
				i.ours = append(i.ours, one)
			}
		}
	}
	return nil
}

// isOurs compares only the last part of the directory, because a trailer has no more.
func (i *importer) isOurs(one *commit) bool { return one.Feature == filepath.Base(i.feature) }

// readLoop reads what the loop knows. It comes after the commits: if no loop runs now, none of them is from a session
// that can commit more, which would look like another session in the next import.
func (i *importer) readLoop() error {
	state, err := gitx.Read(i.repository.Root, i.base, i.feature)
	if err != nil {
		return err
	}
	if state.Locked {
		return errors.New("a loop or its session is still running in this worktree: import after it has ended")
	}
	if state.Session == "" {
		return nil
	}
	session, err := gitx.Recorded(state.Session)
	i.refused = stage{session["task"], session["stage"]}
	return err
}

// findKnown marks the commits whose sessions the database has.
func (i *importer) findKnown() {
	for _, one := range i.recorded {
		left := one.BeforeSHA
		if one.AfterSHA != nil {
			left = *one.AfterSHA
			i.walk(one.BeforeSHA, left, func(made *commit) {
				if i.isOurs(made) && made.stageOf() == one.stage {
					i.known[made], one.made[made.Authored.Unix()] = true, true
				}
			})
		}
		one.gone = i.missing[left] || i.commits[left] != nil && !i.commits[left].inHead
	}
	for _, one := range i.recorded {
		if one.AfterSHA == nil {
			i.follow(one.stage, one.BeforeSHA, one.lastMoment())
		}
	}
	for _, one := range i.ours {
		if i.known[one] {
			continue
		}
		if from := i.rewritten(one); from != nil {
			i.known[one] = true
			if from.imported && len(from.made) == 0 {
				i.follow(from.stage, one.SHA, nil) // only the time of the first commit is known
			}
		}
	}
}

// follow marks the commits of a stage that come one after the other after this one, up to a moment.
func (i *importer) follow(of stage, sha string, until *time.Time) {
	for _, one := range i.ours {
		if !i.known[one] && one.stageOf() == of && len(one.Parents) == 1 && one.Parents[0] == sha &&
			(until == nil || !one.Authored.After(*until)) {
			i.known[one], sha = true, one.SHA
		}
	}
}

// lastMoment is when a session without a last commit can have committed for the last time. It is nil if nobody saw its
// end, because it can have gone on alone.
func (r *recorded) lastMoment() *time.Time {
	if r.Reason != nil && *r.Reason == noResult {
		return nil
	}
	return r.EndedAt
}

// rewritten is the attempt of a commit that was written again, for example by a rebase, or nil. The time when somebody
// made it stays. A commit that was squashed into others has the time of the first of them, which can be of an earlier
// attempt.
func (i *importer) rewritten(one *commit) *recorded {
	for _, attempt := range i.recorded {
		if attempt.gone && attempt.stage == one.stageOf() && slices.ContainsFunc(i.recorded, func(first *recorded) bool {
			return first.gone && !first.StartedAt.After(attempt.StartedAt) && first.madeAt(one.Authored, first == attempt)
		}) {
			return attempt
		}
	}
	return nil
}

// madeAt says if the session made a commit at this time. For a session whose end nobody knows, that is true for every
// later time if open is.
func (r *recorded) madeAt(at time.Time, open bool) bool {
	start := r.StartedAt.Truncate(time.Second) // Git has whole seconds
	switch {
	case r.made[at.Unix()]:
		return true
	case r.imported:
		return at.Equal(start)
	case r.EndedAt == nil:
		return open && !at.Before(start)
	}
	return !at.Before(start) && !at.After(*r.EndedAt)
}

// session has the commits of one session, each one after its parent.
type madeBySession struct {
	stage
	commits []*commit
}

// same is what two copies of a commit have in common.
type same struct {
	maker
	trailer, subject string
}

func (c *commit) same() same { return same{c.maker(), c.Trailer, c.Subject} }

// sessions has those that the database does not have. A commit of somebody else ends a session.
func (i *importer) sessions() (found []*madeBySession) {
	seen := map[same]bool{}
	last := map[string]*madeBySession{} // by the last commit
	for _, one := range i.ours {
		if i.known[one] {
			seen[one.same()] = true
			continue
		}
		if len(one.Parents) == 1 {
			if session := last[one.Parents[0]]; session != nil && session.stage == one.stageOf() {
				session.commits = append(session.commits, one)
				delete(last, one.Parents[0])
				last[one.SHA] = session
				continue
			}
		}
		last[one.SHA] = &madeBySession{one.stageOf(), []*commit{one}}
		found = append(found, last[one.SHA])
	}
	// After a merge with the branch from before a rebase, the same commits are there twice.
	return slices.DeleteFunc(found, func(session *madeBySession) bool {
		if seen[session.commits[0].same()] {
			return true
		}
		for _, one := range session.commits {
			seen[one.same()] = true
		}
		return false
	})
}

// readTasks reads TASKS.md as each commit of the branch had it, and as it was before them.
func (i *importer) readTasks() (err error) {
	var names []string
	for _, one := range i.line {
		names = append(append(names, one.SHA), one.Parents...)
	}
	slices.Sort(names)
	i.texts, err = i.repository.Texts(slices.Compact(names), i.feature+"/TASKS.md")
	return err
}

// task is a task as a commit had it, and empty if there was none.
func (i *importer) task(sha, id string) artifacts.Task {
	text := i.texts[sha]
	if i.tasks[text] == nil { // most commits do not change the file
		i.tasks[text] = map[string]artifacts.Task{}
		for _, one := range artifacts.TasksIn("TASKS.md", text) {
			i.tasks[text][one.ID] = one
		}
	}
	return i.tasks[text][id]
}

func (i *importer) attempt(session *madeBySession, now time.Time, secrets *redact.Secrets) store.Attempt {
	first, last := session.commits[0], session.commits[len(session.commits)-1]
	attempt := store.Attempt{Task: &session.task, Stage: session.name, AfterSHA: &last.SHA, StartedAt: first.moment(now)}
	if len(first.Parents) > 0 {
		attempt.BeforeSHA = first.Parents[0]
	}
	if risk := riskOf(i.task(attempt.BeforeSHA, session.task)); risk != nil {
		attempt.Risk = new(secrets.Text(*risk))
	}
	if outcome := i.outcome(session); outcome != "" {
		attempt.Outcome = &outcome
	}
	return attempt
}

// moment is when somebody made the commit. Git takes any time, and the database does not.
func (c *commit) moment(otherwise time.Time) time.Time {
	for _, at := range []time.Time{c.Authored, c.Committed} {
		if at.Year() >= 1 && at.Year() <= 9999 && !at.IsZero() {
			return at
		}
	}
	return otherwise
}

// outcome is empty if Git does not say it. The loop starts stage 3 only after a valid Red. A session of another stage
// ticks the box before the loop looks at its work, so it was accepted only if nobody took that back before the next
// task began, and if the loop did not write down that it refused it.
func (i *importer) outcome(session *madeBySession) store.AttemptOutcome {
	last := session.commits[len(session.commits)-1]
	next := slices.IndexFunc(i.ours, func(one *commit) bool { return i.place[one] > i.place[last] && one.Task == session.task })
	if session.name == workflow.Test {
		if next >= 0 && i.ours[next].stageOf().name == workflow.Build {
			return store.RedValid
		}
		return ""
	}
	ticked := slices.IndexFunc(session.commits, func(one *commit) bool { return i.ticks(one, session.task) })
	if ticked < 0 || next < 0 && i.refused == session.stage {
		return ""
	}
	for _, one := range i.line[i.place[session.commits[ticked]]+1:] {
		if i.opens(one, session.task) {
			return ""
		}
		if i.isOurs(one) && one.Task != session.task {
			break
		}
	}
	return store.Accepted
}

// ticks says if the commit ticks the box of a task, as in scripts/loop/tasks.sh.
func (i *importer) ticks(one *commit, task string) bool {
	return i.task(one.SHA, task).Done && (len(one.Parents) == 0 || !i.task(one.Parents[0], task).Done)
}

// opens says if the commit takes the tick away that all its parents had.
func (i *importer) opens(one *commit, task string) bool {
	return !i.task(one.SHA, task).Done && len(one.Parents) > 0 &&
		!slices.ContainsFunc(one.Parents, func(parent string) bool { return !i.task(parent, task).Done })
}
