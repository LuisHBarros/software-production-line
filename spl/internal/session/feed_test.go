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

// The first lines of an agent can be there before spl knows that the loop has started its session. A line that was cut
// by a full disk, and one of a newer version, say nothing.
func TestALineIsAboutTheSessionThatWroteIt(t *testing.T) {
	file, err := store.NewPrivateFile(t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Remove()
	one := newSession(nil, redact.New(nil))
	feed := newFeed(one, file)
	writes := func(lines ...string) {
		t.Helper()
		to, err := os.OpenFile(file.Path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer to.Close()
		for _, line := range lines {
			fmt.Fprintln(to, line)
		}
	}
	hears := func(kind loop.Kind, stage string) {
		feed.hears(time.Now(), loop.Line{Kind: kind, Task: "T01", Stage: stage})
	}
	begin, done := `{"v":1,"event":"started"}`, `{"v":1,"event":"ended","cause":"none"}`

	hears(loop.Warning, "")
	writes(begin)
	feed.passes()
	hears(loop.Session, "2-test")
	feed.passes()
	writes(`{"v":1,"event":"output","te`, `{"v":2,"event":"output"}`, `{"v":1,"event":"something new"}`, done, begin)
	hears(loop.Red, "")
	hears(loop.Accepted, "2-test")
	feed.passes()
	writes(done)
	feed.passes()
	hears(loop.Session, "3-build")
	writes(begin)
	feed.passes()
	feed.agents(true)

	var got []string
	events, _ := one.Next(t.Context(), 0)
	for _, event := range events {
		if event.Loop != nil {
			got = append(got, event.Stage+" "+string(event.Loop.Kind))
		} else {
			got = append(got, event.Stage+" "+event.Agent.Event)
		}
	}
	want := " warning,2-test session,2-test started,2-test ended,2-test red,2-test accepted,3-build session,3-build started,3-build ended,3-build started"
	if strings.Join(got, ",") != want {
		t.Errorf("the events are\n%s\nwant\n%s", strings.Join(got, ","), want)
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
