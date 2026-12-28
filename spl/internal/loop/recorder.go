package loop

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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
	Routed    bool     // the adapter asks for the route of each session, and writes it down
}

// Recorder turns what the loop does into a run, its attempts and their events.
//
// The loop writes its events to a file, and heard.go has what they mean. An older loop does not know that file, or
// another one writes a version that spl does not know. Then the recorder reads the output, as this file does it.
// It takes the one or the other for the whole run, because both say the same.
//
// A session can print anything, also lines like those of the loop, for example if it works on this
// framework. So from the output a session counts only if the state file of the loop has it too, a verdict only with the
// path of its evidence, and the result is the last one of the output. What the loop does next corrects
// the rest.
type Recorder struct {
	about       About
	repository  gitx.Repository
	sessionFile string // the state file of the loop
	evidence    string // the start of the paths of the evidence
	logs        string // the directory of the log files
	secrets     *redact.Secrets
	tool        *string // what every session is asked for. Nil with routes, because each has its own
	model       *string
	effort      *string
	reports     *usageFile  // of the tokens and costs, or nil
	events      *eventsFile // or nil

	mutex     sync.Mutex // the output has two streams
	out       *writer
	run       store.Run
	current   *session // the last one that the loop started
	result    *Line    // the last one that looks like it
	lost      bool     // a session may be missing
	unknown   error    // why something could not be read, or a session has no log
	usage     string   // the problem with the arguments
	cancelled bool     // somebody stopped the loop, and it could not say so
	begun     bool     // the loop took its arguments
	source    source
	logging   *sessionLog   // of the session that prints now, or nil
	stopped   chan struct{} // closed when the run has ended
	asked     atomic.Bool   // the loop got a signal to end

	// heard gets each event that is stored, for whoever watches the loop. It can be nil.
	heard func(at time.Time, line Line)

	// Only with events.
	unheard []*session // whose first line is not in the output yet
	tip     string     // the last commit of the branch, from the last event

	// For what persons did before the run.
	places   *places           // or nil
	left     map[string]string // the state file, as it was before the loop
	terminal bool              // spl gets its input from one
}

// source is where the recorder learns from what the loop does.
type source int

const (
	unsure source = iota // the loop has not said anything yet
	fromEvents
	fromOutput
)

type session struct {
	*row
	task     string
	since    time.Time // when the loop wrote the state file for it, by the clock of the file system
	attempt  store.Attempt
	verdict  *store.RedVerdict
	log      *os.File // or nil
	accepted bool     // an event says so. Only a failure that is about it says more
	routed   bool     // its route is known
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
	if !about.Routed {
		r.tool = new(agents.Tool(about.Adapter))
		r.model, r.effort = agents.Settings(*r.tool, about.AgentArgs)
	}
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

// eventsFile makes the file for the events of the run. Without one the recorder reads the output, and nothing is
// missing.
func (r *Recorder) eventsFile() *eventsFile {
	if r == nil {
		return nil
	}
	r.events, _ = newEventsFile(filepath.Dir(r.logs))
	return r.events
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
	r.stopped = make(chan struct{})
	if r.events != nil {
		go r.listens()
	}
}

// output hears a line that the loop, or something that it runs, printed.
func (r *Recorder) output(text string, late bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	line, at := Read(text), time.Now()
	r.decides()
	r.begins(text != refused)
	if words := len(line.Text); words > 0 && words < len(text) {
		// A session was cut in the middle of a line. In the log the loop begins a new one, because the rest
		// can be a part of a secret, which would hide in the log of the next session.
		r.log(text[:len(text)-words])
		text = line.Text
	}
	defer r.log(text) // after the first line of a session, which opens its log
	if r.source == fromEvents {
		if line.Kind == Session {
			r.turnsTo(line)
		}
		return
	}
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
			r.adds(nil, line, at) // an earlier task: they all come at the end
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
	if r.logging != nil {
		r.logging.add(text)
	}
}

// logsFor starts to log what a session prints, and ends the log of the one before it.
func (r *Recorder) logsFor(s *session) {
	r.logging = nil
	if s.log != nil {
		r.logging = r.out.log(s.log)
	}
}

// openLog makes the log of a session that starts. Without one the loop goes on.
func (r *Recorder) openLog(at time.Time, task, stage string) *os.File {
	file, err := createLog(r.logs, at, task, stage)
	if err != nil {
		if r.unknown == nil {
			r.unknown = fmt.Errorf("the log of %s %s: %w", task, stage, err)
		}
		return nil
	}
	return file
}

// problem hears a line on stderr. The loop prints there only what is wrong with its arguments.
func (r *Recorder) problem(text string, _ bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if !strings.HasPrefix(text, name) {
		return
	}
	if r.decides(); r.source == fromOutput && r.usage == "" {
		r.usage = text
		r.event(Line{Kind: Usage, Text: text}, time.Now())
	}
}

func (r *Recorder) event(line Line, at time.Time) {
	if r.current == nil {
		r.adds(nil, line, at)
		return
	}
	r.adds(r.current.row, line, at)
}

// adds stores an event of an attempt, or of none if that is nil, and tells whoever watches the loop.
func (r *Recorder) adds(to *row, line Line, at time.Time) {
	r.out.addEvent(to, at, line.Kind, line.Text)
	if r.heard != nil {
		r.heard(at, line)
	}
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
	r.starts(line, before, at)
	r.current.since = info.ModTime()
	r.logsFor(r.current)
	return true
}

// starts adds an attempt for a session that starts at this commit.
func (r *Recorder) starts(line Line, before string, at time.Time) {
	attempt := store.Attempt{Task: &line.Task, Stage: line.Stage, Risk: r.risk(line.Task), BeforeSHA: before,
		Tool: r.tool, Model: r.model, Effort: r.effort, StartedAt: at}
	log := r.openLog(at, line.Task, line.Stage)
	if log != nil {
		attempt.LogPath = new(logPath(log))
	}
	r.current = &session{row: r.out.startAttempt(attempt), task: line.Task, attempt: attempt, log: log}
}

// ended says if the last session has this outcome so far.
func (s *session) ended(outcome store.AttemptOutcome) bool {
	return s.attempt.Outcome != nil && *s.attempt.Outcome == outcome
}

// ends gives the last session an outcome, which can still change.
func (r *Recorder) ends(outcome store.AttemptOutcome, at time.Time) {
	r.findsRoute()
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
	evidence := r.evidenceOf(line)
	if evidence == "" {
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
	r.saves(store.RedVerdict{Valid: line.Valid, Evidence: string(text)}, at)
	return true
}

// evidenceOf is the path of the evidence of a verdict, or nothing if the loop would have another one.
func (r *Recorder) evidenceOf(line Line) string {
	evidence := line.Evidence
	if !filepath.IsAbs(evidence) {
		evidence = filepath.Join(r.about.Root, evidence)
	}
	if evidence != r.evidence+line.Task {
		return ""
	}
	return evidence
}

// saves sets the verdict of the last session, and with it its outcome. A fix is not accepted yet if its red is valid.
func (r *Recorder) saves(verdict store.RedVerdict, at time.Time) {
	r.current.verdict = &verdict
	r.out.setVerdict(r.current.row, verdict)
	switch {
	case !verdict.Valid:
		r.ends(store.RedRejected, at)
	case r.current.attempt.Stage == workflow.Test:
		r.ends(store.RedValid, at)
	}
}

// ended writes how the run ended. The error says why something is not in the database.
func (r *Recorder) ended(state syscall.WaitStatus, code int) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	close(r.stopped)
	r.reads()
	at := time.Now()
	r.run.EndedAt, r.run.ExitCode = &at, &code
	r.cancels(state)
	if _, head, err := r.repository.Head(); err == nil {
		r.run.EndSHA = &head
	}
	outcome := store.RunUnknown
	switch {
	case r.usage != "":
		outcome, r.run.ResultLine = store.RunUsage, &r.usage
	case r.cancelled:
		outcome, r.run.ResultLine = store.RunCancelled, unlessEmpty(r.result.Text)
		said := *r.result
		said.Text = cmp.Or(said.Text, interrupted)
		r.adds(nil, said, at)
	case state.Signaled():
		r.result = nil // a loop that was killed did not get to its last line, so a session printed it
	case r.contradicts(code):
		r.result = nil
	case r.result != nil:
		outcome, r.run.ResultLine = r.result.Outcome, &r.result.Text
		r.adds(nil, *r.result, at)
	}
	r.run.Outcome = &outcome
	if r.current != nil && r.source == fromEvents {
		r.settles(at)
	} else if r.current != nil {
		r.endsWith(at)
	}
	for _, one := range r.unheard {
		r.logsFor(one) // it is empty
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

// unexpected is the reason of a loop that ended in the middle of something.
const unexpected = "an unexpected error"

// cancels gives a loop that somebody stopped the end of a cancelled one, if it could not say so itself: Bash can lose the
// trap for a signal that comes during a command substitution, and a loop that does not end is killed.
func (r *Recorder) cancels(state syscall.WaitStatus) {
	lost := r.result != nil && r.result.Outcome == store.RunFailed && r.result.Reason == unexpected
	if !r.asked.Load() || r.usage != "" || !state.Signaled() && !lost {
		return
	}
	r.cancelled = true
	line := Line{Kind: Result, Outcome: store.RunCancelled, Reason: interrupted}
	switch {
	case lost && !state.Signaled():
		line.Task, line.Stage, line.Text = r.result.Task, r.result.Stage, r.result.Text
	case r.current != nil && r.current.attempt.Outcome == nil:
		line.Task, line.Stage = r.current.task, r.current.attempt.Stage
	}
	r.result = &line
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
	if r.source == fromEvents {
		last.attempt.AfterSHA = unlessEmpty(r.tip)
	} else if state, err := gitx.Recorded(r.sessionFile); err == nil && last.is(state["task"], state["stage"]) && state["ended"] != "" {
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
