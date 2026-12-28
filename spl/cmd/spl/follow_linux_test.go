package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	closes := func(person *os.File, _ *os.Process) { person.Close() }
	gets := func(signal os.Signal) func(*os.File, *os.Process) {
		return func(_ *os.File, spl *os.Process) { spl.Signal(signal) }
	}
	for name, test := range map[string]struct {
		run  []string
		end  func(person *os.File, spl *os.Process)
		says string
	}{
		"TERM":                   {[]string{program}, gets(syscall.SIGTERM), `(?s)spl: stopped by a signal: terminated.*CANCELLED T01 2-test.*Start the loop again`},
		"HUP":                    {[]string{program}, gets(syscall.SIGHUP), ""},
		"INT":                    {[]string{program}, gets(syscall.SIGINT), ""},
		"QUIT":                   {[]string{program}, gets(syscall.SIGQUIT), "stopped by a signal: quit"},
		"the terminal is closed": {[]string{program}, closes, ""},
		// As with a shell that lives on.
		"the terminal is gone, and nobody says so": {[]string{"/bin/sh", "-c", `trap : HUP; "$0"; exit $?`, program}, closes, ""},
	} {
		project := quick(t)
		file := filepath.Join(t.TempDir(), "id")
		t.Setenv(followVariable, player(t, `setsid sh -c 'echo $$ >`+file+`; sleep 60' & until [[ -s `+file+` ]]; do sleep 0.02; done
printf '{"v":1,"event":"output","task":"%s","stage":"%s","text":"ready"}\n' "$PL_TASK" "$PL_STAGE" >>"$PL_SESSION_FILE"; sleep 60`))
		t.Run(name, func(t *testing.T) {
			out, code := inTerminal(t, project, test.run[0], "ready", test.end, test.run[1:]...)
			if code != 1 || !regexp.MustCompile(test.says).MatchString(out) {
				t.Errorf("exit code %d, it prints %q", code, out)
			}
			if id := strings.TrimSpace(read(t, file)); stillRuns(id) {
				t.Errorf("the process %s still runs", id)
			}
			record := onlyRecord(t, project)
			expect(t, "the end", known(record.Outcome), "CANCELLED")
			expect(t, "the attempts", record.summary(), cancelledRow)
		})
	}
}

// stillRuns is false for a process that has ended and that nobody has asked for yet.
func stillRuns(id string) bool {
	stat, err := os.ReadFile("/proc/" + id + "/stat")
	return err == nil && !strings.Contains(string(stat), ") Z")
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
		// Bash ignores this one, so the loop went on and failed by itself.
		"with a signal that does not end it": {`echo '` + event + `' >>"$file"; trap "" QUIT; echo ready; sleep 1; ` + ends, "FAILED"},
		// The session before was accepted, so it is not cancelled.
		"killed after a session": {`echo '{"v":1,"event":"accepted","task":"T01","stage":"2-test","sha":"'"` + head + `"'"}' >>"$file"
trap - TERM; echo ready; exec sleep 30`, "CANCELLED"},
	} {
		t.Run(name, func(t *testing.T) {
			project := quick(t)
			another(t, `file=$`+eventsVariable+`
echo '{"v":1,"event":"start"}' >>"$file"
echo '{"v":1,"event":"session","task":"T01","stage":"2-test","sha":"'"`+head+`"'"}' >>"$file"; echo "== T01 2-test"
`+test.script)
			inTerminal(t, project, program, "ready", func(_ *os.File, spl *os.Process) {
				switch name {
				case "without one":
				case "with a signal that does not end it":
					spl.Signal(syscall.SIGQUIT)
				default:
					spl.Signal(syscall.SIGTERM)
				}
			}, "loop", tips)
			run := onlyRecord(t, project)
			attempt := "T01 2-test 1 failed: an unexpected error"
			if name == "killed after a session" {
				attempt = "T01 2-test 1 accepted"
			} else if test.outcome == "CANCELLED" {
				attempt = cancelledRow
			}
			expect(t, "the end", known(run.Outcome), test.outcome)
			expect(t, "the attempts", run.summary(), attempt)
		})
	}
}
