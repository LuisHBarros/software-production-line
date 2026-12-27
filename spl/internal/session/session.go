// Package session starts, shows, answers and stops the sessions of spl: a stage, a turn of a conversation, or the loop
// with all of its sessions. The functions are empty so far.
package session

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

var (
	ErrBusy = errors.New("another session is still running in this worktree")
	errTodo = errors.New("nothing starts a session yet")
)

type Service struct{ StagePatience, LoopPatience time.Duration }

type Stage struct {
	Root, Stage, Task, Message, Commands string
	Adapter, Model, Effort               string
	Args                                 []string
	Conversation                         bool
	Resume, Spl                          string
}

type Loop struct {
	loop.Loop
	Root     string
	Recorder *loop.Recorder
	Missed   error
}

type Event struct {
	At          time.Time
	Task, Stage string
	Agent       *agents.Event
	Loop        *loop.Line
	Printed     *string
	Missed      int
	End         *End
}

type End struct {
	Code            int
	Stopped         bool
	Missed, Problem error
}

type Session struct{ size int }

func (s *Service) Start(Stage) (*Session, error)             { return nil, errTodo }
func (s *Service) StartLoop(Loop) (*Session, error)          { return nil, errTodo }
func (s *Service) Answer(*Session, string) (*Session, error) { return nil, errTodo }

func (s *Session) Next(context.Context, int) ([]Event, int) { return nil, 0 }
func (s *Session) Wait() End                                { return End{} }
func (s *Session) Stop() error                              { return nil }
func (s *Session) add(Event)                                {}

func newSession(*Stage, *redact.Secrets) *Session { return &Session{} }

const most = 64 << 20

type feed struct{}

func newFeed(*Session, *store.PrivateFile) *feed { return &feed{} }
func (f *feed) hears(time.Time, loop.Line)       {}
func (f *feed) passes()                          {}
func (f *feed) agents(bool)                      {}

type stageProcess struct {
	cmd    *exec.Cmd
	mark   mark
	reaped bool
}

func (p *stageProcess) signal(syscall.Signal) {}

type mark string

func newMark() mark            { return "" }
func (m mark) clean(int) error { return nil }
