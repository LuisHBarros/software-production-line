package session_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// watcher writes down what it is told.
type watcher struct {
	*testing.T
	root   string
	usage  string // a file for the adapter
	refuse error

	mutex sync.Mutex
	told  []string
}

func newWatcher(t *testing.T, root string) *watcher {
	t.Helper()
	return &watcher{T: t, root: root, usage: filepath.Join(t.TempDir(), "usage")}
}

func (w *watcher) tell(format string, args ...any) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.told = append(w.told, fmt.Sprintf(format, args...))
}

// held says if the worktree is locked now.
func (w *watcher) held() bool {
	var other session.Service
	one, err := other.Start(session.Stage{Root: w.root, Stage: workflow.Review, Adapter: "/bin/true"})
	if err == nil {
		one.Wait()
	}
	return errors.Is(err, session.ErrBusy)
}

func (w *watcher) Begin() ([]string, error) {
	w.tell("begin, held %t", w.held())
	return []string{"PL_USAGE_FILE=" + w.usage}, w.refuse
}

func (w *watcher) Started(at time.Time, err error) []loop.Line {
	w.tell("started, error %t", err != nil)
	return []loop.Line{{Kind: loop.Session, Stage: workflow.Review, Text: "== 4-review"}}
}

func (w *watcher) Hears(event session.Event) {
	switch {
	case event.Printed != nil:
		w.tell("printed %s", *event.Printed)
	case event.Agent != nil && event.Agent.Event == agents.Ended:
		w.tell("ended")
	case event.Loop != nil || event.End != nil:
		w.tell("a line that nobody has to hear")
	}
}

func (w *watcher) End(end session.End) ([]loop.Line, session.End) {
	w.tell("end with %d, stopped %t, timed out %t, held %t", end.Code, end.Stopped, end.TimedOut, w.held())
	end.Failed = errors.New("no")
	return []loop.Line{{Kind: loop.Result, Stage: workflow.Review, Outcome: store.RunFailed, Reason: "no"}}, end
}

// expect compares what it was told. What the adapter prints and what the agent says come in any order.
func (w *watcher) expect(lines ...string) {
	w.Helper()
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if len(w.told) > 3 {
		slices.Sort(w.told[2 : len(w.told)-1])
	}
	expect(w.T, "what the watcher was told", strings.Join(w.told, "\n"), strings.Join(lines, "\n"))
	w.told = nil
}

// It has the worktree for itself, from before the session until every process is gone.
func TestAWatcherSeesTheWholeSession(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Leaves: true})
	w := newWatcher(t, root)
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Message: text, Adapter: agent.Adapter(t, "first"), Watcher: w})
	events := all(t, one)
	w.expect("begin, held true", "started, error false", "ended", "printed 4-review is done.", "end with 0, stopped false, timed out false, held true")
	lines := strings.Split(told(events), "\n")
	expect(t, "the first event", lines[0], "4-review loop session 4-review")
	expect(t, "the last events", lines[len(lines)-2:], []string{"4-review loop result 4-review FAILED", "4-review ends with 0, stopped false"})
	if end := one.Wait(); end.Failed == nil || end.Failed.Error() != "no" {
		t.Errorf("the end is %+v", end)
	}
	expectFree(t, root)
}

func TestTheVariablesOfAWatcher(t *testing.T) {
	root, _ := simulated(t)
	w := newWatcher(t, root)
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, `echo "$PL_USAGE_FILE"`), Watcher: w})
	expect(t, "what the adapter gets", printed(all(t, one)), w.usage)
}

func TestAWatcherOfASessionThatDoesNotStart(t *testing.T) {
	root, _ := simulated(t)
	var service session.Service
	w := newWatcher(t, root)
	w.refuse = errors.New("not now")
	file := filepath.Join(t.TempDir(), "started")
	if _, err := service.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "touch '"+file+"'"), Watcher: w}); !errors.Is(err, w.refuse) {
		t.Errorf("the error is %v", err)
	}
	w.expect("begin, held true")
	w.refuse = nil
	if _, err := service.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: "/none", Watcher: w}); err == nil {
		t.Error("an adapter that is not there started")
	}
	w.expect("begin, held true", "started, error true")
	expectFree(t, root)
}

// The time is over for all of its processes. Who stops a session later does not change why it ended.
func TestASessionThatTakesTooLong(t *testing.T) {
	root, _ := simulated(t)
	w := newWatcher(t, root)
	file := filepath.Join(t.TempDir(), "id")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "sleep 60 & echo $! >'"+file+"'; wait"),
		Watcher: w, Timeout: time.Second})
	id := numberIn(t, file)
	end := one.Wait()
	must(t, one.Stop())
	if !end.TimedOut || end.Stopped || end.Code != 128+int(syscall.SIGTERM) {
		t.Errorf("the end is %+v", end)
	}
	expectGone(t, id)

	quick := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "exit 3"), Timeout: time.Minute})
	expect(t, "the end of a quick one", quick.Wait(), session.End{Code: 3})
}

// The watcher of a turn is for that one alone.
func TestTheNextTurnHasNoWatcher(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Asks: "Which?"})
	w := newWatcher(t, root)
	var service session.Service
	first := stage(t, &service, session.Stage{Root: root, Stage: workflow.Plan, Message: text, Adapter: agent.Adapter(t, "first"), Conversation: true, Watcher: w})
	first.Wait()
	w.expect("begin, held true", "started, error false", "ended", "printed Which?", "end with 0, stopped false, timed out false, held true")
	second, err := service.Answer(first, "This one.")
	must(t, err)
	second.Wait()
	w.expect()
}
