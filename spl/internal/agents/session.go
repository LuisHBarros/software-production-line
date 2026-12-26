package agents

import (
	"os"
	"syscall"
)

// Session is one session of an agent whose tokens and cost are wanted.
type Session struct {
	Tool    string   // the name of the adapter
	Command []string // the agent and its arguments, as the adapter starts it without this
	Task    string
	Stage   string
	File    string // that gets the line

	Stdin, Stdout, Stderr *os.File
}

// End is how the agent ended.
type End struct {
	Code   int            // as a shell shows it
	Signal syscall.Signal // that ended it, or 0
}

// Run is not there yet.
func (s Session) Run() (End, error) { return End{}, nil }
