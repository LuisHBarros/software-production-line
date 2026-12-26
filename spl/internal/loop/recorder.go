package loop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// About is what the arguments of the loop say about a run.
type About struct {
	Root      string // of the worktree
	Feature   string // its directory, relative to the root, or as it was typed if there is none
	Framework string // the directory of the framework
	Adapter   string
	Args      []string // all of them, as they were typed
	AgentArgs []string // those for the agent
}

// Recorder turns the lines of the loop into a run, its attempts and their events.
//
// A session can print anything, also lines like those of the loop, for example if it works on this
// framework. So a session counts only if the state file of the loop has it too, a verdict only with the
// path of its evidence, and the result is the last one of the output. What the loop does next corrects
// the rest.
type Recorder struct {
	about       About
	repository  gitx.Repository
	sessionFile string // the state file of the loop
	evidence    string // the start of the paths of the evidence
	logs        string // the directory of the log files
	secrets     *redact.Secrets
	model       *string
	effort      *string
	reports     *usageFile // of the tokens and costs, or nil

	mutex   sync.Mutex // the output has two streams
	out     *writer
	run     store.Run
	current *session // the last one that the loop started
	result  *Line    // the last one that looks like it
	lost    bool     // a session may be missing
	unknown error    // why something could not be read, or a session has no log
	usage   string   // the problem with the arguments
	begun   bool     // the loop took its arguments

	// For what persons did before the run.
	places   *places           // or nil
	left     map[string]string // the state file, as it was before the loop
	terminal bool              // spl gets its input from one
}

type session struct {
	*row
	task    string
	since   time.Time // when the loop wrote the state file for it, by the clock of the file system
	attempt store.Attempt
	verdict *store.RedVerdict
	log     *sessionLog // or nil
}

// is says if this is the session of a line or of a state file.
func (s *session) is(task, stage string) bool {
	return s != nil && s.task == task && s.attempt.Stage == stage
}

// NewRecorder looks at the repository before the loop starts. An error says why the run cannot be recorded.
func NewRecorder(about About) (*Recorder, error) {
	r := &Recorder{about: about, repository: gitx.Repository{Root: about.Root}, secrets: redact.New(os.Environ())}
	branch, head, err := r.repository.Head()
	if err != nil {
		return nil, err
	}
	directory, err := r.repository.Directory()
	if err != nil {
		return nil, err
	}
	if r.sessionFile, err = r.repository.SessionFile(branch, about.Feature); err != nil {
		return nil, err
	}
	r.left, r.unknown = gitx.Recorded(r.sessionFile)
	r.places = placesOf(about.Root, about.Feature)
	stored, err := store.Directory(about.Root)
	if err != nil {
		return nil, err
	}
	r.logs = filepath.Join(stored, "logs")
	r.evidence = filepath.Join(directory, "production-line-red", filepath.Base(about.Feature)+"-")
	r.model, r.effort = agents.Settings(agents.Tool(about.Adapter), about.AgentArgs)
	feature := about.Feature
	if _, err := os.Stat(filepath.Join(about.Root, feature)); err != nil {
		feature = r.secrets.Text(feature) // anything can be typed there
	}
	r.run = store.Run{Kind: store.Loop, Feature: feature, Branch: branch, Worktree: about.Root,
		StartSHA: head, FrameworkSHA: commitOf(about.Framework), Adapter: &about.Adapter}
	return r, nil
}

// commitOf is the commit of the framework, or nil if it is no repository of its own.
func commitOf(framework string) *string {
	if _, err := os.Stat(filepath.Join(framework, ".git")); err != nil {
		return nil
	}
	_, head, err := gitx.Repository{Root: framework}.Head()
	if err != nil {
		return nil
	}
	return &head
}

// usageFile makes the file for the tokens and costs of the run. Without one the loop goes on.
func (r *Recorder) usageFile() *usageFile {
	if r == nil {
		return nil
	}
	file, err := newUsageFile(filepath.Dir(r.logs))
	if err != nil {
		r.unknown = fmt.Errorf("the tokens and the costs: %w", err)
	}
	r.reports = file
	return file
}

func (r *Recorder) started(at time.Time) {
	r.run.StartedAt = at
	r.out = newWriter(r.about.Root, r.secrets, r.reports)
	r.out.addRun(r.run, r.about.Args)
}

// output hears a line that the loop, or something that it runs, printed.
func (r *Recorder) output(text string, late bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	line, at := Read(text), time.Now()
	r.begins(text != refused)
	if words := len(line.Text); words > 0 && words < len(text) {
		// A session was cut in the middle of a line. In the log the loop begins a new one, because the rest
		// can be a part of a secret, which would hide in the log of the next session.
		r.log(text[:len(text)-words])
		text = line.Text
	}
	defer r.log(text) // after the first line of a session, which opens its log
	switch line.Kind {
	case Other:
		return
	case Result:
		r.result = &line
		return // it is an event if it is the last one
	case Session:
		if !r.opens(line, at) {
			line.Kind = Log
			r.lost = r.lost || late
		}
	case Red:
		if !r.judges(line, at) {
			line.Kind = Log
		}
	case Finished:
		if r.current == nil || r.current.task != line.Task {
			r.out.addEvent(nil, at, line.Kind, line.Text) // an earlier task: they all come at the end
			return
		}
		r.ends(store.Accepted, at)
	}
	r.event(line, at)
}

// begins looks at what happened before the run, at the first line that the loop prints: it has taken its
// arguments then. The commits are left to the next run if another loop still runs, because its session can
// have made the last ones.
func (r *Recorder) begins(alone bool) {
	if r.begun {
		return
	}
	r.begun = true
	var look func(earlier) ([]store.Intervention, error)
	if alone && r.places != nil {
		look = func(what earlier) ([]store.Intervention, error) {
			what.left, what.hide = r.left, r.secrets.Text
			return r.places.inCommits(what)
		}
	}
	r.out.addEarlier(r.run, r.terminal, look)
}

// log adds a line to the log of the last session. What comes before the first one has no log.
func (r *Recorder) log(text string) {
	if r.current != nil && r.current.log != nil {
		r.current.log.add(text)
	}
}

// openLog makes the log of a session that starts. Without one the loop goes on.
func (r *Recorder) openLog(at time.Time, task, stage string) *sessionLog {
	file, err := createLog(r.logs, at, task, stage)
	if err != nil {
		if r.unknown == nil {
			r.unknown = fmt.Errorf("the log of %s %s: %w", task, stage, err)
		}
		return nil
	}
	return r.out.log(file)
}

// problem hears a line on stderr. The loop prints there only what is wrong with its arguments.
func (r *Recorder) problem(text string, _ bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.usage == "" && strings.HasPrefix(text, name) {
		r.usage = text
		r.event(Line{Kind: Usage, Text: text}, time.Now())
	}
}

func (r *Recorder) event(line Line, at time.Time) {
	if r.current == nil {
		r.out.addEvent(nil, at, line.Kind, line.Text)
		return
	}
	r.out.addEvent(r.current.row, at, line.Kind, line.Text)
}

// opens starts an attempt, and is false if the loop has not started this session now. The loop starts
// one only after it has accepted the session before.
func (r *Recorder) opens(line Line, at time.Time) bool {
	info, err := os.Stat(r.sessionFile)
	if err != nil {
		return false
	}
	state, err := gitx.Recorded(r.sessionFile)
	if err != nil || state["task"] != line.Task || state["stage"] != line.Stage || r.current.is(line.Task, line.Stage) {
		return false
	}
	before := state["before"]
	if last := r.current; last != nil {
		last.attempt.AfterSHA = &before
		if last.ended(store.RedValid) {
			r.out.updateAttempt(last.row, last.attempt)
		} else {
			r.ends(store.Accepted, at)
		}
	}
	attempt := store.Attempt{Task: &line.Task, Stage: line.Stage, Risk: r.risk(line.Task), BeforeSHA: before,
		Tool: new(agents.Tool(r.about.Adapter)), Model: r.model, Effort: r.effort, StartedAt: at}
	log := r.openLog(at, line.Task, line.Stage)
	if log != nil {
		attempt.LogPath = new(log.name())
	}
	r.current = &session{row: r.out.startAttempt(attempt), task: line.Task, since: info.ModTime(), attempt: attempt, log: log}
	return true
}

// ended says if the last session has this outcome so far.
func (s *session) ended(outcome store.AttemptOutcome) bool {
	return s.attempt.Outcome != nil && *s.attempt.Outcome == outcome
}

// ends gives the last session an outcome, which can still change.
func (r *Recorder) ends(outcome store.AttemptOutcome, at time.Time) {
	r.current.attempt.Outcome, r.current.attempt.EndedAt = &outcome, &at
	r.out.updateAttempt(r.current.row, r.current.attempt)
}

// risk is the field Risk of a task, as TASKS.md has it when the session starts.
func (r *Recorder) risk(task string) *string {
	file := filepath.Join(r.about.Root, r.about.Feature, "TASKS.md")
	text, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	for _, found := range artifacts.TasksIn(file, string(text)) {
		if found.ID == task {
			return riskOf(found)
		}
	}
	return nil
}

func riskOf(task artifacts.Task) *string {
	for _, field := range task.Fields {
		if field.Name == "Risk" && field.Lines[0].Text != "" {
			return &field.Lines[0].Text
		}
	}
	return nil
}

// judges saves a verdict with its evidence, which the next one replaces. It is false if the verdict is not
// about the last session: the loop also judges the tests of an earlier run again.
func (r *Recorder) judges(line Line, at time.Time) bool {
	evidence := line.Evidence
	if !filepath.IsAbs(evidence) {
		evidence = filepath.Join(r.about.Root, evidence)
	}
	if evidence != r.evidence+line.Task {
		return false
	}
	if !r.current.is(line.Task, workflow.Test) && !r.current.is(line.Task, workflow.FixExecution) {
		return r.current == nil
	}
	// The evidence of an earlier attempt stays until the loop judges this one.
	if info, err := os.Stat(evidence); err != nil || info.ModTime().Before(r.current.since) {
		return false
	}
	text, err := os.ReadFile(evidence)
	if err != nil {
		return false
	}
	r.current.verdict = &store.RedVerdict{Valid: line.Valid, Evidence: string(text)}
	r.out.setVerdict(r.current.row, *r.current.verdict)
	switch {
	case !line.Valid:
		r.ends(store.RedRejected, at)
	case r.current.attempt.Stage == workflow.Test:
		r.ends(store.RedValid, at)
	}
	return true // the fix is not accepted yet
}

// ended writes how the run ended. The error says why something is not in the database.
func (r *Recorder) ended(state syscall.WaitStatus, code int) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	at := time.Now()
	r.run.EndedAt, r.run.ExitCode = &at, &code
	if _, head, err := r.repository.Head(); err == nil {
		r.run.EndSHA = &head
	}
	outcome := store.RunUnknown
	switch {
	case r.usage != "":
		outcome, r.run.ResultLine = store.RunUsage, &r.usage
	case state.Signaled():
		r.result = nil // a loop that was killed did not get to its last line, so a session printed it
	case r.result != nil:
		outcome, r.run.ResultLine = r.result.Outcome, &r.result.Text
		r.out.addEvent(nil, at, Result, r.result.Text)
	}
	r.run.Outcome = &outcome
	if r.current != nil {
		r.endsWith(at)
	}
	r.out.updateRun(r.run, r.about.Args)
	if r.usage == "" {
		r.begins(false) // it was killed before its first line
	}
	if outcome == store.RunCancelled {
		r.out.addCancel(r.run, r.terminal)
	}
	if err := r.out.finish(); err != nil {
		return err
	}
	if r.unknown != nil {
		return r.unknown
	}
	if r.lost {
		return errors.New("the output was paused for so long that a session may be missing")
	}
	return nil
}

// endsWith settles the last session by the result of the loop.
func (r *Recorder) endsWith(at time.Time) {
	last := r.current
	switch {
	case r.result == nil:
		// It prints which tasks are finished only right before the result.
		if last.attempt.Outcome == nil || last.ended(store.Accepted) {
			last.attempt.Reason = new(noResult)
			r.ends(store.Failed, at)
			return // nobody checked what it did, and it can still run
		}
		last.attempt.AfterSHA = r.run.EndSHA
	case last.is(r.result.Task, r.result.Stage):
		r.fails(at)
		return
	default:
		last.attempt.AfterSHA = r.run.EndSHA
		if last.attempt.Outcome == nil {
			r.ends(store.Accepted, at)
			return
		}
	}
	r.out.updateAttempt(last.row, last.attempt)
}

// fails ends the last session with the reason of the result.
func (r *Recorder) fails(at time.Time) {
	last, reason := r.current, r.result.Reason
	last.attempt.Reason = &reason
	if state, err := gitx.Recorded(r.sessionFile); err == nil && last.is(state["task"], state["stage"]) && state["ended"] != "" {
		last.attempt.AfterSHA = new(state["ended"])
	}
	outcome := store.Failed
	why, rejected := strings.CutPrefix(reason, "red is not valid: ")
	switch {
	case rejected:
		outcome = store.RedRejected
		if last.verdict != nil && !last.verdict.Valid {
			last.verdict.Reasons = &why
			r.out.setVerdict(last.row, *last.verdict)
			at = *last.attempt.EndedAt
		}
	case reason == interrupted:
		outcome = store.Cancelled
	case strings.HasPrefix(reason, "the session took longer than "):
		outcome = store.TimedOut
	}
	r.ends(outcome, at)
}

// hurry gives up soon what cannot be written.
func (r *Recorder) hurry() { time.AfterFunc(again, r.out.stop) }
