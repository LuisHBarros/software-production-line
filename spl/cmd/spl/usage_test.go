package main_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// installs puts an agent with this name first in PATH. It is Bash, as for player.
func installs(t *testing.T, name, script string) {
	t.Helper()
	agent := player(t, script)
	if err := os.Rename(agent, filepath.Join(filepath.Dir(agent), name)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(agent)+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// figures has a line for each attempt: the stage, the number, the model, the tokens and the cost with its source.
func (r record) figures() string {
	var lines []string
	for _, a := range r.attempts {
		lines = append(lines, fmt.Sprintf("%s %d: %s, %s in, %s out, %s %s", a.Stage, a.Number, known(a.ReportedModel),
			known(a.TokensIn), known(a.TokensOut), known(a.CostNanoUSD), known(a.CostSource)))
	}
	return strings.Join(lines, "\n")
}

// process is the ID of one, which Bash prints if a signal ended it.
var process = regexp.MustCompile(`: +[0-9]+ Killed `)

const nothingKnown = ": unknown, unknown in, unknown out, unknown unknown"

// The real adapters, with an agent that prints what the documentation of the real one shows.
func TestLoopRecordsTheTokensAndTheCost(t *testing.T) {
	program := build(t)
	outputs := clone(t, "spl", "internal", "agents", "testdata")
	for tool, test := range map[string]struct{ option, want, shown string }{
		"claude": {"stream-json", ": claude-opus-5, 35009 in, 850 out, 123456789 estimated", "The test is committed.\nIt fails as it should.\n"},
		"codex":  {"--json", ": unknown, 24763 in, 122 out, unknown unknown", "Repo contains docs, sdk, and examples directories.\n"},
	} {
		t.Run(tool, func(t *testing.T) {
			project := quick(t)
			installs(t, tool, `work; [[ " $* " != *" `+test.option+` "* ]] || cat "`+filepath.Join(outputs, tool+".jsonl")+`"`)

			got := starts(t, project, program, "loop", "--agent", tool, tips, "1")

			expect(t, "stderr", got.stderr, "")
			if strings.Count(got.stdout, "\n"+test.shown) < 2 || strings.Contains(got.stdout, `{"type"`) {
				t.Errorf("a person does not see what the sessions say:\n%s", got.stdout)
			}
			run := onlyRecord(t, project)
			expect(t, "the attempts", run.summary(), built)
			expect(t, "the figures", run.figures(), "2-test 1"+test.want+"\n3-build 1"+test.want)
			expect(t, "the worktree", git(t, "-C", project, "status", "--porcelain"), "")
			if left, _ := filepath.Glob(filepath.Join(project, ".git", "spl", "usage*")); len(left) > 0 {
				t.Errorf("%q is left", left)
			}
		})
	}
}

// Whatever the agent does, a person sees the same as without spl, and what the agent did not say is unknown.
func TestLoopIsTheSameWithTheRealAdapters(t *testing.T) {
	program := build(t)
	project := quick(t)
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-26T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-26T00:00:00Z")
	// It prints the result in the format that was asked for.
	installs(t, "claude", `[[ " $* " != *" works "* ]] || work
case " $* " in
  *" killed "*) kill -9 $$ ;;
  *" silent "*) exit 0 ;;
  *" fails "*) echo problem >&2; printf 'no end'; exit 3 ;;
esac
if [[ " $* " == *" stream-json "* ]]; then
  echo '{"type":"result","subtype":"success","is_error":false,"result":"two\nlines","total_cost_usd":0,"modelUsage":{}}'
else
  printf 'two\nlines\n'
fi`)
	for name, args := range map[string][]string{
		"DONE":                       {"--model", "m", "works"},
		"a session that is killed":   {"killed"},
		"a session without a word":   {"silent"},
		"a session that fails":       {"fails"},
		"a session that did nothing": nil,
	} {
		var directories []string
		for range 2 {
			directory := filepath.Join(t.TempDir(), "project")
			if err := os.CopyFS(directory, os.DirFS(project)); err != nil {
				t.Fatal(err)
			}
			directories = append(directories, directory)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"--agent", "claude", tips, "--"}, args...)
			want := starts(t, directories[0], clone(t, "scripts", "ralph.sh"), args...)

			got := starts(t, directories[1], program, append([]string{"loop"}, args...)...)

			want.stdout = process.ReplaceAllString(want.stdout, "")
			got.stdout = process.ReplaceAllString(got.stdout, "")
			expect(t, "what it does", got, want)
			expectOnlyCost(t, onlyRecord(t, directories[1]), name == "DONE" || name == "a session that did nothing")
		})
	}
}

// expectOnlyCost checks that every attempt has a cost of 0 or, if nobody said it, an unknown one. The tokens are
// unknown.
func expectOnlyCost(t *testing.T, run record, said bool) {
	t.Helper()
	cost := "unknown unknown"
	if said {
		cost = "0 estimated"
	}
	if len(run.attempts) == 0 {
		t.Error("there is no attempt")
	}
	for _, line := range strings.Split(run.figures(), "\n") {
		if !strings.HasSuffix(line, ", unknown in, unknown out, "+cost) {
			t.Errorf("the figures are %s, want the cost %s", line, cost)
		}
	}
}

// says is Bash for an adapter that appends its line, with this many tokens.
const says = `says() { printf '{"task":"%s","stage":"%s","tool":"mine","model":null,"tokens_in":%s,"tokens_out":null,"cost_usd":null,"cost_source":null}\n' \
  "$PL_TASK" "$PL_STAGE" "$1" >>"$2"; }
`

// The first session fails, and what it left behind writes its line when the second loop runs.
func TestALateLineGoesToNoOtherAttempt(t *testing.T) {
	program := build(t)
	project, directory := quick(t), t.TempDir()
	agent := player(t, says+`if [[ ! -e `+directory+`/first ]]; then
  touch `+directory+`/first
  # Without the lock of the loop, so that the second one can start.
  env -i PATH="$PATH" setsid bash -c "$(declare -f says); PL_TASK=$PL_TASK PL_STAGE=$PL_STAGE
    for file in /proc/self/fd/*; do ((\${file##*/} <= 2)) || eval \"exec \${file##*/}>&-\"; done
    touch `+directory+`/started
    until [[ -e `+directory+`/second ]]; do sleep 0.1; done
    says 1000 '$PL_USAGE_FILE'; touch `+directory+`/late" >/dev/null 2>&1 &
  until [[ -e `+directory+`/started ]]; do sleep 0.1; done
  exit 3
fi
touch `+directory+`/second; until [[ -e `+directory+`/late ]]; do sleep 0.1; done
says 7 "$PL_USAGE_FILE"; work`)
	for range 2 {
		starts(t, project, program, "loop", "--agent", agent, tips, "1")
	}
	found := records(t, project)
	if len(found) != 2 {
		t.Fatalf("there are %d runs, want 2", len(found))
	}
	expect(t, "the first run", found[0].figures(), "2-test 1"+nothingKnown)
	const seven = ": unknown, 7 in, unknown out, unknown unknown"
	expect(t, "the second run", found[1].figures(), "2-test 2"+seven+"\n3-build 1"+seven)
}

// Two loops with the same feature, tasks and stages, in two worktrees of a repository.
func TestTwoLoopsAtOnceKeepTheirFigures(t *testing.T) {
	program := build(t)
	project, ready := quick(t), t.TempDir()
	worktree := filepath.Join(t.TempDir(), "other")
	gitIn(t, project, "worktree", "add", "-q", "-b", "other", worktree)
	agent := player(t, says+`touch "`+ready+`/$1-$PL_STAGE"
until [[ -e "`+ready+`/1-$PL_STAGE" && -e "`+ready+`/2-$PL_STAGE" ]]; do sleep 0.1; done
says "$1" "$PL_USAGE_FILE"; work`)
	done := make(chan ended)
	for number, directory := range map[string]string{"1": project, "2": worktree} {
		go func() { done <- starts(t, directory, program, "loop", "--agent", agent, tips, "1", "--", number) }()
	}
	for range 2 {
		if got := <-done; got.code != 0 {
			t.Errorf("exit code %d\n%s%s", got.code, got.stdout, got.stderr)
		}
	}
	for _, run := range records(t, project) {
		want := int64(1)
		if run.Worktree == worktree {
			want = 2
		}
		if len(run.attempts) != 2 {
			t.Errorf("the attempts are\n%s", run.summary())
		}
		for _, attempt := range run.attempts {
			expect(t, "the tokens in "+run.Worktree, attempt.TokensIn, &want)
		}
	}
}

// The model of an adapter can be anything, also a secret.
func TestTheModelHasNoSecret(t *testing.T) {
	program := build(t)
	project := quick(t)
	token := "ghp" + "_" + strings.Repeat("MADEUP", 6)
	agent := player(t, `printf '{"task":"%s","stage":"%s","model":"%s"}\n' "$PL_TASK" "$PL_STAGE" "`+token+`" >>"$PL_USAGE_FILE"; work`)

	starts(t, project, program, "loop", "--agent", agent, tips, "1")

	for _, attempt := range onlyRecord(t, project).attempts {
		expect(t, "the model", known(attempt.ReportedModel), mark)
	}
	if strings.Contains(stored(t, project), token) {
		t.Error("the secret is stored")
	}
}

// Without a record nobody wants the figures, and a file of somebody else gets no line.
func TestLoopPassesOnNoFileOfSomebodyElse(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `echo "file=${PL_USAGE_FILE-none}${PL_SESSION_FILE-}"; work`)
	write(t, project, ".git/spl", "") // a file where the directory should be
	file := filepath.Join(t.TempDir(), "file")
	t.Setenv("PL_USAGE_FILE", file)
	t.Setenv("PL_SESSION_FILE", file)

	got := starts(t, project, program, "loop", "--agent", agent, tips, "1")

	if got.code != 0 || strings.Count(got.stdout, "file=none\n") != 2 {
		t.Errorf("exit code %d, it prints\n%s", got.code, got.stdout)
	}
}

// An adapter becomes this command, so what is meant for the agent has to reach it.
func TestASignalReachesTheAgent(t *testing.T) {
	program := build(t)
	directory := t.TempDir()
	agent, file := filepath.Join(directory, "agent"), filepath.Join(directory, "usage")
	script := "#!/usr/bin/env bash\ntrap 'echo stopped; exit 5' TERM\necho ready\nfor i in {1..200}; do sleep 0.1; done\n"
	if err := os.WriteFile(agent, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), program, "usage", "claude", agent, "-p")
	cmd.Env = append(os.Environ(), "PL_USAGE_FILE="+file, "PL_TASK=T01", "PL_STAGE=2-test")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	all, buffer := "", make([]byte, 100)
	for end := time.Now().Add(30 * time.Second); err == nil && time.Now().Before(end); {
		var n int
		n, err = out.Read(buffer)
		all += string(buffer[:n])
		if all == "ready\n" {
			cmd.Process.Signal(syscall.SIGTERM)
		}
	}
	cmd.Wait()
	expect(t, "stdout", all, "ready\nstopped\n")
	expect(t, "the exit code", cmd.ProcessState.ExitCode(), 5)
	expect(t, "the line", read(t, file), `{"task":"T01","stage":"2-test","tool":"claude","model":null,"tokens_in":null,`+
		`"tokens_out":null,"cost_usd":null,"cost_source":null}`+"\n")
}
