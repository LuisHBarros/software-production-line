package tui_test

import (
	"fmt"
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
	s.waitFor("T01 2-test")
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
	s.waitFor("merge-base")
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
	s := follow(t, project, one, sizes[0], "some words")
	s.press(letter('x'))
	s.waitFor(asks)
	write(t, directory, "go", "")
	s.waitFor("FAILED T01 2-test")
	s.press(letter('y'))
	screen := s.quit()
	contains(t, screen, "FAILED T01 2-test: the session failed (exit 3)")
	lacks(t, screen, asks, "CANCELLED")
	if got := outcomes(t, project); got != "FAILED failed" {
		t.Errorf("the record is %s", got)
	}
}

// If somebody kills only the loop, its session goes on. The person still can end it, and has to know that it is there.
func TestCancelWhatAKilledLoopLeft(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `echo $$ >`+directory+`/id; kill -9 "$(ps -o ppid= -p $PPID | tr -d ' ')"; sleep 60`))
	s := follow(t, project, one, sizes[1], "still there")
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
	s.waitFor("before you commit")
	time.Sleep(time.Second)
	screen := s.quit()
	lacks(t, screen, "still there", asks)
	if isAlive(id) {
		t.Errorf("the process %d still runs", id)
	}
	expectFree(t, project)
}

// The log goes on at its end, but not under the eyes of a person who reads further up.
func TestReadTheLogWhileItGrows(t *testing.T) {
	project := ready(t)
	directory := t.TempDir()
	one := loops(t, project, scripted(t, `for i in {1..100}; do says output "line $i of it"; done
until [[ -e `+directory+`/more ]]; do sleep 0.05; done
for i in {101..120}; do says output "line $i of it"; done
until [[ -e `+directory+`/less ]]; do sleep 0.05; done
for i in {121..130}; do says output "line $i of it"; done; sleep 60`))
	s := follow(t, project, one, sizes[0], "line 100 of it")
	s.press(up, up, up)
	s.waitFor("line 85 of it")
	write(t, directory, "more", "")
	time.Sleep(time.Second)
	s.press(up)
	s.waitFor("line 84 of it")
	s.press(end)
	s.waitFor("line 120 of it")
	write(t, directory, "less", "")
	s.waitFor("line 130 of it")
	s.press(start)
	s.waitFor("line 1 of it")
	contains(t, s.leave(), "line 1 of it", "line 10 of it")
}

// Any text can come from a session. It must not leave its line, and nothing in it is a color or a command.
func TestTheLogDoesNoHarm(t *testing.T) {
	project := ready(t)
	one := loops(t, project, scripted(t, `says output 'a\u001b[2Jb\u0007\nthe second line \u202e'
says output "$(printf 'long%.0s' {1..100})"; says tool x; says ended ""; exit 1`))
	for _, size := range append(sizes, size{20, 6}, size{7, 3}) {
		s := follow(t, project, one, size, "FAILED")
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
