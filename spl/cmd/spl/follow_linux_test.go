package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// followVariable is the adapter for the loop that this program then runs in the app, in place of the tests.
const followVariable = "SPL_TEST_FOLLOW"

func TestMain(m *testing.M) {
	adapter := os.Getenv(followVariable)
	if adapter == "" {
		os.Exit(m.Run())
	}
	one, err := app.StartLoop(".", []string{"--agent", adapter, tips}, "", nil, nil, nil)
	if err == nil {
		_, err = tui.Run(tui.Follow(".", tips, one))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "spl: %v\n", err)
		os.Exit(1)
	}
}

// Whatever ends the app ends its session too, and only then the program. Nothing goes on without a person who sees it.
func TestNoSessionOutlivesTheApp(t *testing.T) {
	const closed, alone = syscall.Signal(0), syscall.Signal(100)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, signal := range map[string]syscall.Signal{
		"TERM": syscall.SIGTERM, "HUP": syscall.SIGHUP, "INT": syscall.SIGINT, "the terminal is closed": closed,
		"the terminal is gone, and nobody says so": alone, // as with a shell that lives on
	} {
		project := quick(t)
		file := filepath.Join(t.TempDir(), "id")
		t.Setenv(followVariable, player(t, `setsid sh -c 'echo $$ >`+file+`; sleep 60' & until [[ -s `+file+` ]]; do sleep 0.02; done
printf '{"v":1,"event":"output","task":"%s","stage":"%s","text":"ready"}\n' "$PL_TASK" "$PL_STAGE" >>"$PL_SESSION_FILE"; sleep 60`))
		t.Run(name, func(t *testing.T) {
			run, args := program, []string{}
			if signal == alone {
				run, args = "/bin/sh", []string{"-c", `trap : HUP; "$0"; exit $?`, program}
			}
			out, code := inTerminal(t, project, run, "ready", func(person *os.File, spl *os.Process) {
				if signal == closed || signal == alone {
					person.Close()
					return
				}
				spl.Signal(signal)
			}, args...)
			if code != 1 {
				t.Errorf("exit code %d, it prints %q", code, out)
			}
			if signal == syscall.SIGTERM && (!strings.Contains(out, "spl: stopped by a signal: terminated") || !strings.Contains(out, "CANCELLED T01 2-test")) {
				t.Errorf("it prints %q", out)
			}
			id := strings.TrimSpace(read(t, file))
			if stat, err := os.ReadFile("/proc/" + id + "/stat"); err == nil && !strings.Contains(string(stat), ") Z") {
				t.Errorf("the process %s still runs", id)
			}
			record := onlyRecord(t, project)
			expect(t, "the end", known(record.Outcome), "CANCELLED")
			expect(t, "the attempts", record.summary(), cancelledRow)
		})
	}
}

// Bash can lose the trap for a signal that comes at a bad moment. The loop then says that it failed, though a person
// cancelled it.
func TestACancelThatTheLoopTakesForAFailure(t *testing.T) {
	program := build(t)
	const ends = `echo "ralph: FAILED T01 2-test: an unexpected error"; exit 1`
	const event = `{"v":1,"event":"end","outcome":"FAILED","task":"T01","stage":"2-test","reason":"an unexpected error"}`
	head := `$(git rev-parse HEAD)`
	for name, test := range map[string]struct{ script, outcome string }{
		"with a signal": {`trap 'echo '"'"'` + event + `'"'"' >>"$file"; ` + ends + `' TERM; echo ready; sleep 30 & wait`, "CANCELLED"},
		"without one":   {`echo '` + event + `' >>"$file"; echo ready; sleep 0.5; ` + ends, "FAILED"},
		"killed":        {`trap - TERM; echo ready; exec sleep 30`, "CANCELLED"},
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			another(t, `file=$`+eventsVariable+`
echo '{"v":1,"event":"start"}' >>"$file"
echo '{"v":1,"event":"session","task":"T01","stage":"2-test","sha":"'"`+head+`"'"}' >>"$file"; echo "== T01 2-test"
`+test.script)
			inTerminal(t, project, program, "ready", func(_ *os.File, spl *os.Process) {
				if name != "without one" {
					spl.Signal(syscall.SIGTERM)
				}
			}, "loop", tips)
			run := onlyRecord(t, project)
			attempt := "T01 2-test 1 failed: an unexpected error"
			if test.outcome == "CANCELLED" {
				attempt = cancelledRow
			}
			expect(t, "the end", known(run.Outcome), test.outcome)
			expect(t, "the attempts", run.summary(), attempt)
		})
	}
}
