package app

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Session is a stage, a turn of a conversation or a loop that spl started. See session.Session.
type Session = session.Session

// EntryKind says what an entry of the log is.
type EntryKind string

// The kinds of entries.
const (
	EntrySession  EntryKind = "session"  // a session starts
	EntryOutput   EntryKind = "output"   // what the agent says
	EntryTool     EntryKind = "tool"     // what the agent uses
	EntryQuestion EntryKind = "question" // what the agent asks a person
	EntryPrinted  EntryKind = "printed"  // what the adapter prints, if the agent does not say it
	EntryRed      EntryKind = "red"      // the tests of a task failed as they should
	EntryAccepted EntryKind = "accepted" // the loop accepted a session
	EntryWarning  EntryKind = "warning"
	EntryFailure  EntryKind = "failure" // why a session failed, or why the tests of a task do not count
	EntryMissed   EntryKind = "missed"  // earlier entries that are gone
	EntryLog      EntryKind = "log"     // anything else that is worth a line
)

// Entry is something that happened in a session, as a person reads it.
type Entry struct {
	At          time.Time
	Task, Stage string // of the session that it is about. Both are empty before the first one of a loop
	Kind        EntryKind
	Lines       []string // ready to be shown
}

// Ending is how a session ended, and what a person can do now.
type Ending struct {
	Outcome string // DONE, LIMIT, FAILED, CANCELLED, USAGE or UNKNOWN
	Text    string // the same in a line, with the reason
	Steps   []string
	Missed  error // why something is not in the database
	Problem error // what of the session is still there. Stop can end it
}

// unknownOutcome is the one of a session that did not say how it ended.
const unknownOutcome = string(store.RunUnknown)

// Follower turns the events of a session into the entries of a log. Several goroutines can wait for the next ones: only one
// of them gets an entry, but all get the ending.
type Follower struct {
	directory, feature string
	session            *Session

	mutex  sync.Mutex // for all that follows
	seen   int        // how many events
	ending *Ending    // or nil while the session runs
	how    workflow.Ended

	agent   bool           // the agent has events, so what the adapter prints says the same again
	last    bool           // the same of the session before, or there was none
	begun   bool           // the first session of a loop has started
	named   bool           // the loop has said that a session starts, but its line with that has not come yet
	heard   bool           // spl hears what the loop does, so what the loop prints says the same again
	held    []Entry        // what the adapter printed before anybody knows that
	since   time.Time      // of the first of them
	printed []Entry        // the last lines that are in no entry
	said    string         // the last texts of the agent
	failed  string         // what it said of its failure
	running map[string]int // the tools that the agent uses now
	cause   agents.Cause   // of the last session, if it failed
	result  *loop.Line     // how it ended, or nil if nobody says it
	task    string         // of the last event
	stage   string
}

const (
	// patience is how long what an adapter prints waits for an event of its agent.
	patience = time.Second
	// lastLines is how many printed lines a person sees after a failure that the agent does not explain.
	lastLines = 20
	// lastWords is how much of what the agent said is kept to compare these lines with it.
	lastWords = 64 << 10
)

// Follow follows a session from its start on. The feature is its directory from the root of the project, or empty.
func Follow(directory, feature string, one *Session) *Follower {
	return &Follower{directory: directory, feature: feature, session: one, running: map[string]int{}}
}

// Next waits until something happens. The ending comes with the last entries, and from then on it comes alone.
func (f *Follower) Next(ctx context.Context) (entries []Entry, ending *Ending) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	for len(entries) == 0 && f.ending == nil && ctx.Err() == nil {
		events := f.events(ctx)
		for _, event := range events {
			entries = append(entries, f.read(event)...)
			if event.End != nil {
				entries = append(entries, f.unsaid(event)...)
				f.ending = f.ends(ctx, *event.End)
			}
		}
		if len(f.held) > 0 && time.Since(f.since) >= patience { // it is an adapter without events
			entries, f.held = append(entries, f.held...), nil
		}
	}
	return entries, f.ending
}

// events waits for the next ones, but not longer than what the adapter printed can wait.
func (f *Follower) events(ctx context.Context) (events []session.Event) {
	if len(f.held) > 0 {
		short, cancel := context.WithDeadline(ctx, f.since.Add(patience))
		defer cancel()
		ctx = short
	}
	events, f.seen = f.session.Next(ctx, f.seen)
	return events
}

func (f *Follower) read(event session.Event) []Entry {
	f.task, f.stage = event.Task, event.Stage
	switch {
	case event.Agent != nil:
		return f.hears(event)
	case event.Loop != nil:
		return f.follows(event)
	case event.Printed != nil:
		return f.prints(event)
	case event.Missed > 0:
		return []Entry{entryOf(event, EntryMissed, fmt.Sprintf("%d earlier events are gone", event.Missed))}
	}
	return nil
}

func entryOf(event session.Event, kind EntryKind, text string) Entry {
	return Entry{At: event.At, Task: Visible(event.Task), Stage: Visible(event.Stage), Kind: kind, Lines: linesOf(strings.TrimRight(text, "\n"))}
}

// hears reads an event of the agent.
func (f *Follower) hears(event session.Event) []Entry {
	f.agent, f.held = true, nil
	one := event.Agent
	entry := func(kind EntryKind, text string) []Entry {
		if text == "" {
			return nil
		}
		return []Entry{entryOf(event, kind, text)}
	}
	switch one.Event {
	case agents.Started:
		f.cause = ""
		if one.Model != "" {
			return entry(EntryLog, "The agent uses the model "+one.Model)
		}
	case agents.Output:
		f.said += one.Text + "\n"
		f.said = f.said[max(len(f.said)-lastWords, 0):]
		return entry(EntryOutput, one.Text)
	case agents.Tooling:
		return entry(EntryTool, f.uses(one))
	case agents.Waiting:
		return entry(EntryQuestion, one.Text)
	case agents.Used:
		return entry(EntryLog, countOf(one.TokensIn)+" tokens in, "+countOf(one.TokensOut)+" out")
	case agents.Ended:
		clear(f.running)
		if f.cause = one.Cause; one.Cause != agents.None && one.Cause != agents.Cancelled {
			f.said, f.failed = f.said+one.Text+"\n", one.Text
			return entry(EntryFailure, cmp.Or(one.Text, "The agent failed, and does not say why"))
		}
	}
	return nil
}

// uses is the name of a tool when the agent starts to use it, and nothing at its end. Some only have an end.
func (f *Follower) uses(one *agents.Event) string {
	switch {
	case one.State != agents.Ended:
		f.running[one.Name]++
	case f.running[one.Name] > 0:
		f.running[one.Name]--
		return ""
	}
	return cmp.Or(one.Name, "a tool")
}

func countOf(tokens *int64) string {
	if tokens == nil {
		return "unknown"
	}
	return fmt.Sprint(*tokens)
}

// follows reads what the loop does, or what spl says in its place about a stage.
func (f *Follower) follows(event session.Event) []Entry {
	line := event.Loop
	f.heard = true
	text := strings.TrimPrefix(line.Text, "ralph: ")
	kind := EntryLog
	switch line.Kind {
	case loop.Result, loop.Usage:
		f.result = line
		return nil // the ending has it
	case loop.Session:
		f.last, f.agent, f.begun, f.named = f.agent || !f.begun, false, true, true
		f.said, f.failed, f.cause, f.printed = "", "", "", nil
		clear(f.running)
		kind, text = EntrySession, strings.TrimPrefix(text, "== ")
	case loop.Red:
		if kind = EntryRed; !line.Valid {
			kind = EntryFailure
		}
	case loop.Accepted, loop.Finished:
		kind = EntryAccepted
	case loop.Warning:
		kind, text = EntryWarning, strings.TrimPrefix(text, "warning: ")
	}
	before := f.held // nobody else said that in the meantime
	f.held = nil
	return append(before, entryOf(event, kind, text))
}

// prints takes a line of the adapter, or of anything in a loop. It waits until it is clear that nothing else says it.
func (f *Follower) prints(event session.Event) []Entry {
	if f.session.IsLoop() {
		switch kind := loop.Read(*event.Printed).Kind; {
		case kind == loop.Other:
		case !f.heard:
			f.begun = f.begun || kind == loop.Session
		case kind == loop.Session && !f.named: // an adapter can print the same
		case kind == loop.Session:
			before := f.held // the event of the session came before its line
			f.held, f.printed, f.named = nil, nil, false
			if f.last {
				return nil
			}
			return before
		default:
			return nil
		}
	}
	entry := entryOf(event, EntryPrinted, *event.Printed)
	if f.agent || f.session.IsLoop() && !f.begun { // before the first session it can be a long list of tests
		f.printed = append(f.printed, entry)
		f.printed = f.printed[max(len(f.printed)-lastLines, 0):]
		return nil
	}
	if len(f.held) == 0 {
		f.since = time.Now()
	}
	f.held = append(f.held, entry)
	return nil
}

// hasSaid says if the agent said a line that the adapter printed. An adapter can have its name before the reason of a
// failure.
func (f *Follower) hasSaid(line string) bool {
	return strings.Contains(f.said, line) || f.failed != "" && strings.Contains(line, Visible(f.failed))
}

// unsaid has what the adapter printed and the agent did not say, if there can be a reason for a failure in it.
func (f *Follower) unsaid(event session.Event) []Entry {
	entries := f.held
	f.held = nil
	if event.End.Code == 0 || event.End.Stopped {
		return entries
	}
	for _, entry := range f.printed {
		if !slices.ContainsFunc(entry.Lines, f.hasSaid) {
			entries = append(entries, entry)
		}
	}
	return entries
}

// ends says how the session ended. What the loop says counts more than what spl asked for, because a session can end by
// itself right before it is stopped.
func (f *Follower) ends(ctx context.Context, end session.End) *Ending {
	ending := &Ending{Outcome: unknownOutcome, Missed: end.Missed, Problem: end.Problem}
	how := workflow.Ended{Feature: f.feature, Loop: f.session.IsLoop(), Task: f.task, Stage: f.stage, Cause: string(f.cause)}
	switch {
	case f.result != nil:
		ending.Outcome, how.Task, how.Stage, how.Reason = string(f.result.Outcome), f.result.Task, f.result.Stage, f.result.Reason
		if f.result.Kind == loop.Usage {
			ending.Outcome = string(store.RunUsage)
		}
		ending.Text = strings.TrimPrefix(f.result.Text, "ralph: ")
	case end.Stopped:
		ending.Outcome, how.Reason = string(store.RunCancelled), "interrupted"
	case end.Code == 0 && !how.Loop:
		ending.Outcome, ending.Text = string(store.RunDone), f.what(how)+" ended"
	default:
		ending.Text = fmt.Sprintf("%s ended (exit %d), and spl does not know more", f.what(how), end.Code)
	}
	if ending.Outcome == string(store.RunCancelled) {
		ending.Text = strings.TrimSpace("CANCELLED "+strings.TrimSpace(how.Task+" "+how.Stage)) + ": " + how.Reason
	}
	ending.Text = Visible(ending.Text)
	how.Outcome = ending.Outcome
	f.how = how
	ending.Steps = f.steps(ctx)
	return ending
}

// steps are what to do now. They can have the names of files, which can be anything.
func (f *Follower) steps(ctx context.Context) (steps []string) {
	root, err := rootOf(ctx, f.directory)
	if err != nil {
		return nil
	}
	service, secrets := workflow.Service{Root: root}, redact.New(os.Environ())
	for _, step := range service.Recovery(ctx, f.how) {
		steps = append(steps, Visible(secrets.Text(step)))
	}
	return steps
}

// Again is the ending with the steps as they are now, because what a killed loop left can go on for a while. It is nil
// while the session runs.
func (f *Follower) Again(ctx context.Context) *Ending {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.ending == nil {
		return nil
	}
	again := *f.ending
	again.Steps = f.steps(ctx)
	f.ending = &again
	return f.ending
}

func (f *Follower) what(how workflow.Ended) string {
	if how.Loop {
		return "The loop"
	}
	return cmp.Or(how.Stage, "The session")
}
