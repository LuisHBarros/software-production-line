package loop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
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

	// Decisions are those that were added, the oldest first: what a person decided in commits that no run has read yet,
	// also about another feature. See places.inCommits.
	Decisions []store.Intervention
}

// Import adds the attempts and the decisions that the commits of a branch show and the database does not have. The
// feature is its directory, relative to the root of the worktree.
//
// The next run would find the decisions too, but there is none after the last one, and once the branch is merged its
// commits do not count any more. The import leaves other commits of a person to that run, because they are only
// inferred.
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
		if imported, err = importInto(ctx, db, root, base, feature); !errors.Is(err, store.ErrChanged) && !errors.Is(err, errMoved) {
			return imported, err
		}
	}
	if errors.Is(err, errMoved) {
		return nil, err
	}
	return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
}

// errMoved says that what was read of the branch can end in the middle of a session.
var errMoved = errors.New("the branch changed while it was read: import again")

func importInto(ctx context.Context, db *store.Store, root, base, feature string) (*Imported, error) {
	i := &importer{repository: gitx.Repository{Root: root}, base: base, feature: feature, secrets: redact.New(os.Environ()),
		tasks: map[string]map[string]artifacts.Task{}}
	now := time.Now() // before the commits are read, so that later ones are not taken for them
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
	// A loop can have ended since then, after a last commit of its session.
	if newBranch, newHead, err := i.repository.Head(); err != nil || newBranch != branch || newHead != head {
		return nil, cmp.Or(err, errMoved)
	}
	run := store.Run{Kind: store.Import, Feature: feature, Branch: branch, Worktree: root, EndSHA: &head, StartedAt: now, EndedAt: &now}
	// Everything is read before something is written.
	decisions, err := i.decisions(run)
	if err != nil {
		return nil, err
	}
	imported := &Imported{Branch: branch, Base: base, Commits: len(i.ours)}
	if imported.Attempts, err = i.attempts(now); err != nil {
		return nil, err
	}
	if len(imported.Attempts) > 0 {
		run.StartSHA = imported.Attempts[0].BeforeSHA
		err = db.AddImport(ctx, &run, imported.Attempts, last)
	}
	if err == nil { // if this fails, the next import adds the rest
		imported.Decisions, err = intervene(ctx, db, i.secrets, decisions)
	}
	if err != nil {
		return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
	}
	return imported, nil
}

// decisions has those that a run would find that starts now, where the import ends.
func (i *importer) decisions(run store.Run) ([]store.Intervention, error) {
	places := placesOf(run.Worktree, run.Feature)
	if places == nil {
		return nil, errors.New("the project does not say where its decisions are")
	}
	run.ID, run.StartSHA = math.MaxInt64, *run.EndSHA // after all others
	found, err := places.inCommits(earlier{run: run, runs: i.runs, known: i.interventions, left: i.left, hide: i.secrets.Text})
	return slices.DeleteFunc(found, func(one store.Intervention) bool { return one.Kind != store.Decision }), err
}

// attempts has one for each session that the database does not have.
func (i *importer) attempts(now time.Time) (found []store.Attempt, err error) {
	i.findKnown()
	sessions := i.sessions()
	if len(sessions) == 0 {
		return nil, nil
	}
	if err := i.readTasks(); err != nil {
		return nil, err
	}
	for _, one := range sessions {
		found = append(found, i.attempt(one, now))
	}
	return found, nil
}

// importer finds the sessions in the commits.
type importer struct {
	repository gitx.Repository
	base       string
	feature    string
	secrets    *redact.Secrets
	recorded   []*recorded // what the database has about the feature

	// What the database has about every feature.
	runs          []store.Run
	interventions []store.Intervention

	left map[string]string // the state file of the loop, about a session that it has not accepted, or empty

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
	imported *time.Time     // when that was, or nil if spl saw the session
	gone     bool           // HEAD does not have what it left, for example after a rebase
	again    bool           // but it has the same in another commit
	made     map[int64]bool // when somebody made its commits, as far as Git still has them, in seconds
}

// readDatabase returns the ID of the last attempt.
func (i *importer) readDatabase(ctx context.Context, db *store.Store) (last int64, err error) {
	attempts, err := db.AllAttempts(ctx)
	if err != nil {
		return 0, err
	}
	// After the attempts, because a loop can add a run and its first attempt in the meantime.
	if i.runs, err = db.Runs(ctx); err != nil {
		return 0, err
	}
	if i.interventions, err = db.Interventions(ctx); err != nil {
		return 0, err
	}
	ofFeature, imports := map[int64]bool{}, map[int64]*time.Time{}
	for _, run := range i.runs {
		ofFeature[run.ID] = run.Feature == i.feature
		if run.Kind == store.Import {
			imports[run.ID] = &run.StartedAt
		}
	}
	for _, one := range attempts {
		last = one.ID
		if ofFeature[one.RunID] && one.Task != nil {
			i.recorded = append(i.recorded, &recorded{Attempt: one, stage: stage{*one.Task, one.Stage},
				imported: imports[one.RunID], made: map[int64]bool{}})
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

// readLoop reads what the loop knows. It comes after the commits: if no loop runs now, and the branch is still the same,
// none of them is from a session that commits more, which would look like another session in the next import.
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
	i.left, err = gitx.Recorded(state.Session)
	return err
}

// findKnown marks the commits whose sessions the database has.
func (i *importer) findKnown() {
	for _, one := range i.recorded {
		if one.AfterSHA != nil && *one.AfterSHA != one.BeforeSHA { // otherwise it committed nothing
			i.findBetween(one, *one.AfterSHA)
		}
	}
	i.findWithoutLast()
	for _, one := range i.ours {
		if !i.known[one] {
			i.findRewritten(one)
		}
	}
	// After all others, because a session that has a commit of its own was not squashed.
	for _, one := range i.ours {
		i.known[one] = i.known[one] || i.squashed(one)
	}
}

// findBetween marks the commits of a session up to its last one.
func (i *importer) findBetween(session *recorded, last string) {
	i.walk(session.BeforeSHA, last, func(one *commit) {
		if i.isOurs(one) && one.stageOf() == session.stage {
			i.known[one], session.made[one.Authored.Unix()] = true, true
		}
	})
	session.gone = i.missing[last] || i.commits[last] != nil && !i.commits[last].inHead
}

// findWithoutLast marks the commits of the sessions whose last commit the database does not know. First those that start
// where the database says, because the others are only the next ones by their time.
func (i *importer) findWithoutLast() {
	var others []*recorded
	for _, one := range i.recorded {
		if one.AfterSHA == nil && !i.follow(one.stage, one.BeforeSHA, one.lastMoment()) {
			others = append(others, one)
		}
	}
	for _, one := range others {
		one.gone = !i.followFrom(one)
	}
}

func (i *importer) findRewritten(one *commit) {
	from := i.rewritten(one)
	if from == nil {
		return
	}
	i.known[one] = true
	if from.imported != nil && len(from.made) == 0 {
		// Only the time of the first commit is known, and that the import has read the last one.
		i.follow(one.stageOf(), one.SHA, from.imported)
	}
}

// follow marks the commits of a stage that come one after the other after this one, up to a moment. It is false if
// there is none.
func (i *importer) follow(of stage, sha string, until *time.Time) (found bool) {
	for _, one := range i.ours {
		if !i.known[one] && one.stageOf() == of && len(one.Parents) == 1 && one.Parents[0] == sha &&
			(until == nil || !one.Authored.After(*until)) {
			i.known[one], sha, found = true, one.SHA, true
		}
	}
	return found
}

// followFrom does the same for a session that started at another commit than those that HEAD has, for example before a
// rebase: its commits are the first ones that somebody made after its start.
func (i *importer) followFrom(session *recorded) (found bool) {
	start := session.StartedAt.Truncate(time.Second) // Git has whole seconds
	first := slices.IndexFunc(i.line, func(one *commit) bool { return !one.Authored.Before(start) })
	return first >= 0 && len(i.line[first].Parents) == 1 && i.isOurs(i.line[first]) &&
		i.follow(session.stage, i.line[first].Parents[0], session.lastMoment())
}

// lastMoment is when a session without a last commit can have committed for the last time. It is nil if nobody saw its
// end, because it can have gone on alone.
func (r *recorded) lastMoment() *time.Time {
	if r.Reason != nil && *r.Reason == noResult {
		return nil
	}
	return r.EndedAt
}

// trailers finds those of the commits that were squashed into one, whose messages it has one after the other. Only the
// last one is a trailer for Git.
var trailers = regexp.MustCompile(`(?m)^\s*Production-Line: `)

// squashed says if a commit has the ones of a session that the database has, among others. Its time can be any.
func (i *importer) squashed(one *commit) bool {
	return len(trailers.FindAllStringIndex(one.Message, 2)) == 2 && slices.ContainsFunc(i.recorded, func(attempt *recorded) bool {
		return attempt.gone && !attempt.again && attempt.stage == one.stageOf()
	})
}

// rewritten is the attempt that made a commit, which was written again later, for example by a rebase, or nil. The time
// when somebody made it stays. If commits were squashed, the new one has the time of the first of them, which can be
// of an earlier attempt than the one for its stage.
func (i *importer) rewritten(one *commit) *recorded {
	for _, attempt := range i.recorded {
		if !attempt.gone || attempt.stage != one.stageOf() {
			continue
		}
		for _, first := range i.recorded {
			if first.gone && !first.StartedAt.After(attempt.StartedAt) && first.madeAt(one.Authored) {
				attempt.again = true
				return first
			}
		}
	}
	return nil
}

// madeAt says if the session made a commit at this time, as far as somebody knows.
func (r *recorded) madeAt(at time.Time) bool {
	start := r.StartedAt.Truncate(time.Second)
	if r.imported != nil || r.EndedAt == nil {
		return r.made[at.Unix()] || r.imported != nil && at.Equal(start)
	}
	return r.made[at.Unix()] || !at.Before(start) && !at.After(*r.EndedAt)
}

// madeBySession has the commits of one session, each one after its parent.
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

func (i *importer) attempt(session *madeBySession, now time.Time) store.Attempt {
	first, last := session.commits[0], session.commits[len(session.commits)-1]
	attempt := store.Attempt{Task: &session.task, Stage: session.name, AfterSHA: &last.SHA, StartedAt: first.moment(now)}
	if len(first.Parents) > 0 {
		attempt.BeforeSHA = first.Parents[0]
	}
	if risk := riskOf(i.task(attempt.BeforeSHA, session.task)); risk != nil {
		attempt.Risk = new(i.secrets.Text(*risk))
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
	refused := stage{i.left["task"], i.left["stage"]}
	if ticked < 0 || next < 0 && refused == session.stage {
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
