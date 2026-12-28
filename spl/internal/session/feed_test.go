package session

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// watched is the feed of a loop, and what its tests do with it.
type watched struct {
	*testing.T
	*feed
}

func newWatched(t *testing.T, recorded bool) watched {
	t.Helper()
	file, err := store.NewPrivateFile(t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(file.Remove)
	return watched{t, newFeed(newSession(nil, redact.New(nil)), file, recorded)}
}

// writes adds lines as agents do.
func (w watched) writes(lines ...string) {
	w.Helper()
	to, err := os.OpenFile(w.file.Path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		w.Fatal(err)
	}
	defer to.Close()
	for _, line := range lines {
		fmt.Fprintln(to, line)
	}
}

func (w watched) says(kind loop.Kind, stage string) {
	w.hears(time.Now(), loop.Line{Kind: kind, Task: "T01", Stage: stage})
}

// expect checks the events so far, each with its stage.
func (w watched) expect(want string) {
	w.Helper()
	var got []string
	for _, event := range w.session.events {
		if event.Loop != nil {
			got = append(got, event.Stage+" "+string(event.Loop.Kind))
		} else {
			got = append(got, event.Stage+" "+event.Agent.Event)
		}
	}
	if strings.Join(got, ",") != want {
		w.Errorf("the events are\n%s\nwant\n%s", strings.Join(got, ","), want)
	}
}

const (
	begin = `{"v":1,"event":"started"}`
	done  = `{"v":1,"event":"ended","cause":"none"}`
)

// of is a line of an adapter that names its session.
func of(stage, line string) string {
	return strings.Replace(line, `,"event"`, `,"task":"T01","stage":"`+stage+`","event"`, 1)
}

// The first lines of an agent can be there before spl knows that the loop has started its session. A line that was cut
// by a full disk, and one of a newer version, say nothing.
func TestALineIsAboutTheSessionThatWroteIt(t *testing.T) {
	w := newWatched(t, true)
	w.says(loop.Warning, "")
	w.writes(begin)
	w.passes()
	w.says(loop.Session, "2-test")
	w.passes()
	w.writes(`{"v":1,"event":"output","te`, `{"v":2,"event":"output"}`, `{"v":1,"event":"something new"}`, done, begin)
	w.says(loop.Red, "")
	w.says(loop.Accepted, "2-test")
	w.passes()
	w.writes(done)
	w.passes()
	w.says(loop.Session, "3-build")
	w.writes(begin)
	w.passes()
	w.agents(true)
	w.expect(" warning,2-test session,2-test started,2-test ended,2-test red,2-test accepted,3-build session,3-build started,3-build ended,3-build started")
}

// The tool of a session can have no events. Then there is no end after which the next ones are of another session.
func TestTheNextSessionNamesItself(t *testing.T) {
	w := newWatched(t, true)
	w.says(loop.Session, "2-test")
	w.passes()
	w.writes(of("3-build", begin))
	w.passes()
	w.expect("2-test session")
	w.says(loop.Accepted, "2-test")
	w.says(loop.Session, "3-build")
	w.passes()
	w.writes(of("2-test", begin), of("3-build", done)) // something of the first one is late
	w.passes()
	w.expect("2-test session,2-test accepted,3-build session,3-build started,2-test started,3-build ended")
}

// Nobody waits for ever for what the loop does not say.
func TestTheEventsOfAnAgentDoNotWaitForEver(t *testing.T) {
	for name, one := range map[string]struct {
		recorded bool
		line     string
		want     string
	}{
		"a session that the loop does not name": {true, of("3-build", begin), "3-build started"},
		"nobody names it":                       {true, begin, " started"},
		"no record":                             {false, of("3-build", begin), "3-build started"},
		"no record, and nobody names it":        {false, begin, " started"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWatched(t, one.recorded)
			w.writes(one.line)
			w.passes()
			if one.recorded {
				w.expect("")
				w.patience = 0
				w.passes()
			}
			w.expect(one.want)
		})
	}
}

// The writer that hides secrets holds lines back. They still are of the session that printed them.
func TestAPrintedLineIsOfItsSession(t *testing.T) {
	w := newWatched(t, true)
	w.session.secrets = redact.New([]string{"BILL_TOKEN=one\ntwo\nthree"})
	w.says(loop.Session, "2-test")
	w.prints("the last word")
	w.prints("one")
	w.says(loop.Session, "3-build")
	w.prints("the first word")
	w.prints(strings.Repeat("x", longestLine+1))
	w.passes()
	w.passes() // nothing came, so nothing is held back
	var got []string
	for _, event := range w.session.events {
		if event.Printed != nil {
			got = append(got, event.Stage+": "+*event.Printed)
		}
	}
	want := fmt.Sprintf("2-test: the last word|2-test: one|3-build: the first word|3-build: [a line of %d bytes is left out]", longestLine+1)
	if strings.Join(got, "|") != want {
		t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "|"), want)
	}
}

// printed are the last lines of the loop that are events.
func (w watched) printed(last int) string {
	var lines []string
	for _, event := range w.session.events {
		if event.Printed != nil {
			lines = append(lines, event.Stage+": "+*event.Printed)
		}
	}
	return strings.Join(lines[max(len(lines)-last, 0):], "|")
}

// An adapter can print without an end, and faster than spl reads. The lines after a gap could be the rest of a private key.
func TestTooManyLines(t *testing.T) {
	w := newWatched(t, true)
	w.says(loop.Session, "2-test")
	const fit = most/(aboutALine+1) - 2
	for range fit {
		w.prints("x")
	}
	w.prints("-----BEGIN PRIVATE KEY-----")
	for range 10 {
		w.prints("the rest of it")
	}
	if len(w.lines) > fit+3 {
		t.Errorf("%d lines wait, want at most %d", len(w.lines), fit+3)
	}
	w.passes()
	w.prints("the rest of it, later")
	w.passes()
	if text := w.printed(5); strings.Contains(text, "the rest of it") || !strings.Contains(text, "2-test: "+tooFast) {
		t.Errorf("the last lines are %s", text)
	}
	w.says(loop.Session, "3-build")
	w.prints("another one")
	w.passes()
	w.passes()
	if got, want := w.printed(2), "2-test: [11 lines are left out]|3-build: another one"; got != want {
		t.Errorf("the last lines are %s, want %s", got, want)
	}

	for range fit + 5 {
		w.prints("x")
	}
	go w.run()
	w.finish()
	if got, want := w.printed(2), "3-build: "+tooFast+"|3-build: [3 lines are left out]"; got != want {
		t.Errorf("at the end the last lines are %s, want %s", got, want)
	}
}

// Whoever comes too late for the first events learns how many are gone.
func TestASessionKeepsOnlySoManyEvents(t *testing.T) {
	one := newSession(&Stage{}, redact.New(nil))
	text := strings.Repeat("x", 1<<20)
	const more = 10
	for range most>>20 + more {
		one.add(Event{Printed: &text})
	}
	events, now := one.Next(t.Context(), 0)
	if len(events) == 0 {
		t.Fatal("there are no events")
	}
	if now != most>>20+more || events[0].Missed < more || events[0].Missed+len(events)-1 != now || one.size > most {
		t.Errorf("there are %d events with %d bytes, the first says that %d are gone, and it is now %d",
			len(events), one.size, events[0].Missed, now)
	}
	if events, _ := one.Next(t.Context(), now-1); len(events) != 1 || events[0].Missed != 0 {
		t.Errorf("one that has seen the others gets %d events", len(events))
	}
}

// Once the adapter is reaped, its ID and its group can belong to something else.
func TestNoSignalAfterTheEnd(t *testing.T) {
	stranger := exec.Command("/bin/sleep", "60")
	stranger.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := stranger.Start(); err != nil {
		t.Fatal(err)
	}
	process := &stageProcess{cmd: stranger, mark: newMark(), reaped: true}
	process.signal(syscall.SIGKILL)
	if err := process.mark.clean(0); err != nil {
		t.Error(err)
	}
	stranger.Process.Signal(syscall.SIGTERM)
	stranger.Wait()
	if state := stranger.ProcessState.Sys().(syscall.WaitStatus); state.Signal() != syscall.SIGTERM {
		t.Errorf("it ended with %v", state.Signal())
	}
}
