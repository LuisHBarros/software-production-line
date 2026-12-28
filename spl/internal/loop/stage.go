package loop

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// AboutStage is a session of a stage that spl starts without the loop.
type AboutStage struct {
	Root      string       // of the worktree
	Feature   string       // its directory from the root, and empty if it is about the whole project
	Framework string       // the directory of the framework
	Adapter   string       // as the route names it
	Args      []string     // for the agent
	Route     SessionRoute // what it is asked for. It has no task
	Terminal  bool         // spl gets its input from one
}

// StageRecorder records such a session as a run with one attempt, as Recorder does it with those of the loop.
type StageRecorder struct {
	about   AboutStage
	out     *writer
	reports *usageFile
	run     store.Run
	attempt store.Attempt
	row     *row
	log     *sessionLog // or nil
	unknown error       // why something is not recorded
}

// NewStageRecorder looks at the repository before the session starts. The worktree must stay as it is until then. If the
// session does not start, call Remove.
func NewStageRecorder(about AboutStage) (*StageRecorder, error) {
	branch, head, err := gitx.Repository{Root: about.Root}.Head()
	if err != nil {
		return nil, err
	}
	stored, err := store.Directory(about.Root)
	if err != nil {
		return nil, err
	}
	r := &StageRecorder{about: about}
	if r.reports, err = newUsageFile(stored); err != nil {
		r.unknown = fmt.Errorf("the tokens and the costs: %w", err)
	}
	r.run = store.Run{Kind: store.Stage, Feature: about.Feature, Branch: branch, Worktree: about.Root, StartSHA: head,
		FrameworkSHA: commitOf(about.Framework), Adapter: &about.Adapter}
	route := about.Route
	r.attempt = store.Attempt{Stage: route.Stage, BeforeSHA: head, Tool: &route.Tool, Model: unlessEmpty(route.Model),
		Effort: unlessEmpty(route.Effort), RouteRule: unlessEmpty(route.Rule)}
	return r, nil
}

// Variables are for the adapter: where it writes the tokens and the cost.
func (r *StageRecorder) Variables() []string {
	if r.reports == nil {
		return nil
	}
	return []string{agents.FileVariable + "=" + r.reports.path}
}

// Remove ends the use of the file for the adapter.
func (r *StageRecorder) Remove() { r.reports.remove() }

// Started records the run and its attempt, and what persons did before it.
func (r *StageRecorder) Started(at time.Time) {
	secrets := redact.New(os.Environ())
	r.out = newWriter(r.about.Root, secrets, r.reports)
	r.run.StartedAt, r.attempt.StartedAt = at, at
	r.out.addRun(r.run, r.about.Args)
	r.out.addEarlier(r.run, r.about.Terminal, r.look(secrets))
	directory, _ := store.Directory(r.about.Root) // NewStageRecorder had it
	if file, err := createLog(filepath.Join(directory, "logs"), at, "", r.attempt.Stage); err != nil {
		r.unknown = fmt.Errorf("the log of %s: %w", r.attempt.Stage, err)
	} else {
		r.attempt.LogPath, r.log = new(logPath(file)), r.out.log(file)
	}
	r.row = r.out.startAttempt(r.attempt)
}

// look finds the decisions and commits of persons before the session, as at the start of a loop. Without a feature the
// next run finds them.
func (r *StageRecorder) look(secrets *redact.Secrets) func(earlier) ([]store.Intervention, error) {
	places := placesOf(r.about.Root, r.about.Feature)
	if places == nil || r.about.Feature == "" {
		return nil
	}
	return func(what earlier) (found []store.Intervention, err error) {
		file, err := gitx.Repository{Root: r.about.Root}.SessionFile(r.run.Branch, r.about.Feature)
		if err == nil {
			what.left, err = gitx.Recorded(file)
		}
		if err != nil {
			return nil, err
		}
		what.hide = secrets.Text
		return places.inCommits(what)
	}
}

// Prints adds a line to the log of the session, and never waits.
func (r *StageRecorder) Prints(line string) {
	if r.log != nil {
		r.log.add(line)
	}
}

// Says stores what is said about the session.
func (r *StageRecorder) Says(line Line, at time.Time) {
	r.out.addEvent(r.row, at, line.Kind, line.Text)
}

// Ended writes how the session ended: with this line, the last commit, and the exit code of the adapter. The error says why
// something is not in the database.
func (r *StageRecorder) Ended(outcome store.AttemptOutcome, line Line, head string, code int, at time.Time) error {
	r.Says(line, at)
	r.attempt.Outcome, r.attempt.EndedAt, r.attempt.Reason = &outcome, &at, unlessEmpty(line.Reason)
	r.attempt.AfterSHA = unlessEmpty(head)
	r.out.updateAttempt(r.row, r.attempt)
	r.run.EndedAt, r.run.ExitCode, r.run.EndSHA = &at, &code, unlessEmpty(head)
	r.run.Outcome, r.run.ResultLine = &line.Outcome, &line.Text
	r.out.updateRun(r.run, r.about.Args)
	if line.Outcome == store.RunCancelled {
		r.out.addCancel(r.run, r.about.Terminal)
	}
	defer r.Remove()
	if err := r.out.finish(); err != nil {
		return err
	}
	return r.unknown
}
