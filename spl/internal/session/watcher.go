package session

import (
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
)

// Watcher checks and records a stage. The service calls it while the stage holds the worktree, so nothing else of spl or
// of the loop changes something there from Begin to End. A line is what the loop would say about its session, and every
// listener gets it.
type Watcher interface {
	// Begin comes before the adapter starts. The variables are for the adapter, like NAME=value. After an error nothing
	// starts, and nothing else is called.
	Begin() (variables []string, err error)
	// Started says that the adapter runs now or, with an error, that it could not start. Then nothing else is called.
	Started(at time.Time, err error) []loop.Line
	// Hears gets each event of the session but the lines above and the last one. It must not take long, and must not ask
	// the session for anything.
	Hears(event Event)
	// End comes once the processes are gone. It returns the last event with what it knows more.
	End(end End) ([]loop.Line, End)
}
