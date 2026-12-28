package tui_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// asks is the question before a session is cancelled.
const asks = "y cancel it"

// simulated is an agent that follows these steps.
func simulated(t *testing.T, steps ...testagent.Step) testagent.Agent {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl-fake-agent")
	if out, err := exec.Command("go", "build", "-o", program, "../../cmd/spl-fake-agent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return testagent.Install(t, program, testagent.Script{Fixture: "go", Limit: 60, Steps: steps})
}

// scripted is an adapter that runs this Bash, where says adds an event with a text.
func scripted(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent.sh")
	text := `#!/usr/bin/env bash
cat >/dev/null
says() { printf '{"v":1,"event":"%s","task":"%s","stage":"%s","text":"%s"}\n' "$1" "$PL_TASK" "$PL_STAGE" "$2" >>"$PL_SESSION_FILE"; }
` + script + "\n"
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// loops starts the loop with this adapter.
func loops(t *testing.T, project, adapter string) *app.Session {
	t.Helper()
	one, err := app.StartLoop(project, []string{"--agent", adapter, tips, "1"}, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { one.Stop() })
	return one
}

// follow opens the app with the log of a session, and waits until it shows this text.
func follow(t *testing.T, project string, one *app.Session, size size, text string) screen {
	t.Helper()
	s := screen{t, teatest.NewTestModel(t, tui.Follow(project, tips, one), teatest.WithInitialTermSize(size.width, size.height)), size}
	t.Cleanup(func() { s.app.Quit() })
	s.waitFor(text)
	return s
}

// leave ends the app as nobody can with a key while a session runs, and returns the last screen.
func (s screen) leave() string {
	s.Helper()
	time.Sleep(200 * time.Millisecond) // the last key comes first
	s.app.Quit()
	return s.last()
}

var (
	clock = regexp.MustCompile(`\d\d:\d\d:\d\d`)
	short = regexp.MustCompile(`\b[0-9a-f]{7}\b`)
)

func timeless(screen string) string {
	return short.ReplaceAllString(clock.ReplaceAllString(screen, "00:00:00"), "0000000") + "\n"
}

func TestFollowViews(t *testing.T) {
	for name, test := range map[string]struct {
		step testagent.Step
		wait string
		keys []tea.KeyPressMsg
	}{
		"running": {testagent.Step{Halfway: true, Hangs: true}, "edit", nil},
		"asks":    {testagent.Step{Halfway: true, Hangs: true}, "edit", []tea.KeyPressMsg{letter('x')}},
		"home":    {testagent.Step{Halfway: true, Hangs: true}, "edit", []tea.KeyPressMsg{escape}},
		"failed":  {testagent.Step{Cause: "quota"}, "FAILED", nil},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				project := ready(t)
				s := follow(t, project, loops(t, project, simulated(t, test.step).Adapter(t, "first")), size, test.wait)
				s.press(test.keys...)
				if name == "home" {
					s.waitFor("Next action")
				}
				golden.RequireEqual(t, timeless(s.leave()))
			})
		}
	}
}

func TestHelpOfTheLog(t *testing.T) {
	project := ready(t)
	s := follow(t, project, loops(t, project, simulated(t, testagent.Step{Hangs: true}).Adapter(t, "first")), sizes[1], "x cancel")
	s.press(help)
	contains(t, s.leave(), "cancel the session, after a question", "The session goes on")
}

// expectFree checks that nobody holds the lock of the loop.
func expectFree(t *testing.T, project string) {
	t.Helper()
	file, err := os.Open(filepath.Join(project, ".git", "production-line.lock"))
	if errors.Is(err, fs.ErrNotExist) { // nothing has ever run there
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("the lock is not free: %v", err)
	}
}

func isAlive(id int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", id))
	return err == nil && !strings.Contains(string(stat), ") Z")
}

// outcomes are those of the runs and of their attempts.
func outcomes(t *testing.T, project string) string {
	t.Helper()
	db, err := store.Open(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runs, err := db.Runs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, run := range runs {
		if run.Outcome == nil {
			found = append(found, "running")
			continue
		}
		found = append(found, string(*run.Outcome))
		attempts, err := db.Attempts(t.Context(), run.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, attempt := range attempts {
			if attempt.Outcome != nil {
				found = append(found, string(*attempt.Outcome))
			}
		}
	}
	return strings.Join(found, " ")
}

func turnsOf(t *testing.T, agent testagent.Agent) []testagent.Turn {
	t.Helper()
	turns, err := agent.Turns()
	if err != nil {
		t.Fatal(err)
	}
	return turns
}

// AC-06: one question, and then nothing of the session is left.
func TestCancelTheSession(t *testing.T) {
	project := ready(t)
	agent := simulated(t, testagent.Step{Leaves: true, Hangs: true})
	one := loops(t, project, agent.Adapter(t, "first"))
	s := follow(t, project, one, sizes[1], "x cancel")
	for len(turnsOf(t, agent)) == 0 || turnsOf(t, agent)[0].Left == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	s.press(letter('y')) // there is no question yet
	s.press(letter('x'))
	s.waitFor(asks)
	s.press(letter('n'))
	s.waitFor("x cancel")
	left := turnsOf(t, agent)[0].Left
	if !isAlive(left) || outcomes(t, project) != "running" {
		t.Fatalf("the session ended without a yes: %s", outcomes(t, project))
	}

	s.press(letter('x'))
	s.waitFor(asks)
	s.press(letter('y'))
	s.waitFor("CANCELLED T01 2-test")
	contains(t, s.quit(), "Start the loop again")

	if isAlive(left) {
		t.Errorf("the process %d still runs", left)
	}
	expectFree(t, project)
	if got := outcomes(t, project); got != "CANCELLED cancelled" {
		t.Errorf("the record is %s", got)
	}
}

// The adapter of a stage gets the same.
func TestCancelAStage(t *testing.T) {
	project := ready(t)
	agent := simulated(t, testagent.Step{Leaves: true, Hangs: true})
	git(t, project, "rm", "-q", tips+"/REVIEW.md")
	git(t, project, "commit", "-qm", "no review yet")
	one, err := app.StartStage(t.Context(), project, app.StageStart{RouteQuestion: app.RouteQuestion{Stage: "4-review", Feature: tips, Agent: agent.Adapter(t, "first")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { one.Stop() })
	s := follow(t, project, one, sizes[0], "x cancel")
	for len(turnsOf(t, agent)) == 0 || turnsOf(t, agent)[0].Left == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	s.press(letter('x'), letter('y'))
	s.waitFor("CANCELLED 4-review")
	contains(t, s.quit(), "Start the stage again")
	if isAlive(turnsOf(t, agent)[0].Left) {
		t.Error("a process still runs")
	}
	expectFree(t, project)
	if got := outcomes(t, project); got != "CANCELLED cancelled" {
		t.Errorf("the record is %s", got)
	}
}

// Escape only goes back. The session goes on, and its log is there again with what came in the meantime.
func TestLeaveTheLogAndComeBack(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	starts, more := filepath.Join(directory, "starts"), filepath.Join(directory, "more")
	one := loops(t, project, scripted(t, `echo x >>`+starts+`; says output "the first words"
until [[ -e `+more+` ]]; do sleep 0.05; done; says output "the last words"; sleep 60`))
	s := follow(t, project, one, sizes[0], "the first words")
	s.press(escape)
	s.waitFor("T01 2-test is running")
	s.press(letter('d')) // another screen changes nothing
	s.waitFor("Nothing differs")
	s.press(escape)
	write(t, directory, "more", "")
	s.press(letter('l'))
	s.waitFor("the last words")
	screen := s.leave()
	contains(t, screen, "the first words", "the last words", "x cancel")
	if text, err := os.ReadFile(starts); err != nil || string(text) != "x\n" {
		t.Errorf("the session started %q, %v", text, err)
	}
	if got := outcomes(t, project); got != "running" {
		t.Errorf("the record is %s", got)
	}
}

// While a session runs, no key ends the app without a question.
func TestQuittingAsksFirst(t *testing.T) {
	for name, test := range map[string]struct {
		before []tea.KeyPressMsg
		key    tea.KeyPressMsg
	}{
		"q in the log":              {nil, letter('q')},
		"q on the home screen":      {[]tea.KeyPressMsg{escape}, letter('q')},
		"q in the metrics":          {[]tea.KeyPressMsg{escape, letter('m')}, letter('q')},
		"q in the help":             {[]tea.KeyPressMsg{help}, letter('q')},
		"Ctrl+C":                    {nil, ctrlC},
		"Ctrl+C on the home screen": {[]tea.KeyPressMsg{escape}, ctrlC},
	} {
		t.Run(name, func(t *testing.T) {
			project := ready(t)
			one := loops(t, project, scripted(t, `says output "some words"; sleep 60`))
			s := follow(t, project, one, sizes[0], "some words")
			for _, key := range test.before {
				s.press(key)
				time.Sleep(time.Second) // the screens that are read from the disk
			}
			s.press(test.key)
			s.waitFor(asks)
			s.press(test.key, letter('n'), test.key) // it stays, and asks again
			time.Sleep(500 * time.Millisecond)
			if got := outcomes(t, project); got != "running" {
				t.Fatalf("the record is %s", got)
			}
			s.press(letter('y'))
			s.waitFor("CANCELLED T01 2-test")
			s.press(test.key)
			contains(t, s.last(), "CANCELLED T01 2-test")
			expectFree(t, project)
		})
	}
}

// A session can end by itself while the question is on the screen. Then there is nothing to cancel.
func TestTheQuestionGoesWithTheSession(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `says output "some words"; until [[ -e `+directory+`/go ]]; do sleep 0.05; done; exit 3`))
	w := watch(t, project, one, sizes[0])
	w.until("some words")
	w.send(letter('x'))
	contains(t, w.screen(), asks)
	write(t, directory, "go", "")
	w.until("What to do now")
	lacks(t, w.screen(), asks)
	w.send(letter('y'))
	contains(t, w.screen(), "FAILED T01 2-test: the session failed (exit 3)")
	lacks(t, w.screen(), "Cancelling", "CANCELLED")
	if got := outcomes(t, project); got != "FAILED failed" {
		t.Errorf("the record is %s", got)
	}
}

// If somebody kills only the loop, its session goes on. The person still can end it, and has to know that it is there.
func TestCancelWhatAKilledLoopLeft(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `echo $$ >`+directory+`/id; kill -9 "$(ps -o ppid= -p $PPID | tr -d ' ')"; sleep 60`))
	s := follow(t, project, one, sizes[1], "still run")
	text, err := os.ReadFile(filepath.Join(directory, "id"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil || !isAlive(id) {
		t.Fatalf("the session %q does not go on, %v", text, err)
	}
	s.press(letter('q'))
	s.waitFor(asks)
	s.press(letter('y'))
	s.waitFor("✗ The loop ended")
	screen := s.quit()
	lacks(t, screen, "still run", asks)
	if isAlive(id) {
		t.Errorf("the process %d still runs", id)
	}
	expectFree(t, project)
}

// What the session does after the kill is in the steps too, once it has ended.
func TestTheStepsAfterAKilledLoop(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `kill -9 "$(ps -o ppid= -p $PPID | tr -d ' ')"
until [[ -e `+directory+`/go ]]; do sleep 0.05; done; echo >left.txt; echo >`+directory+`/done; sleep 60`))
	w := watch(t, project, one, sizes[0])
	w.until("still run")
	contains(t, w.screen(), "Start the loop once")
	lacks(t, w.screen(), "left.txt")
	write(t, directory, "go", "")
	for late := time.Now().Add(patience); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(directory, "done")); err == nil {
			break
		} else if time.Now().After(late) {
			t.Fatal(err)
		}
	}
	w.send(letter('x'))
	w.send(letter('y'))
	w.until("left.txt")
	lacks(t, w.screen(), "still run")
}

// After the end there is nothing to cancel, and while spl cancels there is nothing more to ask.
func TestNoQuestionWithoutASession(t *testing.T) {
	project := ready(t)
	w := watch(t, project, loops(t, project, scripted(t, `says output "some words"; sleep 60`)), sizes[0])
	w.until("some words")
	w.send(letter('x'))
	contains(t, w.screen(), asks)
	w.send(letter('y'))
	for _, key := range []tea.KeyPressMsg{letter('q'), letter('x'), ctrlC} {
		w.send(key)
		contains(t, w.screen(), "Cancelling T01 2-test")
		lacks(t, w.screen(), asks)
	}
	// The end of the cancel can come before the last news.
	var news []tea.Msg
	for stopped := false; !stopped; {
		msg := <-w.answers
		if stopped = strings.HasSuffix(fmt.Sprintf("%T", msg), ".stoppedMsg"); stopped {
			w.send(msg)
		} else {
			news = append(news, msg)
		}
	}
	w.send(letter('x'))
	lacks(t, w.screen(), asks, "What to do now")
	for _, msg := range news {
		w.send(msg)
	}
	w.until("What to do now")
	w.send(letter('x'))
	lacks(t, w.screen(), asks, "x cancel")
	_, quits := w.app.Update(letter('q'))
	if quits == nil {
		t.Fatalf("q does not end the app:\n%s", w.screen())
	}
	if _, ok := quits().(tea.QuitMsg); !ok {
		t.Error("q does something else")
	}
}

// The home screen reads what comes next once the session has ended.
func TestTheHomeScreenAfterASession(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `says output "some words"; until [[ -e `+directory+`/go ]]; do sleep 0.05; done; echo >left.txt; echo >>bill.go; exit 3`))
	w := watch(t, project, one, sizes[0])
	w.until("some words")
	w.send(escape)
	w.until("a loop is running")
	w.goesOnFor(2 * time.Second) // that is the last answer about the time before the end
	write(t, directory, "go", "")
	w.until("FAILED T01 2-test")
	w.until("the loop stopped at T01 2-test")
	lacks(t, w.screen(), "a loop is running")
}

// Ctrl+C takes back a decision that spl is writing, and then asks for the session. If that goes on, so does the person, who
// has to see why nothing was decided.
func TestADecisionWhileASessionRuns(t *testing.T) {
	project := undecided(t)
	one, err := app.StartStage(t.Context(), project, app.StageStart{RouteQuestion: app.RouteQuestion{Stage: "project-discovery",
		Agent: scripted(t, `says output "some words"; sleep 60`)}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { one.Stop() })
	w := watch(t, project, one, sizes[0])
	w.until("some words")
	w.send(escape)
	w.until("Next action")
	w.send(letter('f'))
	w.until("R-001")
	w.send(enter)
	w.until("a approve")

	before := message(t, project)
	next, writing := w.app.Update(letter('a'))
	w.app = next
	if writing == nil {
		t.Fatalf("nothing is decided:\n%s", w.screen())
	}
	w.send(ctrlC)
	w.send(writing())
	contains(t, w.screen(), asks)
	if got := message(t, project); got != before {
		t.Errorf("there is a commit %q", got)
	}
	w.send(letter('n'))
	w.until("Nothing was decided")
	next, writing = w.app.Update(letter('a')) // which has nothing to do with the Ctrl+C before
	w.app = next
	if writing == nil {
		t.Fatalf("the next decision does nothing:\n%s", w.screen())
	}
	w.send(writing())
	lacks(t, w.screen(), asks)
}

// watcher uses the app without a terminal while its session goes on, so a test can look at whole screens.
type watcher struct {
	*person
	answers chan tea.Msg
}

func watch(t *testing.T, project string, one *app.Session, size size) *watcher {
	w := &watcher{&person{t, tui.Follow(project, tips, one), size}, make(chan tea.Msg, 100)}
	w.goOn(w.app.Init())
	w.send(tea.WindowSizeMsg{Width: size.width, Height: size.height})
	return w
}

// goOn does something in the background, as a program does.
func (w *watcher) goOn(cmd tea.Cmd) {
	if cmd != nil {
		go func() { w.answers <- cmd() }()
	}
}

func (w *watcher) send(msg tea.Msg) {
	if all, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range all {
			w.goOn(cmd)
		}
		return
	}
	app, cmd := w.app.Update(msg)
	w.app = app
	w.goOn(cmd)
}

// until waits for a text on the screen.
func (w *watcher) until(text string) {
	w.Helper()
	for late := time.After(patience); !strings.Contains(w.screen(), text); {
		select {
		case msg := <-w.answers:
			w.send(msg)
		case <-late:
			w.Fatalf("the screen never has %q:\n%s", text, w.screen())
		}
	}
}

func (w *watcher) goesOnFor(long time.Duration) {
	for over := time.After(long); ; {
		select {
		case msg := <-w.answers:
			w.send(msg)
		case <-over:
			return
		}
	}
}

// The log goes on at its end, but not under the eyes of a person who reads further up.
func TestReadTheLogWhileItGrows(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `for i in {1..100}; do says output "line $i of it"; done
until [[ -e `+directory+`/more ]]; do sleep 0.05; done
for i in {101..120}; do says output "line $i of it"; done; says output "the end of it"; sleep 60`))
	w := watch(t, project, one, sizes[0])
	w.until("line 100 of it")
	for range 3 {
		w.send(up)
	}
	place := w.screen()
	contains(t, place, "line 80 of it", "line 97 of it")
	lacks(t, place, "line 98 of it")

	write(t, directory, "more", "")
	w.goesOnFor(2 * time.Second)
	if screen := w.screen(); screen != place {
		t.Errorf("the screen moved to\n%s\nfrom\n%s", screen, place)
	}
	w.send(end)
	contains(t, w.screen(), "line 120 of it", "the end of it")
	w.send(start)
	contains(t, w.screen(), "T01 2-test", "line 17 of it")
	w.send(pageDown)
	contains(t, w.screen(), "line 18 of it")

	// Another size keeps the line at the top.
	w.size = sizes[1]
	w.send(tea.WindowSizeMsg{Width: w.size.width, Height: w.size.height})
	contains(t, w.row(1), "line 18 of it")
}

// A long session does not fill the memory. The person who reads it stays at the same line.
func TestAVeryLongLog(t *testing.T) {
	project := ready(t)
	one := loops(t, project, scripted(t, `line=$(printf 'x%.0s' {1..1000}); for i in {1..9000}; do says output "$i $line"; done; says output "the end of it"; exit 1`))
	w := watch(t, project, one, sizes[1])
	w.until("What to do now")
	w.send(start)
	first := w.screen()
	contains(t, first, "The start of the log is only in the metrics")
	lacks(t, first, "T01 2-test\n", " 1 x")
	w.send(end)
	contains(t, w.screen(), "the end of it", "Start the loop again")
}

// Lines without a text take memory too.
func TestAVeryLongLogOfEmptyLines(t *testing.T) {
	project := ready(t)
	one := loops(t, project, scripted(t, `says output "the start of it$(printf '\\n%.0s' {1..60000})more"; says output "the end of it"; exit 1`))
	w := watch(t, project, one, sizes[0])
	w.until("What to do now")
	w.send(start)
	contains(t, w.screen(), "The start of the log is only in the metrics")
	lacks(t, w.screen(), "the start of it")
	w.send(end)
	contains(t, w.screen(), "the end of it")
}

// Any text can come from a session. It must not leave its line, and nothing in it is a color or a command.
func TestTheLogDoesNoHarm(t *testing.T) {
	project := ready(t)
	one := loops(t, project, scripted(t, `says output 'a\u001b[2Jb\u0007\nthe second line \u202e'
says output "$(printf 'long%.0s' {1..100})"; says tool x; says ended ""; exit 1`))
	one.Wait()
	for _, size := range append(sizes, size{20, 6}, size{7, 3}) {
		s := follow(t, project, one, size, "✗ F")
		s.press(start)
		time.Sleep(200 * time.Millisecond)
		s.app.Type("q")
		view := s.app.FinalModel(t, teatest.WithFinalTimeout(patience)).View().Content
		for _, line := range strings.Split(ansi.Strip(view), "\n") {
			if strings.ContainsAny(line, "\x1b\a\u202e\r") {
				t.Errorf("a line has a command in %s: %q", size, line)
			}
		}
	}
}
