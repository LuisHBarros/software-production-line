package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const goesOn = "continue"

// AC-03 and AC-04, as a person does it: each session of the task gets the route that was on the screen.
func TestContinueInATerminal(t *testing.T) {
	program := build(t)
	project, agent := twoTools(t)

	w := inWindow(t, project, program, goesOn, tips)
	w.waitFor("Next: T01 2-test")
	w.waitFor("first (stage 2-test), large (stage 2-test), high (stage 2-test)")
	w.waitFor("second (stage 3-build)")
	w.waitFor("y start it")
	w.types("y")
	for sessions := 1; sessions <= 2; sessions++ { // each of them can take long
		for late := time.Now().Add(patience); len(sessionsOf(t, agent)) < sessions && time.Now().Before(late); {
			time.Sleep(50 * time.Millisecond)
		}
	}
	w.waitFor("What to do now")
	w.types("\x1b")
	w.waitFor("Next action")
	w.types("q")
	if err := w.ends(); err != nil {
		t.Errorf(endedWith, err)
	}

	expect(t, "the sessions", sessionsOf(t, agent), []string{"2-test first large high", "3-build second  low"})
	run := onlyRecord(t, project)
	expect(t, "the attempts", run.asked(), testByFirst+"\n"+buildBySecond)
	expect(t, "the arguments", known(run.Args), `["`+tips+`","1"]`)
}

func TestContinueWithoutTheFeature(t *testing.T) {
	out, code := inTerminal(t, quick(t), build(t), "", nil, goesOn, "docs/nowhere")
	if code != 1 || !strings.Contains(out, "spl: there is no directory docs/nowhere") {
		t.Errorf("exit code %d, it prints %q", code, out)
	}
}

// Until a session has started, only spl knows of it. An adapter that takes long for its dry run must not keep a signal
// waiting, and nothing starts after it.
func TestASignalWhileASessionStarts(t *testing.T) {
	program := build(t)
	for name, signal := range map[string]syscall.Signal{"TERM": syscall.SIGTERM, "HUP": syscall.SIGHUP} {
		t.Run(name, func(t *testing.T) {
			file, log := filepath.Join(t.TempDir(), "asked"), filepath.Join(t.TempDir(), "log")
			slow := strings.Replace(playing(t, log), "[[ -z ${PL_DRY_RUN:-} ]] ||", `if [[ -n ${PL_DRY_RUN:-} && $PL_STAGE == 3-build ]]; then
  echo x >>'`+file+`'; [[ $(wc -l <'`+file+`') -lt 2 ]] || { echo >'`+file+`.late'; sleep 60; }
fi
[[ -z ${PL_DRY_RUN:-} ]] ||`, 1)
			lineWith(t, map[string]string{"slow": slow})
			project := quickRoutes(t, "- Stage 2-test: slow, -, -\n- Stage 3-build: slow, -, -\n")
			w := inWindow(t, project, program, goesOn, tips)
			w.waitFor("y start it")
			w.types("y")
			waitFor(t, file+".late")
			began := time.Now()
			if err := w.cmd.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			w.waitFor("the session was cancelled before it started")
			if err := w.ends(); err == nil {
				t.Error("spl does not say that a signal ended it")
			}
			if took := time.Since(began); took > 10*time.Second {
				t.Errorf("spl took %s to end", took)
			}
			if text, err := os.ReadFile(log); err == nil {
				t.Errorf("a session started: %s", text)
			}
			expect(t, "the runs", len(records(t, project)), 0)
		})
	}
}
