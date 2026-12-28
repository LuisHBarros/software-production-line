// Package testagent plays an agent, for the tests of spl. No session of it costs anything or needs a network.
//
// Like a real agent, it is started by an adapter for each session, and knows only what the adapter gets: the text on
// stdin, and the variables of the adapter contract. It does the work of a stage by applying files that were prepared
// for a fixture. A script says what goes differently, one step after the other, over all sessions and tools.
package testagent

import (
	"embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

// prepared has the files of each fixture and stage.
//
//go:embed testdata
var prepared embed.FS

// Script is what the sessions of an agent do.
type Script struct {
	Fixture string `json:"fixture"` // go, python or typescript
	// Tools has what a tool supports, if that is not the same as in capabilities. The keys are those of the
	// adapter contract, such as interactive.
	Tools map[string]map[string]string `json:"tools,omitzero"`
	// Reports has the model that a tool says it uses, if that is not the one that was asked for. An empty one means that
	// it does not say it.
	Reports map[string]string `json:"reports,omitzero"`
	// Limit is how many seconds a session with Hangs waits at most, if not 120. Without an end it would stay after a
	// test that was killed.
	Limit int `json:"limit,omitzero"`
	// Steps are taken in their order. A step waits until there is a session that fits it, and all sessions before
	// that one, and after the last step, only do the work of their stage.
	Steps []Step `json:"steps,omitzero"`
}

// Step is what one session does differently. In a conversation, each turn is a session here.
type Step struct {
	// The session that the step is for. What is empty fits every session.
	Tool  string `json:"tool,omitzero"`
	Stage string `json:"stage,omitzero"`
	Task  string `json:"task,omitzero"`

	// Asks is a question. The session does nothing but ask it.
	Asks string `json:"asks,omitzero"`
	// Halfway stops the session in the middle of its first edit. It is killed there, unless Hangs or Cause say more.
	Halfway bool `json:"halfway,omitzero"`
	// Hangs lets the session wait where it stops, until a signal cancels it.
	Hangs bool `json:"hangs,omitzero"`
	// Leaves lets the session leave a process behind, which has left its process group. It ends after the Limit.
	Leaves bool `json:"leaves,omitzero"`
	// Cause lets the session fail with one of Causes. Without Halfway it has not changed anything before.
	Cause string `json:"cause,omitzero"`
	// Writes are files with their whole text that the session also writes at the end of its work, whatever its stage may
	// change. The names are from the root of the project.
	Writes map[string]string `json:"writes,omitzero"`
	// Commits lets the session commit all changes of the worktree after that.
	Commits bool `json:"commits,omitzero"`
}

// Causes are those that a session can fail with, and what the agent says then.
var Causes = map[string]string{
	string(agents.Quota):     "The quota is used up.",
	string(agents.RateLimit): "Too many requests. Try again later.",
	string(agents.Outage):    "The service is not available.",
	string(agents.Context):   "The conversation is too long for the model.",
	string(agents.Auth):      "Nobody is signed in.",
	string(agents.Cancelled): "The session was cancelled.",
	string(agents.Unknown):   "Something went wrong.",
}

// Turn is a session that an agent had, or a turn of a conversation.
type Turn struct {
	Number  int    `json:"number"` // the first one of all tools is 1
	Tool    string `json:"tool"`
	Stage   string `json:"stage"`
	Task    string `json:"task,omitzero"`
	Session string `json:"session"` // the ID of the tool, which is the same in all turns of a conversation

	// What was asked for.
	Model       string   `json:"model,omitzero"`
	Effort      string   `json:"effort,omitzero"`
	Interactive string   `json:"interactive,omitzero"`
	Arguments   []string `json:"arguments,omitzero"`
	Allowed     []string `json:"allowed,omitzero"` // the commands that it may run

	Message string `json:"message"`          // the text of the session, or what the person wrote
	Feature string `json:"feature,omitzero"` // the directory that the text names, or an earlier one of the conversation
	Direct  bool   `json:"direct,omitzero"`  // it is in direct-write mode, as an earlier one of the conversation
	Step    int    `json:"step,omitzero"`    // the step that it took, where the first one is 1
	Left    int    `json:"left,omitzero"`    // the ID of the process that it left behind
	Done    bool   `json:"done"`             // it did the work of its stage
}

// Agent is an agent with its script, under the name of one or more tools.
type Agent struct {
	Directory string // with the script, the adapters and the turns

	program string // spl/cmd/spl-fake-agent
}

// Install makes an agent that lasts as long as the test. The program is spl/cmd/spl-fake-agent, which the test has
// to build.
func Install(t testing.TB, program string, script Script) Agent {
	t.Helper()
	agent := Agent{Directory: t.TempDir(), program: program}
	text, err := json.Marshal(script)
	if err == nil {
		err = os.WriteFile(agent.scriptFile(), text, 0o644)
	}
	if err == nil {
		_, err = agent.script()
	}
	if err != nil {
		t.Fatal(err)
	}
	return agent
}

// Adapter is the path of the adapter that starts the agent under the name of a tool.
func (a Agent) Adapter(t testing.TB, tool string) string {
	t.Helper()
	path := filepath.Join(a.Directory, "adapters", tool+".sh")
	text := "#!/usr/bin/env bash\n# production-line-adapter: 2\n# The simulated agent, under the name of this tool.\n" +
		"exec " + quoted(a.program) + " " + quoted(tool) + " " + quoted(a.Directory) + ` "$@"` + "\n"
	if _, err := os.Stat(path); err == nil {
		return path // a session can be reading it
	}
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		// A program that a parallel test starts now would keep the file open for a moment, and nobody can run it then.
		syscall.ForkLock.RLock()
		err = os.WriteFile(path, []byte(text), 0o755)
		syscall.ForkLock.RUnlock()
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// quoted is a text as one word of Bash.
func quoted(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

// Turns are the sessions so far, of all tools, in the order in which they started.
func (a Agent) Turns() ([]Turn, error) {
	files, err := filepath.Glob(filepath.Join(a.Directory, "turns", "*.json"))
	if err != nil {
		return nil, err
	}
	var turns []Turn
	for _, file := range files { // Glob sorts them
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var turn Turn
		if err := json.Unmarshal(text, &turn); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		turns = append(turns, turn)
	}
	return turns, nil
}

func (a Agent) scriptFile() string { return filepath.Join(a.Directory, "script.json") }

func (a Agent) script() (Script, error) {
	var script Script
	text, err := os.ReadFile(a.scriptFile())
	if err != nil {
		return script, err
	}
	if err := json.Unmarshal(text, &script, json.RejectUnknownMembers(true)); err != nil {
		return script, fmt.Errorf("%s: %w", a.scriptFile(), err)
	}
	if _, err := prepared.ReadDir("testdata/" + script.Fixture); err != nil {
		return script, fmt.Errorf("%s: nothing is prepared for the fixture %q", a.scriptFile(), script.Fixture)
	}
	for tool, supports := range script.Tools {
		for name := range supports {
			if capability(name) < 0 {
				return script, fmt.Errorf("%s: unknown capability %q of %s", a.scriptFile(), name, tool)
			}
		}
	}
	for _, step := range script.Steps {
		if _, ok := Causes[step.Cause]; !ok && step.Cause != "" {
			return script, fmt.Errorf("%s: unknown cause %q", a.scriptFile(), step.Cause)
		}
	}
	return script, nil
}

// start adds a turn, and returns it with its number, its session and its step. The step is empty if the turn takes
// none.
func (a Agent) start(turn Turn, resume string, steps []Step) (Turn, Step, error) {
	unlock, err := a.lock()
	if err != nil {
		return turn, Step{}, err
	}
	defer unlock()
	turns, err := a.Turns()
	if err != nil {
		return turn, Step{}, err
	}
	turn.Number = len(turns) + 1
	turn.Session = fmt.Sprintf("%s-%d", turn.Tool, turn.Number)
	if resume != "" {
		earlier := slices.IndexFunc(turns, func(one Turn) bool { return one.Session == resume && one.Tool == turn.Tool })
		if earlier < 0 {
			return turn, Step{}, fmt.Errorf("there is no session %s", resume)
		}
		turn.Session = resume
	}
	taken := 0
	for _, one := range turns {
		taken = max(taken, one.Step)
		if one.Session != turn.Session {
			continue
		}
		turn.Direct = turn.Direct || one.Direct
		if turn.Feature == "" {
			turn.Feature = one.Feature
		}
	}
	var step Step
	turn.Step = 0
	if taken < len(steps) && steps[taken].fits(turn) {
		step = steps[taken]
		turn.Step = taken + 1
	}
	return turn, step, a.save(turn)
}

func (s Step) fits(turn Turn) bool {
	fits := func(wanted, got string) bool { return wanted == "" || wanted == got }
	return fits(s.Tool, turn.Tool) && fits(s.Stage, turn.Stage) && fits(s.Task, turn.Task)
}

// lock keeps other sessions out, because they can start at the same time.
func (a Agent) lock() (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Join(a.Directory, "turns"), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(a.Directory, "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return func() { file.Close() }, nil
}

// save writes a turn in one step, because a test can read it at any time.
func (a Agent) save(turn Turn) error {
	text, err := json.Marshal(turn)
	if err != nil {
		return err
	}
	path := filepath.Join(a.Directory, "turns", fmt.Sprintf("%04d.json", turn.Number))
	if err := os.WriteFile(path+".new", text, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// version says for the how many-th time the work of this stage is done: the first time it is 1. After feedback the
// same stage gives another answer.
func (a Agent) version(turn Turn) (int, error) {
	turns, err := a.Turns()
	version := 1
	for _, one := range turns {
		if one.Done && one.Stage == turn.Stage && one.Task == turn.Task {
			version++
		}
	}
	return version, err
}
