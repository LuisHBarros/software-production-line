package agents

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/visible"
)

// Session is one session of an agent whose tokens and cost are wanted. The agent prints for a program then, and
// Session shows a person what the agent says and appends a line with its Usage to a file.
//
// An adapter becomes this, so everything else is as if the agent ran alone: its input, its stderr, the signals
// and the exit code.
type Session struct {
	Tool    string   // the name of the adapter
	Command []string // the agent and its arguments, as the adapter starts it without this
	Task    string
	Stage   string
	File    string // that gets the line
	Events  string // the file that gets the events, or empty if nobody wants them

	Stdin, Stdout, Stderr *os.File
}

// format is what an agent prints for programs.
type format interface {
	// show takes a line with an object in JSON. It returns the words in it for stdout, and those about the
	// progress for stderr. It is false if the line is not one of this format.
	show(line []byte) (words, progress string, ok bool)
	// last is what a person sees on stdout at the end.
	last() string
	// usage has what is known after the agent ended with this exit code.
	usage(code int) Usage
}

// formats has the format of each agent, and the arguments that ask for it. It is false if a person has asked for
// a format of their own. Then the arguments stay as they are, and the agent prints what it prints.
var formats = map[string]func(command []string) (asking []string, ours bool, read format){
	"claude": claudeFormat,
	"codex":  codexFormat,
}

// End is how the agent ended.
type End struct {
	Code   int            // as a shell shows it
	Signal syscall.Signal // that ended it, or 0
}

// Run runs the session. An error means that nothing was started.
func (s Session) Run() (End, error) {
	find, ok := formats[s.Tool]
	if !ok || len(s.Command) == 0 {
		return End{}, fmt.Errorf("spl does not know what the agent %q prints", s.Tool)
	}
	command, ours, read := find(s.Command)
	events := s.record()
	defer events.close()
	how, err := s.run(command, &screen{session: s, format: read, ours: ours, events: events})
	if err != nil {
		return End{}, err
	}
	usage := read.usage(how.Code)
	usage.Task, usage.Stage, usage.Tool = unlessEmpty(s.Task), unlessEmpty(s.Stage), &s.Tool
	// The file can be gone if the loop was killed, and then nobody wants the line.
	if err := usage.appendTo(s.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.say("warning: the tokens and the cost of this session are unknown: %v", err)
	}
	if events != nil {
		events.add(closing(how, events.ending(), usage)...)
	}
	return how.End, nil
}

// result is all that is known about the process of an agent after it ended.
type result struct {
	End
	stopped bool  // by a signal to spl, before its work was done
	problem error // why the agent could not start
}

// say prints a message of spl itself, and not of the agent. An error quotes a path, which can be from a cloned
// repository.
func (s Session) say(format string, args ...any) {
	fmt.Fprintf(s.Stderr, "spl: %s\n", visible.Lines(fmt.Sprintf(format, args...)))
}

func unlessEmpty(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func (s Session) run(command []string, to *screen) (result, error) {
	ours, its, err := os.Pipe()
	if err != nil {
		return result{}, err
	}
	defer ours.Close()
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGQUIT)
	// Then a write that nobody reads is an error, and does not end spl.
	signal.Notify(signals, syscall.SIGPIPE)
	defer func() {
		signal.Stop(signals)
		close(signals)
	}()

	cmd, err := s.start(command, its)
	its.Close()
	if err != nil {
		s.say("%v", err)
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return result{End: End{Code: 127}, problem: err}, nil
		}
		return result{End: End{Code: 126}, problem: err}, nil
	}
	stopped := make(chan struct{})
	go func() {
		stop := sync.OnceFunc(func() { close(stopped) })
		for received := range signals {
			if received != syscall.SIGPIPE {
				stop()
				cmd.Process.Signal(received) // an error means that it has ended
			}
		}
	}()

	from := &Pipe{File: ours}
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		to.copies(from)
		ours.Close() // the agent sees that nobody takes its output any more
	}()
	_ = cmd.Wait() // the exit code says all that the error does
	from.End()
	<-copied
	state := cmd.ProcessState.Sys().(syscall.WaitStatus)
	end := End{Code: state.ExitStatus()}
	if state.Signaled() {
		end = End{Code: 128 + int(state.Signal()), Signal: state.Signal()}
	}
	return result{End: end, stopped: to.events.cancelled(end, stopped)}, nil
}

// start starts the agent as exec of Bash does in the adapter without spl.
func (s Session) start(command []string, stdout *os.File) (*exec.Cmd, error) {
	// The adapter names the agent as a shell does, so it is looked up in PATH.
	cmd := exec.Command(command[0], command[1:]...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil // Bash also takes one from a relative or empty entry
	}
	err := s.startAs(cmd, stdout)
	if errors.Is(err, syscall.ENOEXEC) {
		// Bash runs a file itself if it does not say what runs it. The adapters find Bash in the same way.
		cmd = exec.Command("/usr/bin/env", append([]string{"bash", "--", cmd.Path}, command[1:]...)...)
		err = s.startAs(cmd, stdout)
	}
	return cmd, err
}

func (s Session) startAs(cmd *exec.Cmd, stdout *os.File) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.Stdin, stdout, s.Stderr
	cmd.Env = WithoutUsage(os.Environ())
	return cmd.Start()
}

// WithoutUsage is an environment without the variables for the usage and the events. What an agent or a check
// starts could write lines too.
func WithoutUsage(environment []string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == FileVariable || name == ReaderVariable || name == EventsVariable
	})
}

const (
	// silence is how long nothing comes any more after the agent has ended, although something that it left
	// behind keeps its output open.
	silence = 100 * time.Millisecond
	// held is more than the kernel holds for a reader. More is new, and not from the agent.
	held = 1 << 20
)

// Pipe is the output of a program. It ends with that program, also if something else still has it open.
type Pipe struct {
	File  *os.File
	ended atomic.Bool
	rest  int // how much came after the end
}

// End says that the program has ended. What it printed before can still be read.
func (p *Pipe) End() {
	p.ended.Store(true)
	p.File.SetReadDeadline(time.Now().Add(silence)) // for a read that waits already
}

func (p *Pipe) Read(buffer []byte) (int, error) {
	if p.ended.Load() {
		if p.rest > held {
			return 0, io.EOF
		}
		p.File.SetReadDeadline(time.Now().Add(silence))
	}
	n, err := p.File.Read(buffer)
	if p.ended.Load() {
		p.rest += n
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = io.EOF
	}
	return n, err
}

// screen shows a person what the agent prints.
type screen struct {
	session Session
	format  format
	ours    bool // it shows the words, and otherwise everything as it comes
	events  *recorder
}

// longest is how much of a line in JSON is kept. The result of a tool can have images.
const longest = 16 << 20

// copies ends early if nobody takes the output any more.
func (s *screen) copies(from io.Reader) {
	lines := bufio.NewReaderSize(from, 64<<10)
	for {
		first, err := lines.Peek(1)
		if err != nil {
			break
		}
		if first[0] == '{' {
			err = s.object(lines)
		} else {
			err = s.plain(lines)
		}
		if err != nil {
			return
		}
	}
	if s.ours {
		io.WriteString(s.session.Stdout, s.format.last())
	}
}

// plain passes on a line that is not in JSON, piece by piece.
func (s *screen) plain(lines *bufio.Reader) error {
	var line []byte // for the events, which have one of it
	for {
		piece, err := lines.ReadSlice('\n')
		if _, err := s.session.Stdout.Write(piece); err != nil {
			return err
		}
		if s.events != nil && len(line) <= longestText {
			line = append(line, piece...)
		}
		if err != bufio.ErrBufferFull {
			s.events.says(string(line))
			return nil // the end of the line, or of everything
		}
	}
}

// object reads a line that starts as an object.
func (s *screen) object(lines *bufio.Reader) error {
	var line []byte
	for {
		piece, err := lines.ReadSlice('\n')
		if !s.ours {
			if _, err := s.session.Stdout.Write(piece); err != nil {
				return err
			}
		}
		if len(line) <= longest {
			line = append(line, piece...)
		}
		if err != bufio.ErrBufferFull {
			break
		}
	}
	if len(line) > longest {
		return nil
	}
	s.events.object(line)
	words, progress, ok := s.format.show(line)
	if !s.ours {
		return nil
	}
	if !ok {
		words = string(line)
	}
	_, problem := io.WriteString(s.session.Stderr, progress)
	_, err := io.WriteString(s.session.Stdout, words)
	return errors.Join(problem, err)
}

// lineOf is a text that ends its line, or nothing.
func lineOf(text string) string {
	if text == "" || strings.HasSuffix(text, "\n") {
		return text
	}
	return text + "\n"
}
