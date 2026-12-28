package session

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// Stage is a session outside the loop: a stage, or a turn of a conversation.
type Stage struct {
	Root     string // of the worktree, where it runs
	Stage    string
	Task     string // or empty
	Message  string // the text of the stage, or what the person wrote
	Commands string // that it may run, one in each line

	// Its route.
	Adapter       string   // the path
	Model, Effort string   // empty leaves it to the tool
	Args          []string // for the agent

	Conversation bool   // it is one turn, and Answer starts the next one
	Screen       bool   // the agent uses the terminal of spl itself, and nobody hears what it does
	Resume       string // the ID of the conversation that it goes on with, or empty

	Spl string // the path of spl, which an adapter starts to read what its agent prints

	Timeout time.Duration // after which it is stopped, or 0
	Watcher Watcher       // or nil. It is for this session alone
}

// stageProcess is the adapter of a stage, and all that it starts. They have a process group of their own.
type stageProcess struct {
	cmd    *exec.Cmd
	mark   mark
	screen *screen // that the agent has, or nil

	mutex  sync.Mutex
	reaped bool // the ID can belong to another process by now
	alone  bool // nobody can say if it still does, so only the adapter itself gets a signal
}

// Start starts a stage or a turn. It is ErrBusy while the worktree has a session, also one of another program.
func (s *Service) Start(stage Stage) (*Session, error) {
	directory, err := gitDirectory(stage.Root)
	if err != nil {
		return nil, err
	}
	release, err := s.claim(directory)
	if err != nil {
		return nil, err
	}
	locked, err := lock(directory)
	if err != nil {
		release()
		return nil, err
	}
	session, err := s.runStage(stage, locked, release)
	if err != nil {
		unlock(locked)
		locked.Close()
		release()
	}
	return session, err
}

// Answer starts the next turn of a conversation with what the person wrote. It has the route of the last turn, which has
// to be over.
func (s *Service) Answer(last *Session, message string) (*Session, error) {
	switch {
	case last.stage == nil || !last.stage.Conversation:
		return nil, errors.New("this session is no conversation, so it takes no answer")
	case !last.over():
		return nil, fmt.Errorf("the agent has not finished its turn: %w", ErrBusy)
	case last.ID() == "":
		return nil, errors.New("the tool did not say which conversation this is, so it cannot go on")
	}
	next := *last.stage
	next.Message, next.Resume, next.Watcher = message, last.ID(), nil
	return s.Start(next)
}

func (s *Service) runStage(stage Stage, locked *os.File, release func()) (*Session, error) {
	session := newSession(&stage, redact.New(os.Environ()))
	file, err := privateFile(stage.Root)
	if err != nil {
		return nil, err
	}
	if stage.Watcher != nil {
		session.watcher = stage.Watcher
	}
	variables, err := session.watcher.Begin()
	if err != nil {
		file.Remove()
		return nil, err
	}
	process := &stageProcess{mark: newMark()}
	outputs, err := process.start(stage, variables, file, locked)
	if err != nil {
		session.watcher.Started(time.Now(), err)
		file.Remove()
		return nil, err
	}
	session.says(session.watcher.Started(time.Now(), nil))
	session.ask = func() {
		process.signal(syscall.SIGTERM)
		time.AfterFunc(s.stagePatience(), func() { process.signal(syscall.SIGKILL) })
	}
	stop := func() bool { return true }
	if stage.Timeout > 0 {
		stop = time.AfterFunc(stage.Timeout, func() { session.asks(&session.late) }).Stop
	}
	feed := newFeed(session, file, false)
	go feed.run()
	var copied sync.WaitGroup
	for _, output := range outputs {
		copied.Go(func() {
			defer output.File.Close()
			session.prints(output)
		})
	}
	go func() {
		end := process.wait()
		stop()
		end.Stopped, end.TimedOut = session.stopped.Load(), session.late.Load()
		for _, output := range outputs {
			output.End() // only something that nobody could find still has it open
		}
		copied.Wait()
		feed.finish()
		file.Remove()
		lines, end := session.watcher.End(end)
		session.says(lines)
		if end.Problem == nil {
			unlock(locked)
		}
		locked.Close()
		release()
		session.ends(feed, end)
	}()
	return session, nil
}

// start starts the adapter, and has its stdout and stderr.
func (p *stageProcess) start(stage Stage, variables []string, file *store.PrivateFile, locked *os.File) (outputs []*agents.Pipe, err error) {
	message, err := typed(filepath.Dir(file.Path), stage.Message)
	if err != nil {
		return nil, err
	}
	defer message.Close()
	p.cmd = exec.Command(stage.Adapter, stage.Args...)
	p.cmd.Dir, p.cmd.Stdin = stage.Root, message
	p.cmd.Env = append(stage.environment(os.Environ()), agents.EventsVariable+"="+file.Path, p.mark.variable())
	p.cmd.Env = append(p.cmd.Env, variables...)
	p.cmd.ExtraFiles = []*os.File{locked}
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if stage.Screen {
		return nil, p.startOnScreen()
	}
	var ours, theirs []*os.File
	defer func() { closeAll(theirs) }()
	for _, stream := range []*io.Writer{&p.cmd.Stdout, &p.cmd.Stderr} {
		reader, writer, err := os.Pipe()
		if err != nil {
			closeAll(ours)
			return nil, err
		}
		ours, theirs, *stream = append(ours, reader), append(theirs, writer), writer
		outputs = append(outputs, &agents.Pipe{File: reader})
	}
	if err := p.cmd.Start(); err != nil {
		closeAll(ours)
		return nil, err
	}
	return outputs, nil
}

func closeAll(files []*os.File) {
	for _, file := range files {
		file.Close()
	}
}

// typed is a file with the text for stdin, which is gone from its directory already. With a pipe spl would have to wait
// for an adapter that does not read.
func typed(directory, text string) (*os.File, error) {
	file, err := os.CreateTemp(directory, "message-*")
	if err != nil {
		return nil, err
	}
	_, err = file.WriteString(text)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err = errors.Join(err, os.Remove(file.Name())); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

const (
	pushes  = "url.push-is-blocked://.pushInsteadOf" // makes Git replace every URL that it pushes to
	settled = "GIT_CONFIG_COUNT"
)

// environment is what run_session in scripts/loop/session.sh gives a session, with its route. What else is there for an
// adapter is about another one.
func (s Stage) environment(from []string) []string {
	var variables []string
	count := 0
	for _, entry := range from {
		name, value, _ := strings.Cut(entry, "=")
		switch {
		case strings.HasPrefix(name, "PL_"):
		case name == settled:
			count, _ = strconv.Atoi(value) // Git refuses to run if it is no number
		default:
			variables = append(variables, entry)
		}
	}
	interactive := ""
	switch {
	case s.Screen:
		interactive = "screen"
	case s.Conversation:
		interactive = "turn"
	}
	number := strconv.Itoa(count)
	return append(variables, "PL_TASK="+s.Task, "PL_STAGE="+s.Stage, "PL_ALLOWED_COMMANDS="+s.Commands,
		"PL_MODEL="+s.Model, "PL_EFFORT="+s.Effort, "PL_INTERACTIVE="+interactive, "PL_RESUME="+s.Resume,
		agents.ReaderVariable+"="+s.Spl,
		settled+"="+strconv.Itoa(count+1), "GIT_CONFIG_KEY_"+number+"="+pushes, "GIT_CONFIG_VALUE_"+number+"=")
}

// quiet is how long nothing comes until a person sees the last lines too. The writer holds them back, because a secret
// can go over more than one line.
const quiet = 200 * time.Millisecond

// prints adds the lines of a stream until its end.
func (s *Session) prints(from io.Reader) {
	lines := &printed{session: s, of: &name{s.stage.Task, s.stage.Stage}}
	to := &live{to: s.secrets.NewWriter(lines)}
	ended := make(chan struct{})
	var flushes sync.WaitGroup
	flushes.Go(func() { to.flushes(ended) })
	io.Copy(to, from) // an error is the end too
	close(ended)
	flushes.Wait()
	to.end()
	lines.end()
}

// longestLine is how long a line may be. A longer one is left out: it could go on for ever, and a cut can hide that a
// part of it is a secret.
const longestLine = 1 << 20

func leftOut(bytes int) string { return fmt.Sprintf("[a line of %d bytes is left out]", bytes) }

// live is a writer whose lines do not wait for more.
type live struct {
	mutex sync.Mutex
	to    *redact.Writer
	fresh bool   // something came since the last look
	line  []byte // what came after the last line break
	long  int    // how much of that is gone, because it is too long
}

func (l *live) Write(piece []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.fresh = true
	size := len(piece)
	for {
		line, rest, whole := bytes.Cut(piece, []byte("\n"))
		if l.line = append(l.line, line...); l.long > 0 || len(l.line) > longestLine {
			l.long += len(l.line)
			l.line = l.line[:0]
		}
		if !whole {
			return size, nil
		}
		l.passes("\n")
		piece = rest
	}
}

// passes passes on a line with its end.
func (l *live) passes(end string) {
	if l.long > 0 {
		l.line = append(l.line[:0], leftOut(l.long)...)
		l.long = 0
	}
	l.to.Write(append(l.line, end...)) // nobody after it has an error
	l.line = l.line[:0]
}

func (l *live) end() {
	l.passes("")
	l.to.Close()
}

func (l *live) flushes(ended <-chan struct{}) {
	ticker := time.NewTicker(quiet)
	defer ticker.Stop()
	for {
		select {
		case <-ended:
			return
		case <-ticker.C:
			l.mutex.Lock()
			if !l.fresh {
				l.to.Flush()
			}
			l.fresh = false
			l.mutex.Unlock()
		}
	}
}

// printed adds an event for each line that is written to it.
type printed struct {
	session *Session
	of      *name // the session of the agent that it is from
	line    []byte
}

func (p *printed) Write(piece []byte) (int, error) {
	size := len(piece)
	for {
		line, rest, whole := bytes.Cut(piece, []byte("\n"))
		p.line = append(p.line, line...)
		if !whole {
			break
		}
		p.add()
		piece = rest
	}
	return size, nil
}

func (p *printed) end() {
	if len(p.line) > 0 {
		p.add()
	}
}

func (p *printed) add() {
	p.session.add(Event{At: time.Now(), Task: p.of.task, Stage: p.of.stage, Printed: new(string(p.line))})
	p.line = p.line[:0]
}

// signal sends a signal to the group of the adapter, unless the adapter is gone.
func (p *stageProcess) signal(one syscall.Signal) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	switch {
	case p.alone:
		p.cmd.Process.Signal(one)
	case !p.reaped:
		syscall.Kill(-p.cmd.Process.Pid, one) // an error means that nobody is left
	}
}

// wait waits for the end of the adapter, and ends what it left behind. While the adapter is dead but not reaped, nobody
// else can get its ID, which is also the one of the group.
func (p *stageProcess) wait() (end End) {
	if exited(p.cmd.Process.Pid, p.goesOn) {
		p.signal(syscall.SIGKILL)
		end.Problem = p.mark.clean(p.cmd.Process.Pid)
		p.mutex.Lock()
		defer p.mutex.Unlock()
	} else {
		p.mutex.Lock()
		p.alone = true
		p.mutex.Unlock()
	}
	p.screen.takeBack()
	_ = p.cmd.Wait() // the exit code says all that the error does
	p.reaped = true  // nobody reads it if the adapter is alone
	end.Code = codeOf(p.cmd.ProcessState.Sys().(syscall.WaitStatus))
	return end
}
