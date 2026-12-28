package app

import (
	"context"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/session"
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
	EntryLog      EntryKind = "log"     // anything else that the loop says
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

// Follower turns the events of a session into the entries of a log. One goroutine at a time can use it.
type Follower struct{}

// Follow follows a session from its start on. The feature is its directory from the root of the project, or empty.
func Follow(directory, feature string, one *Session) *Follower { return &Follower{} }

// Next waits until something happens. The ending comes with the last entries, and after it there is nothing more.
func (f *Follower) Next(ctx context.Context) ([]Entry, *Ending) { return nil, nil }
