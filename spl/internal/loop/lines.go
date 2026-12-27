package loop

import (
	"regexp"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// Kind says what a line of the output is.
type Kind string

const (
	Other    Kind = ""         // what a session, a check or a test prints
	Session  Kind = "session"  // a session starts
	Red      Kind = "red"      // the verdict on the tests of a task
	Warning  Kind = "warning"  // something that a person should look at
	Finished Kind = "finished" // a task that was accepted
	Accepted Kind = "accepted" // a session that was accepted. Only an event says so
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
	Reason   string // of a failure, and of Red if an event says it
}

const (
	// name comes before every line of the loop but the one of a session.
	name = "ralph: "

	// interrupted is the reason of a loop that got Ctrl+C or a signal.
	interrupted = "interrupted"

	// noResult is the reason of a session whose loop was killed. It can have gone on alone.
	noResult = "no result line"
)

// The known lines. In scripts/, run_session prints the first, judge_red the second, and end the others.
var (
	sessionLine  = regexp.MustCompile(`== ((?:T|FIX-)[0-9]+) ([0-9]+-[a-z-]+)$`)
	redLine      = regexp.MustCompile(`^ralph: ((?:T|FIX-)[0-9]+): red is (not )?valid: (.+)$`)
	finishedLine = regexp.MustCompile(`^ralph: finished ((?:T|FIX-)[0-9]+): `)
	resultLine   = regexp.MustCompile(`^ralph: (DONE|LIMIT|FAILED)(?:: | (?:((?:T|FIX-)[0-9]+) ([0-9]+-[a-z-]+)|before [^:]+): )(.*)$`)
)

// Read reads one line of the output, without its end. The words of the loop can come after a text
// that a session or a check did not end with a line break.
func Read(text string) Line {
	words := text
	if !strings.HasPrefix(text, name) {
		if at := sessionLine.FindStringSubmatchIndex(text); at != nil {
			return Line{Kind: Session, Text: text[at[0]:], Task: text[at[2]:at[3]], Stage: text[at[4]:at[5]]}
		}
		words = text[max(0, strings.LastIndex(text, name)):]
	}
	line := Line{Text: words}
	if match := redLine.FindStringSubmatch(words); match != nil {
		line.Kind, line.Task, line.Valid, line.Evidence = Red, match[1], match[2] == "", match[3]
	} else if match := finishedLine.FindStringSubmatch(words); match != nil {
		line.Kind, line.Task = Finished, match[1]
	} else if match := resultLine.FindStringSubmatch(words); match != nil {
		line.Kind, line.Outcome, line.Task, line.Stage = Result, store.RunOutcome(match[1]), match[2], match[3]
		if line.Outcome == store.RunFailed {
			line.Reason = match[4]
		}
		if line.Reason == interrupted {
			line.Outcome = store.RunCancelled
		}
	} else if strings.HasPrefix(words, name+"warning: ") {
		line.Kind = Warning
	} else if strings.HasPrefix(text, name) {
		line.Kind = Log
	} else {
		return Line{}
	}
	return line
}
