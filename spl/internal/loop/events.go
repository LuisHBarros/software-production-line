package loop

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

const (
	// eventsVariable is the file that the loop appends its events to, one line of JSON for each. An older loop
	// does not know it.
	eventsVariable = "PL_EVENTS_FILE"

	// eventsVersion is the version of the events that spl knows. A new field does not change it.
	eventsVersion = 1
)

// loopEvent is a line that the loop wrote. A field is empty if the event does not have it.
type loopEvent struct {
	Version  int    `json:"v"`
	Name     string `json:"event"`
	Task     string `json:"task"`
	Stage    string `json:"stage"`
	SHA      string `json:"sha"`
	Valid    bool   `json:"valid"`
	Reason   string `json:"reason"`
	Evidence string `json:"evidence"`
	Outcome  string `json:"outcome"`
	Text     string `json:"text"`
}

// The forms of the fields that are stored as they are. Any other text goes through the redaction.
var (
	taskForm  = regexp.MustCompile(`^(T|FIX-)[0-9]+$`)
	stageForm = regexp.MustCompile(`^[0-9]+-[a-z-]+$`)
	shaForm   = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

// readEvent reads a line, and is false if it is no event of the version that spl knows.
func readEvent(line string) (loopEvent, bool) {
	var e loopEvent
	err := json.Unmarshal([]byte(line), &e)
	return e, err == nil && e.Version == eventsVersion && e.Name != ""
}

// ofASession says if the event names a session and the commit where it is.
func (e loopEvent) ofASession() bool {
	return taskForm.MatchString(e.Task) && stageForm.MatchString(e.Stage) && shaForm.MatchString(e.SHA)
}

// line is what a person sees of the event, in the words that the loop prints if it prints it. It is false if
// spl does not know the event.
func (e loopEvent) line() (Line, bool) {
	line := Line{Task: e.Task, Stage: e.Stage}
	switch e.Name {
	case "start":
		return Line{}, true // the run has it
	case "session":
		line.Kind, line.Text = Session, "== "+e.Task+" "+e.Stage
		return line, e.ofASession()
	case "red":
		line.Kind, line.Valid, line.Reason, line.Evidence = Red, e.Valid, e.Reason, e.Evidence
		verdict := "red is not valid"
		if e.Valid {
			verdict = "red is valid"
		}
		line.Text = fmt.Sprintf("%s%s: %s: %s", name, e.Task, verdict, e.Evidence)
		return line, taskForm.MatchString(e.Task)
	case "accepted":
		line.Kind, line.Text = Accepted, fmt.Sprintf("%s %s at %s", e.Task, e.Stage, e.SHA)
		return line, e.ofASession()
	case "warning":
		return Line{Kind: Warning, Text: name + "warning: " + e.Text}, true
	case "end":
		return e.result()
	}
	return Line{}, false
}

// result is the line of the event end. It is false if the outcome is none that spl knows, or the commit is no commit.
func (e loopEvent) result() (Line, bool) {
	if e.SHA != "" && !shaForm.MatchString(e.SHA) {
		return Line{}, false
	}
	line := Line{Kind: Result, Task: e.Task, Stage: e.Stage, Outcome: store.RunOutcome(e.Outcome)}
	switch line.Outcome {
	case store.RunDone, store.RunLimit:
		line.Text = name + e.Outcome + ": " + e.Reason
	case store.RunFailed, store.RunCancelled:
		where := "before the first session"
		if e.Stage != "" {
			where = e.Task + " " + e.Stage
		} else if e.Task != "" {
			where = "before " + e.Task
		}
		line.Text, line.Reason = name+"FAILED "+where+": "+e.Reason, e.Reason
	case store.RunUsage:
		line.Kind, line.Text = Usage, name+e.Reason
	default:
		return Line{}, false
	}
	return line, true
}

// eventsFile gets the events of one run.
type eventsFile struct {
	path   string
	file   *os.File
	buffer []byte
	rest   []byte // the start of a line whose end is not there yet
	broken bool   // nothing more is read
}

func newEventsFile(directory string) (*eventsFile, error) {
	path, err := privateFile(directory, "events")
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		os.RemoveAll(filepath.Dir(path))
		return nil, err
	}
	return &eventsFile{path: path, file: file, buffer: make([]byte, 32<<10)}, nil
}

// remove ends the use of the file.
func (f *eventsFile) remove() {
	if f != nil {
		f.file.Close()
		os.RemoveAll(filepath.Dir(f.path))
	}
}

// environment is the one of the loop, with the file. Without one nobody writes events, also not to a file of
// somebody else.
func (f *eventsFile) environment(variables []string) []string {
	variables = slices.DeleteFunc(variables, func(entry string) bool { return strings.HasPrefix(entry, eventsVariable+"=") })
	if f == nil {
		return variables
	}
	return append(variables, eventsVariable+"="+f.path)
}

// next has the lines that came since the last time. A line without an end is not complete, and waits.
func (f *eventsFile) next() (lines []string) {
	for !f.broken {
		// An error is like the end of the file: then the end of the run is missing.
		n, _ := f.file.Read(f.buffer)
		if n == 0 {
			break
		}
		piece := f.buffer[:n]
		for {
			line, rest, whole := bytes.Cut(piece, []byte("\n"))
			f.rest = append(f.rest, line...)
			if !whole {
				break
			}
			lines = append(lines, string(f.rest))
			f.rest, piece = f.rest[:0], rest
		}
		f.broken = len(f.rest) > longest // the loop writes no such line
	}
	return lines
}
