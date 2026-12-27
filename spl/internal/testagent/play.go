package testagent

import (
	"bufio"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// The exit codes of a session.
const (
	fine        = 0
	failed      = 1
	misused     = 2
	unsupported = 64
	bySignal    = 128 // and the number of the signal
)

// screen is the way to talk to a person where the agent uses the terminal itself. The other one is turn.
const screen = "screen"

// capabilities are what a tool supports if the script does not say it, in the order in which they are printed.
var capabilities = [][2]string{
	{"installed", "yes"}, {"models", "any"}, {"efforts", "low, medium, high"}, {"interactive", "turn, screen"},
	{"resume", "yes"}, {"tokens", "yes"}, {"cost", "no"},
}

// The tokens of each session that ends well. Nobody knows those of the others.
const tokensIn, tokensOut = 1000, 100

// session is one session of the agent. On the screen it can have more than one turn.
type session struct {
	agent  Agent
	script Script
	stdout io.Writer
	stderr io.Writer

	turn Turn
	step Step
}

// Main plays the session that an adapter starts, and returns its exit code. The arguments are the name of the tool,
// the directory of the agent, and those that are for the agent.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		say(stderr, "usage: spl-fake-agent <tool> <directory> [arguments]\n")
		return misused
	}
	s := &session{agent: Agent{Directory: args[1]}, stdout: stdout, stderr: stderr, turn: Turn{Tool: args[0]}}
	var err error
	if s.script, err = s.agent.script(); err != nil {
		return s.breaks(err)
	}
	s.turn = Turn{
		Tool: args[0], Stage: os.Getenv("PL_STAGE"), Task: strings.TrimPrefix(os.Getenv("PL_TASK"), "-"),
		Model: os.Getenv("PL_MODEL"), Effort: os.Getenv("PL_EFFORT"), Interactive: os.Getenv("PL_INTERACTIVE"),
		Arguments: args[2:],
	}
	resume := os.Getenv("PL_RESUME")
	if os.Getenv("PL_CAPABILITIES") != "" {
		for _, one := range capabilities {
			say(stdout, one[0]+": "+s.supports(one[0])+"\n")
		}
		return fine
	}
	if option := s.unsupported(resume); option != "" {
		say(stderr, "unsupported: "+option+"\n")
		return unsupported
	}
	if os.Getenv("PL_DRY_RUN") != "" {
		say(stdout, strings.Join(s.command(resume), " ")+"\n")
		return fine
	}
	message, err := io.ReadAll(stdin)
	if err != nil {
		return s.breaks(err)
	}
	if s.turn.Interactive == screen {
		return s.talks(resume, string(message))
	}
	code, _ := s.play(resume, string(message))
	return code
}

// say prints what the agent says. It is not made safe, because that of a real agent is not either.
func say(to io.Writer, text string) { _, _ = io.WriteString(to, text) }

// supports is the value of a capability.
func (s *session) supports(name string) string {
	if value, ok := s.script.Tools[s.turn.Tool][name]; ok {
		return value
	}
	return capabilities[capability(name)][1]
}

// capability is the place of a capability in the list, or -1.
func capability(name string) int {
	return slices.IndexFunc(capabilities, func(one [2]string) bool { return one[0] == name })
}

// unsupported is the first option that the tool does not take, or empty.
func (s *session) unsupported(resume string) string {
	takes := func(name, value string) bool {
		all := s.supports(name)
		return value == "" || all == "any" || slices.Contains(project.Items(all), value)
	}
	switch {
	case !takes("models", s.turn.Model):
		return "model " + s.turn.Model
	case !takes("efforts", s.turn.Effort):
		return "effort " + s.turn.Effort
	case !takes("interactive", s.turn.Interactive):
		return "interactive " + s.turn.Interactive
	case resume != "" && s.supports("resume") != "yes":
		return "resume"
	}
	return ""
}

// command is what the dry run shows.
func (s *session) command(resume string) []string {
	command := []string{s.turn.Tool}
	for _, option := range [][2]string{
		{"--model", s.turn.Model}, {"--effort", s.turn.Effort}, {"--interactive", s.turn.Interactive}, {"--resume", resume},
	} {
		if option[1] != "" {
			command = append(command, option[0], option[1])
		}
	}
	return append(command, s.turn.Arguments...)
}

// talks has a whole conversation with the person at the terminal. It ends when the agent has no question left, or
// the person leaves.
func (s *session) talks(resume, message string) int {
	terminal, err := os.Open("/dev/tty")
	if err != nil {
		return s.breaks(fmt.Errorf("there is no terminal for the session: %w", err))
	}
	defer terminal.Close()
	typed := bufio.NewScanner(terminal)
	for {
		code, asked := s.play(resume, message)
		if !asked || !typed.Scan() {
			return code
		}
		resume, message = s.turn.Session, typed.Text()
	}
}

// featureLine is how the prompt of a stage names the directory of the feature.
var featureLine = regexp.MustCompile(`(?m)^Feature directory: (.+)$`)

// play plays one turn. It says if the agent asked something.
func (s *session) play(resume, message string) (code int, asked bool) {
	s.turn.Message = message
	if line := featureLine.FindStringSubmatch(message); line != nil {
		s.turn.Feature = line[1]
	}
	var err error
	s.turn, s.step, err = s.agent.start(s.turn, resume, s.script.Steps)
	if err != nil {
		return s.breaks(err), false
	}
	signals := make(chan os.Signal, 1)
	if s.step.Hangs {
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(signals)
	}
	s.event(event{Event: "started", Session: s.turn.Session, Model: s.turn.Model})
	if s.step.Asks != "" {
		s.answers(s.step.Asks)
		s.event(event{Event: "waiting", Text: s.step.Asks})
		s.ends(fine, "none", "")
		return fine, true
	}
	if s.step.Halfway || s.step.Hangs || s.step.Cause != "" {
		return s.stops(signals), false
	}
	work, err := s.prepare()
	if err == nil {
		err = s.does(work)
	}
	if err != nil {
		return s.breaks(err), false
	}
	s.answers(work.answer)
	s.ends(fine, "none", "")
	return fine, false
}

// stops ends the session before its work is done, as the step says.
func (s *session) stops(signals <-chan os.Signal) int {
	if s.step.Halfway {
		work, err := s.prepare()
		if err == nil {
			s.edits("started")
			err = work.half()
		}
		if err != nil {
			return s.breaks(err)
		}
	}
	cause, code := s.step.Cause, failed
	if s.step.Hangs {
		received := (<-signals).(syscall.Signal)
		cause, code = cancelled, bySignal+int(received)
	}
	if cause == "" {
		// Nothing can be said after this one.
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		select {}
	}
	s.fails(code, cause, Causes[cause])
	return code
}

// does does all the work of a stage.
func (s *session) does(work work) error {
	for _, edit := range work.edits {
		s.edits("started")
		if err := edit.all(); err != nil {
			return err
		}
		s.edits("ended")
	}
	s.turn.Done = true
	return s.agent.save(s.turn)
}

// edits reports that an edit started or ended.
func (s *session) edits(state string) { s.event(event{Event: "tool", Name: "edit", State: state}) }

// answers prints the answer of the agent.
func (s *session) answers(text string) {
	text = strings.TrimSuffix(text, "\n")
	say(s.stdout, text+"\n")
	s.event(event{Event: "output", Text: text})
}

// breaks ends a session that cannot be played, because the test or the project is not as the agent needs it.
func (s *session) breaks(err error) int {
	s.fails(failed, unknown, err.Error())
	return failed
}

func (s *session) fails(code int, cause, text string) {
	say(s.stderr, s.turn.Tool+": "+text+"\n")
	s.ends(code, cause, text)
}

// ends reports the tokens, and how the session ended.
func (s *session) ends(code int, cause, text string) {
	usage := agents.Usage{Task: known(s.turn.Task), Stage: known(s.turn.Stage), Tool: &s.turn.Tool, Model: known(s.turn.Model)}
	if code == fine {
		usage.TokensIn, usage.TokensOut = new(int64(tokensIn)), new(int64(tokensOut))
		s.event(event{Event: "usage", TokensIn: usage.TokensIn, TokensOut: usage.TokensOut})
	}
	s.append(agents.FileVariable, usage)
	s.event(event{Event: "ended", Cause: cause, Text: text})
}

func known(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// event is a line of PL_SESSION_FILE.
type event struct {
	Version   int    `json:"v"`
	Event     string `json:"event"`
	Session   string `json:"session,omitzero"`
	Model     string `json:"model,omitzero"`
	Name      string `json:"name,omitzero"`
	State     string `json:"state,omitzero"`
	TokensIn  *int64 `json:"tokens_in,omitzero"`
	TokensOut *int64 `json:"tokens_out,omitzero"`
	Cause     string `json:"cause,omitzero"`
	Text      string `json:"text,omitzero"`
}

func (s *session) event(one event) {
	one.Version = 1
	s.append("PL_SESSION_FILE", one)
}

// append adds a line of JSON to the file that a variable names. Without the variable nobody wants it.
func (s *session) append(variable string, line any) {
	path := os.Getenv(variable)
	if path == "" {
		return
	}
	text, err := json.Marshal(line)
	if err == nil {
		var file *os.File
		if file, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, err = file.Write(append(text, '\n'))
			err = errors.Join(err, file.Close())
		}
	}
	if err != nil {
		say(s.stderr, fmt.Sprintf("%s: %s: %v\n", cmp.Or(s.turn.Tool, "agent"), variable, err))
	}
}
