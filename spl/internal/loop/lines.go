package loop

import "github.com/LuisHBarros/software-production-line/spl/internal/store"

// Kind says what a line of the output is.
type Kind string

const (
	Other    Kind = ""        // what a session, a check or a test prints
	Session  Kind = "session" // a session starts
	Red      Kind = "red"     // the verdict on the tests of a task
	Warning  Kind = "warning"
	Finished Kind = "finished" // a task that was accepted
	Result   Kind = "result"   // how the loop ended
	Usage    Kind = "usage"    // what is wrong with the arguments
	Log      Kind = "log"      // a line of the loop that is none of these
)

// Line is what a line of the output says. A field is empty if the line does not have it.
type Line struct {
	Kind     Kind
	Text     string // the words of the loop
	Task     string
	Stage    string
	Valid    bool   // of Red
	Evidence string // of Red: the path that the loop prints
	Outcome  store.RunOutcome
	Reason   string // of a failure
}

// Read reads one line of the output, without its end.
func Read(text string) Line { return Line{Kind: "not written yet"} }
