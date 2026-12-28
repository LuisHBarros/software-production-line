package session_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

const (
	tips = ".production-line/features/tips" // the feature of the Go fixture
	text = "Feature directory: " + tips + "\n"

	// What the loop says about another session.
	refused = "ralph: FAILED before the first session: another loop or its session is still running"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%v\nwant:\n%v", name, got, want)
	}
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func ralph(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs("../../../scripts/ralph.sh")
	must(t, err)
	return path
}

// simulated is the Go fixture with an agent that follows these steps.
func simulated(t *testing.T, steps ...testagent.Step) (root string, agent testagent.Agent) {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return testrepo.New(t, "go"), testagent.Install(t, program, testagent.Script{Fixture: "go", Steps: steps, Limit: 60})
}

// scripted is an adapter that runs this Bash.
func scripted(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent.sh")
	must(t, os.WriteFile(path, []byte("#!/usr/bin/env bash\n"+script+"\n"), 0o755))
	return path
}

func turns(t *testing.T, agent testagent.Agent) []testagent.Turn {
	t.Helper()
	found, err := agent.Turns()
	must(t, err)
	return found
}

// stage starts a session that ends with the test at the latest.
func stage(t *testing.T, service *session.Service, one session.Stage) *session.Session {
	t.Helper()
	started, err := service.Start(one)
	must(t, err)
	t.Cleanup(func() { started.Stop() })
	return started
}

// all are the events of a session until its end.
func all(t *testing.T, one *session.Session) (found []session.Event) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for seen := 0; ; {
		var events []session.Event
		if events, seen = one.Next(ctx, seen); len(events) == 0 {
			must(t, ctx.Err())
			return found
		}
		found = append(found, events...)
	}
}

// until waits for an event of a session.
func until(t *testing.T, one *session.Session, is func(event session.Event) bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for seen := 0; ; {
		var events []session.Event
		if events, seen = one.Next(ctx, seen); len(events) == 0 {
			t.Fatal("the session ended without the event")
		}
		for _, event := range events {
			if is(event) {
				return
			}
		}
	}
}

func started(event session.Event) bool {
	return event.Agent != nil && event.Agent.Event == agents.Started
}

// told has the events in a few words, with the session that each is about. What was printed is left out.
func told(events []session.Event) string {
	var lines []string
	for _, event := range events {
		line := strings.TrimSpace(event.Task + " " + event.Stage)
		switch {
		case event.Agent != nil:
			line += strings.TrimRight(" agent "+event.Agent.Event+" "+event.Agent.State+string(event.Agent.Cause), " ")
		case event.Loop != nil:
			line += " loop " + string(event.Loop.Kind) + " " + event.Loop.Task + " " + event.Loop.Stage + " " + string(event.Loop.Outcome)
		case event.End != nil:
			line += fmt.Sprintf(" ends with %d, stopped %t", event.End.Code, event.End.Stopped)
		case event.Missed > 0:
			line += fmt.Sprintf(" missed %d", event.Missed)
		default:
			continue
		}
		lines = append(lines, strings.TrimSpace(strings.Join(strings.Fields(line), " ")))
	}
	return strings.Join(lines, "\n")
}

func printed(events []session.Event) string {
	var lines []string
	for _, event := range events {
		if event.Printed != nil {
			lines = append(lines, *event.Printed)
		}
	}
	return strings.Join(lines, "\n")
}

// runs says if a process is still there. One that only waits to be reaped is not.
func runs(id int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", id))
	if err != nil {
		return false
	}
	return !bytes.HasPrefix(stat[bytes.LastIndexByte(stat, ')')+1:], []byte(" Z"))
}

func expectGone(t *testing.T, id int) {
	t.Helper()
	if id == 0 {
		t.Error("there was no process")
	} else if runs(id) {
		t.Errorf("the process %d still runs", id)
		syscall.Kill(id, syscall.SIGKILL)
	}
}

// numberIn waits until a program has written its ID to a file.
func numberIn(t *testing.T, file string) int {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		text, _ := os.ReadFile(file)
		if number, err := strconv.Atoi(strings.TrimSpace(string(text))); err == nil && strings.HasSuffix(string(text), "\n") {
			return number
		}
	}
	t.Fatalf("there is no number in %s", file)
	return 0
}

// expectFree checks that nobody holds the lock of the loop, and that no file of the session is left.
func expectFree(t *testing.T, root string) {
	t.Helper()
	file, err := os.Open(filepath.Join(root, ".git", "production-line.lock"))
	must(t, err)
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("the lock is not free: %v", err)
	}
	left, err := filepath.Glob(filepath.Join(root, ".git", "spl", "*-*"))
	must(t, err)
	expect(t, "the files of the session", left, []string(nil))
}

// expectNext checks that the next session starts at once.
func expectNext(t *testing.T, service *session.Service, root string) {
	t.Helper()
	stage(t, service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "")}).Wait()
}

const reviewed = `4-review agent started
4-review agent tool started
4-review agent tool ended
4-review agent output
4-review agent usage
4-review agent ended none
4-review ends with 0, stopped false`

func TestEveryListenerGetsTheSameEvents(t *testing.T) {
	root, agent := simulated(t)
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Message: text, Commands: "go test\nmake",
		Adapter: agent.Adapter(t, "first"), Model: "large", Effort: "high", Args: []string{"--verbose"}})

	var listeners sync.WaitGroup
	heard := make([][]session.Event, 2)
	listeners.Go(func() { heard[0] = all(t, one) })
	listeners.Go(func() { // one that takes its time
		for seen, events := 0, []session.Event(nil); ; time.Sleep(200 * time.Millisecond) {
			if events, seen = one.Next(t.Context(), seen); len(events) == 0 {
				return
			}
			heard[1] = append(heard[1], events...)
		}
	})
	listeners.Go(func() { // and one that goes away while it waits
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if events, now := one.Next(ctx, 1000); events != nil || now != 1000 {
			t.Errorf("without a listener there are %d events, now at %d", len(events), now)
		}
	})
	listeners.Wait()

	expect(t, "the events", told(heard[0]), reviewed)
	expect(t, "the output", printed(heard[0]), "4-review is done.")
	expect(t, "what the second one got", heard[1], heard[0])
	expect(t, "what one gets that comes later", all(t, one), heard[0])
	expect(t, "the end", one.Wait(), session.End{})
	expect(t, "a stop after the end", one.Stop(), nil)
	expect(t, "the end after it", one.Wait(), session.End{})
	expectFree(t, root)

	turn := turns(t, agent)[0]
	expect(t, "the route", []string{turn.Tool, turn.Model, turn.Effort, turn.Interactive}, []string{"first", "large", "high", ""})
	expect(t, "the arguments", turn.Arguments, []string{"--verbose"})
	expect(t, "the commands", turn.Allowed, []string{"go test", "make"})
	expect(t, "the message", turn.Message, text)
}

func TestAnAnswerGoesOnWithTheConversation(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Asks: "How many?"}, testagent.Step{Hangs: true})
	var service session.Service
	first := stage(t, &service, session.Stage{Root: root, Stage: workflow.Plan, Message: text, Adapter: agent.Adapter(t, "first"),
		Model: "large", Conversation: true})
	events := all(t, first)
	expect(t, "the first turn", told(events), `1-plan agent started
1-plan agent output
1-plan agent waiting
1-plan agent usage
1-plan agent ended none
1-plan ends with 0, stopped false`)

	second, err := service.Answer(first, "Three.\n")
	must(t, err)
	t.Cleanup(func() { second.Stop() })
	until(t, second, started)
	if _, err := service.Answer(second, "Four."); !errors.Is(err, session.ErrBusy) {
		t.Errorf("an answer in the middle of a turn: %v", err)
	}
	must(t, second.Stop())

	third, err := service.Answer(second, "Go on.")
	must(t, err)
	third.Wait()
	var got []string
	for _, turn := range turns(t, agent) {
		got = append(got, strings.Join([]string{turn.Session, turn.Stage, turn.Model, turn.Interactive, strings.TrimSpace(turn.Message)}, " "))
	}
	expect(t, "the turns", got, []string{"first-1 1-plan large turn " + strings.TrimSpace(text), "first-1 1-plan large turn Three.",
		"first-1 1-plan large turn Go on."})
	if _, err := os.Stat(filepath.Join(root, tips, "PLAN.md")); err != nil {
		t.Error(err)
	}
}

func TestWhatTakesNoAnswer(t *testing.T) {
	root := testrepo.New(t, "go")
	var service session.Service
	for want, one := range map[string]session.Stage{
		"no conversation":   {Stage: workflow.Review},
		"did not say which": {Stage: workflow.Plan, Conversation: true},
	} {
		one.Root, one.Adapter = root, scripted(t, "")
		last := stage(t, &service, one)
		last.Wait()
		if _, err := service.Answer(last, "yes"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the error is %v, want one with %q", err, want)
		}
	}
}

// A process can leave the group of its session, and even its variables, but not both.
func TestNothingOfASessionStays(t *testing.T) {
	directory := t.TempDir()
	const child = `sh -c 'trap "" TERM; echo $$ >"$0"; while :; do sleep 0.1; done' `
	const forks = `sh -c 'trap "" TERM; echo $$ >"$0"; while :; do (sleep 0.05 &) ; sleep 0.01; done' `
	for name, start := range map[string]string{
		"in the group":          child,
		"without variables":     "env -i PATH=\"$PATH\" " + child,
		"in another session":    "setsid " + child,
		"of a parent that died": "(setsid " + child,
		"that starts others":    "setsid " + forks,
	} {
		for _, stop := range []bool{true, false} {
			root := testrepo.New(t, "go")
			t.Run(fmt.Sprintf("%s, stop %t", name, stop), func(t *testing.T) {
				t.Parallel()
				endsWithAll(t, root, filepath.Join(directory, strings.ReplaceAll(t.Name(), "/", " ")), start, stop)
			})
		}
	}
}

// endsWithAll runs a session that starts a process, which writes its ID to a file. The session ends by itself or by Stop.
func endsWithAll(t *testing.T, root, file, start string, stop bool) {
	t.Helper()
	line := start + "'" + file + "' &"
	if strings.HasPrefix(start, "(") {
		line += ")"
	}
	line += "\nuntil [[ -s '" + file + "' ]]; do sleep 0.01; done\n"
	if stop {
		line += `trap "" TERM; echo ready; while :; do sleep 0.1; done`
	} else {
		line += "exit 3"
	}
	service := session.Service{StagePatience: 300 * time.Millisecond}
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, line)})
	want := session.End{Code: 3}
	id := numberIn(t, file)
	if stop {
		until(t, one, func(event session.Event) bool { return event.Printed != nil && *event.Printed == "ready" })
		must(t, one.Stop())
		want = session.End{Code: 128 + int(syscall.SIGKILL), Stopped: true}
	}
	expect(t, "the end", one.Wait(), want)
	expectGone(t, id)
	expectFree(t, root)
}

// Everything in the group can end by itself first, as with the time limit of the loop.
func TestStopAsksTheWholeGroup(t *testing.T) {
	// A trap that waits for all processes can ask Bash for one that has ended already, again and again.
	root := testrepo.New(t, "go")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, `trap 'wait $! 2>/dev/null; echo "the adapter too"; exit 7' TERM
bash -c 'exec 2>/dev/null; trap "echo it says goodbye; exit" TERM; echo ready; while :; do sleep 0.05; done' & wait`)})
	until(t, one, func(event session.Event) bool { return event.Printed != nil })
	must(t, one.Stop())
	expect(t, "the output", printed(all(t, one)), "ready\nit says goodbye\nthe adapter too")
	expect(t, "the end", one.Wait(), session.End{Code: 7, Stopped: true})
}

// Nobody finds a process that has left both the group and its variables. It must not keep the session from ending, or the
// next one from starting. The loop has the same limit.
func TestAProcessThatNobodyFindsKeepsNothing(t *testing.T) {
	root := testrepo.New(t, "go")
	file := filepath.Join(t.TempDir(), "id")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, `setsid env -i /bin/sh -c 'echo $$ >"$0"; exec /bin/sleep 60' '`+file+`' &
until [[ -s '`+file+`' ]]; do sleep 0.01; done; echo done`)})
	defer syscall.Kill(numberIn(t, file), syscall.SIGKILL)
	expect(t, "the output", printed(all(t, one)), "done")
	expectFree(t, root)
}

// variable has the project for the program that TestASessionOutlivesAKilledSpl starts, which is this test again.
const variable = "SPL_TEST_PROJECT"

// While a session outlives a spl that was killed, nothing else starts.
func TestASessionOutlivesAKilledSpl(t *testing.T) {
	if project := os.Getenv(variable); project != "" {
		var service session.Service
		one, err := service.Start(session.Stage{Root: project, Stage: workflow.Review, Adapter: filepath.Join(project, "..", "agent.sh")})
		must(t, err)
		one.Wait()
		return
	}
	root := testrepo.New(t, "go")
	file := filepath.Join(t.TempDir(), "id")
	must(t, os.Rename(scripted(t, "echo $$ >'"+file+"'; exec sleep 60"), filepath.Join(root, "..", "agent.sh")))
	killed := exec.Command(os.Args[0], "-test.run", "^TestASessionOutlivesAKilledSpl$")
	killed.Env = append(os.Environ(), variable+"="+root)
	must(t, killed.Start())
	defer killed.Process.Kill()
	id := numberIn(t, file)
	defer syscall.Kill(id, syscall.SIGKILL)
	killed.Process.Kill()
	killed.Wait()

	var service session.Service
	quick := session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "")}
	if _, err := service.Start(quick); !errors.Is(err, session.ErrBusy) {
		t.Errorf("a start beside the session: %v", err)
	}
	syscall.Kill(id, syscall.SIGKILL)
	stage(t, &service, quick).Wait()
	expectFree(t, root)
}

func TestStoppingTheSimulatedAgent(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Leaves: true, Hangs: true}, testagent.Step{Leaves: true})
	var service session.Service
	review := session.Stage{Root: root, Stage: workflow.Review, Message: text, Adapter: agent.Adapter(t, "first")}
	one := stage(t, &service, review)
	until(t, one, started)
	var stops sync.WaitGroup
	for range 3 {
		stops.Go(func() { expect(t, "the error of Stop", one.Stop(), nil) })
	}
	stops.Wait()
	expect(t, "the events", told(all(t, one)), `4-review agent started
4-review agent ended cancelled
4-review ends with 143, stopped true`)

	// Without a stop, what the session leaves goes too.
	expect(t, "the events", told(all(t, stage(t, &service, review))), reviewed)
	for _, turn := range turns(t, agent) {
		expectGone(t, turn.Left)
	}
	expectFree(t, root)
}

// Only what a session started gets a signal: no other session, and nothing else of the person.
func TestStoppingASessionLeavesOthersAlone(t *testing.T) {
	root := testrepo.New(t, "go")
	other := filepath.Join(t.TempDir(), "other")
	git(t, root, "worktree", "add", "-q", "-b", "other", other)
	stranger := exec.Command("/bin/sleep", "60")
	stranger.Env = append(os.Environ(), "SPL_SESSION_OTHER=1")
	must(t, stranger.Start())
	defer func() {
		stranger.Process.Kill()
		stranger.Wait()
	}()
	var service session.Service
	hangs := func(root string) *session.Session {
		one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "echo $$; exec sleep 60")})
		until(t, one, func(event session.Event) bool { return event.Printed != nil })
		return one
	}
	first, second := hangs(root), hangs(other)

	must(t, first.Stop())

	events, _ := second.Next(t.Context(), 0)
	id, err := strconv.Atoi(printed(events))
	must(t, err)
	if !runs(id) || !runs(stranger.Process.Pid) {
		t.Errorf("the other session runs: %t, and the other program: %t", runs(id), runs(stranger.Process.Pid))
	}
}

func TestOnlyOneOfTwoStartsAtOnce(t *testing.T) {
	root := testrepo.New(t, "go")
	agent := scripted(t, "exec sleep 60")
	var service session.Service
	const many = 6
	var starts sync.WaitGroup
	sessions, problems := make(chan *session.Session, many), make(chan error, many)
	for i := range many {
		starts.Go(func() {
			from := &service
			if i%2 == 0 {
				from = &session.Service{} // as in another program
			}
			one, err := from.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: agent})
			if err != nil {
				problems <- err
				return
			}
			sessions <- one
		})
	}
	starts.Wait()
	if len(sessions) != 1 || len(problems) != many-1 {
		t.Fatalf("%d sessions start", len(sessions))
	}
	for range many - 1 {
		if err := <-problems; !errors.Is(err, session.ErrBusy) {
			t.Errorf("the error is %v", err)
		}
	}
	must(t, (<-sessions).Stop())
	stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "")}).Wait()
}

func TestASessionThatCannotStartLeavesNothing(t *testing.T) {
	root := testrepo.New(t, "go")
	var service session.Service
	if _, err := service.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: filepath.Join(root, "nothing.sh")}); err == nil {
		t.Error("it starts")
	}
	expectFree(t, root)
	stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "")}).Wait()
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}

func TestTheLoopFindsTheLockHeld(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Stage: workflow.Review, Hangs: true})
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Message: text, Adapter: agent.Adapter(t, "first")})
	until(t, one, started)
	run := func() string {
		cmd := exec.CommandContext(t.Context(), ralph(t), "--agent", agent.Adapter(t, "first"), tips, "1")
		cmd.Dir = root
		out, _ := cmd.CombinedOutput()
		return lastLine(string(out))
	}
	expect(t, "the loop beside a stage", run(), refused)
	must(t, one.Stop())
	expect(t, "the loop after it", run(), "ralph: LIMIT: 1 tasks finished, next is FIX-001")
}

// The loop runs without spl here, and then its session alone, because somebody kills only the loop.
func TestAStageIsRefusedWhileTheLoopRuns(t *testing.T) {
	root, _ := simulated(t)
	file := filepath.Join(t.TempDir(), "id")
	cmd := exec.Command(ralph(t), "--agent", scripted(t, "echo $$ >'"+file+"'; exec sleep 60"), tips, "1")
	cmd.Dir = root
	must(t, cmd.Start())
	id := numberIn(t, file)
	defer syscall.Kill(id, syscall.SIGKILL)
	var service session.Service
	quick := session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, "")}
	for _, when := range []string{"beside the loop", "beside the session that is left"} {
		if _, err := service.Start(quick); !errors.Is(err, session.ErrBusy) {
			t.Errorf("a start %s: %v", when, err)
		}
		cmd.Process.Kill()
		cmd.Wait()
	}
	syscall.Kill(id, syscall.SIGKILL)
	stage(t, &service, quick).Wait()
}

// recorded is a loop with everything that spl needs to record it.
func recorded(t *testing.T, root, script string, args ...string) session.Loop {
	t.Helper()
	recorder, err := loop.NewRecorder(loop.About{Root: root, Feature: tips, Framework: filepath.Dir(filepath.Dir(ralph(t))),
		Adapter: args[1], Args: args})
	must(t, err)
	return session.Loop{Loop: loop.Loop{Script: script, Directory: root, Args: args}, Root: root, Recorder: recorder}
}

func TestTheEventsOfALoop(t *testing.T) {
	root, agent := simulated(t)
	var service session.Service
	one, err := service.StartLoop(recorded(t, root, ralph(t), "--agent", agent.Adapter(t, "first"), tips, "1"))
	must(t, err)
	t.Cleanup(func() { one.Stop() })
	if _, err := service.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: "none"}); !errors.Is(err, session.ErrBusy) {
		t.Errorf("a stage beside the loop: %v", err)
	}
	if _, err := service.StartLoop(session.Loop{Loop: loop.Loop{Script: ralph(t), Directory: root}, Root: root}); !errors.Is(err, session.ErrBusy) {
		t.Errorf("a second loop: %v", err)
	}
	work := func(step string) string {
		return strings.ReplaceAll("STEP loop session STEP\nSTEP agent started\nSTEP agent tool started\nSTEP agent tool ended\n"+
			"STEP agent output\nSTEP agent usage\nSTEP agent ended none\n", "STEP", step)
	}
	events := all(t, one)
	expect(t, "the events", told(events), work("T01 2-test")+"T01 2-test loop red T01\nT01 2-test loop accepted T01 2-test\n"+
		work("T01 3-build")+"T01 3-build loop accepted T01 3-build\nT01 3-build loop result LIMIT\nT01 3-build ends with 0, stopped false")
	expect(t, "what one gets that comes later", all(t, one), events)
	expect(t, "the end", one.Wait(), session.End{})
	expectOnlyTheRecord(t, root)
	expectNext(t, &service, root)
}

// Only the second session has a tool with events.
func TestASessionOfTheLoopWithoutEvents(t *testing.T) {
	root, agent := simulated(t)
	quiet := scripted(t, `[[ $PL_STAGE != 2-test ]] || unset PL_SESSION_FILE
exec '`+agent.Adapter(t, "first")+`' "$@"`)
	var service session.Service
	one, err := service.StartLoop(recorded(t, root, ralph(t), "--agent", quiet, tips, "1"))
	must(t, err)
	t.Cleanup(func() { one.Stop() })
	expect(t, "the events", told(all(t, one)), `T01 2-test loop session T01 2-test
T01 2-test loop red T01
T01 2-test loop accepted T01 2-test
T01 3-build loop session T01 3-build
T01 3-build agent started
T01 3-build agent tool started
T01 3-build agent tool ended
T01 3-build agent output
T01 3-build agent usage
T01 3-build agent ended none
T01 3-build loop accepted T01 3-build
T01 3-build loop result LIMIT
T01 3-build ends with 0, stopped false`)
}

// The agents say what they do also if spl cannot open its database, and then nobody hears the loop.
func TestTheEventsOfALoopWithoutARecord(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Stage: "3-build", Hangs: true})
	var service session.Service
	l := recorded(t, root, ralph(t), "--agent", agent.Adapter(t, "first"), tips, "1")
	l.Recorder = nil
	one, err := service.StartLoop(l)
	must(t, err)
	t.Cleanup(func() { one.Stop() })
	until(t, one, func(event session.Event) bool {
		return started(event) && event.Task == "T01" && event.Stage == "3-build"
	})
	must(t, one.Stop())
	expect(t, "the events", told(all(t, one)), `T01 2-test agent started
T01 2-test agent tool started
T01 2-test agent tool ended
T01 2-test agent output
T01 2-test agent usage
T01 2-test agent ended none
T01 3-build agent started
T01 3-build agent ended cancelled
T01 3-build ends with 1, stopped true`)
}

// Whoever kills only the script leaves its session behind, which goes on. The end says so, and a stop still works.
func TestALoopThatIsKilledLeavesItsSession(t *testing.T) {
	root := testrepo.New(t, "go")
	directory := t.TempDir()
	var service session.Service
	one, err := service.StartLoop(recorded(t, root, ralph(t), "--agent", scripted(t, `loop=$(compgen -e PL_LOOP_); loop=${loop#PL_LOOP_}
echo "${loop%_*}" >'`+directory+`/loop'; echo $$ >'`+directory+`/agent'; exec sleep 60`), tips, "1"))
	must(t, err)
	agent := numberIn(t, filepath.Join(directory, "agent"))
	defer syscall.Kill(agent, syscall.SIGKILL)
	must(t, syscall.Kill(numberIn(t, filepath.Join(directory, "loop")), syscall.SIGKILL))

	end := one.Wait()

	if end.Code != 137 || end.Stopped || end.Problem == nil || !strings.Contains(end.Problem.Error(), strconv.Itoa(agent)) || !runs(agent) {
		t.Errorf("it ends with %+v, and the agent %d runs: %t", end, agent, runs(agent))
	}
	if _, err := service.Start(session.Stage{Root: root, Stage: workflow.Review, Adapter: "none"}); !errors.Is(err, session.ErrBusy) {
		t.Errorf("a start beside the session that is left: %v", err)
	}
	for range 2 {
		expect(t, "a stop after it", one.Stop(), nil)
		expectGone(t, agent)
	}
	expectNext(t, &service, root)
}

func expectOnlyTheRecord(t *testing.T, root string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(root, ".git", "spl", "*-[0-9]*"))
	must(t, err)
	expect(t, "the files of the session", left, []string(nil))
}

func TestStoppingALoop(t *testing.T) {
	root, agent := simulated(t, testagent.Step{Leaves: true, Hangs: true})
	var service session.Service
	one, err := service.StartLoop(recorded(t, root, ralph(t), "--agent", agent.Adapter(t, "first"), tips))
	must(t, err)
	until(t, one, started)
	must(t, one.Stop())
	expect(t, "the events", told(all(t, one)), `T01 2-test loop session T01 2-test
T01 2-test agent started
T01 2-test agent ended cancelled
T01 2-test loop result T01 2-test CANCELLED
T01 2-test ends with 1, stopped true`)
	expectGone(t, turns(t, agent)[0].Left)
	expectFree(t, root)
	expectNext(t, &service, root)
}

// A loop that does not end by itself is killed, and with it what it started.
func TestStoppingALoopThatHangs(t *testing.T) {
	root := testrepo.New(t, "go")
	file := filepath.Join(t.TempDir(), "id")
	script := scripted(t, `trap "" TERM; setsid sh -c 'trap "" TERM; echo $$ >"$0"; while :; do sleep 0.1; done' '`+file+`' & wait`)
	service := session.Service{LoopPatience: time.Second}
	one, err := service.StartLoop(session.Loop{Loop: loop.Loop{Script: script, Directory: root}, Root: root, Missed: errors.New("no record")})
	must(t, err)
	id := numberIn(t, file)
	must(t, one.Stop())
	end := one.Wait()
	if end.Code != 137 || !end.Stopped || end.Missed == nil || end.Missed.Error() != "no record" {
		t.Errorf("it ends with %+v", end)
	}
	expectGone(t, id)
}

// Its Bash can skip a wait if a signal comes right after another one. This program gets one here, as after Ctrl+C.
func TestTheSignalsForALoopAreNotCloseToEachOther(t *testing.T) {
	root := testrepo.New(t, "go")
	directory := t.TempDir()
	times := filepath.Join(directory, "times")
	script := scripted(t, `trap 'echo "${EPOCHREALTIME/[.,]/}" >>"`+times+`"' TERM
echo $$ >"`+directory+`/id"; until [[ -e "`+times+`" && $(wc -l <"`+times+`") -ge 2 ]]; do sleep 0.01; done`)
	service := session.Service{LoopPatience: 20 * time.Second}
	one, err := service.StartLoop(session.Loop{Loop: loop.Loop{Script: script, Directory: root}, Root: root})
	must(t, err)
	numberIn(t, filepath.Join(directory, "id"))
	must(t, syscall.Kill(os.Getpid(), syscall.SIGTERM)) // the session catches it
	must(t, one.Stop())
	expect(t, "the end", one.Wait(), session.End{Stopped: true})
	text, err := os.ReadFile(times)
	must(t, err)
	var first, second int64
	if _, err := fmt.Sscan(string(text), &first, &second); err != nil || second-first < 200_000 {
		t.Errorf("the signals come %d µs after each other, %v", second-first, err)
	}
}

func TestALoopThatCannotStart(t *testing.T) {
	root := testrepo.New(t, "go")
	var service session.Service
	for range 2 { // the first one must not stay in the way
		_, err := service.StartLoop(session.Loop{Loop: loop.Loop{Script: filepath.Join(root, "nothing.sh"), Directory: root}, Root: root})
		if err == nil || errors.Is(err, session.ErrBusy) {
			t.Errorf("the error is %v", err)
		}
	}
}

// A session gets what the loop gives one, and nothing that is about another one.
func TestTheEnvironmentOfAStage(t *testing.T) {
	root := testrepo.New(t, "go")
	for name, value := range map[string]string{"PL_ROUTED": "x", "PL_EVENTS_FILE": "x", "PL_USAGE_FILE": "x", "PL_DRY_RUN": "1",
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "user.name", "GIT_CONFIG_VALUE_0": "Ana"} {
		t.Setenv(name, value)
	}
	git(t, root, "remote", "add", "origin", root)
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Learn, Task: "T01", Commands: "a\nb", Model: "m", Resume: "r", Spl: "/spl",
		Adapter: scripted(t, `for name in $(compgen -e PL_); do echo "$name=${!name//$'\n'/ }"; done; pwd; git config user.name; git push -q origin HEAD 2>&1; echo $?`)})
	lines := strings.Split(printed(all(t, one)), "\n")
	file, _, _ := strings.Cut(strings.Join(lines, "\n"), "PL_STAGE")
	want := []string{"PL_ALLOWED_COMMANDS=a b", "PL_EFFORT=", "PL_INTERACTIVE=", "PL_MODEL=m", "PL_RESUME=r"}
	expect(t, "the variables", lines[:min(5, len(lines))], want)
	if !strings.Contains(file, "\nPL_SESSION_FILE="+filepath.Join(root, ".git", "spl", "session-")) {
		t.Errorf("the variables are\n%s", file)
	}
	rest := strings.Join(lines, "\n")
	for _, want := range []string{"\nPL_STAGE=8-learn\nPL_TASK=T01\nPL_USAGE_READER=/spl\n" + root + "\nAna\n", "push-is-blocked"} {
		if !strings.Contains(rest, want) {
			t.Errorf("the output has no %q:\n%s", want, rest)
		}
	}
}

func TestTheEventsHaveNoSecret(t *testing.T) {
	root := testrepo.New(t, "go")
	t.Setenv("MADE_UP_PASSWORD", "correct-horse-battery")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, `echo "it is $MADE_UP_PASSWORD" >&2
printf '%s\n' '-----BEGIN PRIVATE KEY-----' 'bWFkZSB1cA==' '-----END PRIVATE KEY-----'
printf '%s\n' '{"v":1,"event":"output","text":"it is '"$MADE_UP_PASSWORD"'"}' >>"$PL_SESSION_FILE"`)})
	said := ""
	for _, event := range all(t, one) {
		if event.Agent != nil {
			said += event.Agent.Text + "\n"
		}
		if event.Printed != nil {
			said += *event.Printed + "\n"
		}
	}
	if strings.Count(said, "it is [redacted]\n") != 2 || strings.Contains(said, "bWFkZ") {
		t.Errorf("the events say\n%s", said)
	}
}

// Each text of an adapter or of the loop can have one.
func TestNoFieldOfAnEventHasASecret(t *testing.T) {
	root := testrepo.New(t, "go")
	t.Setenv("MADE_UP_PASSWORD", "correct-horse-battery")
	var service session.Service
	events := all(t, stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Conversation: true, Adapter: scripted(t, `s=$MADE_UP_PASSWORD
for event in started output tool waiting usage ended; do
  echo '{"v":1,"event":"'$event'","task":"'$s'","stage":"'$s'","session":"'$s'","model":"'$s'","name":"'$s'","state":"'$s'","cause":"'$s'","text":"'$s'"}'
done >>"$PL_SESSION_FILE"`)}))
	// This is what a loop does, in the file for its events.
	l := recorded(t, root, scripted(t, `s=$MADE_UP_PASSWORD
printf '%s\n' '{"v":1,"event":"start"}' '{"v":1,"event":"warning","text":"it is '$s'"}' '{"v":1,"event":"new","about":"'$s'"}' \
  '{"v":1,"event":"red","task":"T01","valid":false,"reason":"it is '$s'","evidence":"'$s'"}' \
  '{"v":1,"event":"end","outcome":"FAILED","task":"T01","stage":"2-test","reason":"it is '$s'"}' >>"$PL_EVENTS_FILE"
echo '{"v":1,"event":"started","task":"'$s'","stage":"'$s'"}' >>"$PL_SESSION_FILE"; exit 1`), "--agent", "none", tips)
	one, err := service.StartLoop(l)
	must(t, err)
	events = append(events, all(t, one)...)
	if len(events) != 6+1+4+1+1 {
		t.Errorf("there are %d events:\n%s", len(events), told(events))
	}
	for _, event := range events {
		if said := fmt.Sprintf("%s %s %+v %+v", event.Task, event.Stage, event.Agent, event.Loop); strings.Contains(said, "horse") {
			t.Error(said)
		}
	}
}

// The last lines do not wait for the next ones, but no part of a key and no line that is not complete is shown.
func TestAPersonSeesTheLinesWhileTheSessionRuns(t *testing.T) {
	root := testrepo.New(t, "go")
	t.Setenv("MADE_UP_PASSWORD", strings.Repeat("correct-horse-battery", 20)) // more than the lines
	go1, go2 := filepath.Join(t.TempDir(), "1"), filepath.Join(t.TempDir(), "2")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review, Adapter: scripted(t, `echo "$MADE_UP_PASSWORD"
printf 'a key\n-----BEGIN PRIVATE KEY-----\nbWFkZS'; until [[ -e '`+go1+`' ]]; do sleep 0.05; done
printf 'B1cA==\n-----END PRIVATE KEY-----\nthe end\nnot yet'; until [[ -e '`+go2+`' ]]; do sleep 0.05; done; echo " complete"`)})
	for _, step := range []struct{ last, file, want string }{
		{"a key", go1, "[redacted]\na key"},
		{"the end", go2, "[redacted]\na key\n[redacted]\nthe end"},
	} {
		until(t, one, func(event session.Event) bool { return event.Printed != nil && *event.Printed == step.last })
		time.Sleep(500 * time.Millisecond)
		events, _ := one.Next(t.Context(), 0)
		expect(t, "the lines so far", printed(events), step.want)
		must(t, os.WriteFile(step.file, nil, 0o600))
	}
	expect(t, "the lines", printed(all(t, one)), "[redacted]\na key\n[redacted]\nthe end\nnot yet complete")
}

// A line can go on for ever.
func TestAVeryLongLineIsLeftOut(t *testing.T) {
	root := testrepo.New(t, "go")
	var service session.Service
	one := stage(t, &service, session.Stage{Root: root, Stage: workflow.Review,
		Adapter: scripted(t, "echo first; head -c 5000000 /dev/zero; echo; echo; echo next; head -c 3000000 /dev/zero")})
	expect(t, "the lines", printed(all(t, one)),
		"first\n[a line of 5000000 bytes is left out]\n\nnext\n[a line of 3000000 bytes is left out]")
}
