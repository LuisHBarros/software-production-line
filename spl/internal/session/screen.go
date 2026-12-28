package session

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// screen is the terminal of spl while an agent has it. The adapter is in the foreground then, as a program that a shell
// starts, so Ctrl+C reaches only the agent.
type screen struct {
	terminal *os.File
	group    int         // the process group that had it before
	modes    *term.State // an agent that is killed can leave others
}

// newScreen opens the terminal. Whatever has it has to let go of it before.
func newScreen() (*screen, error) {
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("there is no terminal for the agent: %w", err)
	}
	s := &screen{terminal: terminal}
	if s.group, err = unix.IoctlGetInt(int(terminal.Fd()), unix.TIOCGPGRP); err == nil {
		s.modes, err = term.GetState(int(terminal.Fd()))
	}
	if err != nil {
		terminal.Close()
		return nil, err
	}
	return s, nil
}

// startOnScreen starts the adapter with the terminal.
func (p *stageProcess) startOnScreen() (err error) {
	if p.screen, err = newScreen(); err != nil {
		return err
	}
	p.cmd.Stdout, p.cmd.Stderr = p.screen.terminal, p.screen.terminal
	p.cmd.SysProcAttr.Foreground, p.cmd.SysProcAttr.Ctty = true, int(p.screen.terminal.Fd())
	if err := p.cmd.Start(); err != nil {
		p.screen.takeBack()
		return err
	}
	return nil
}

// goesOn wakes an agent that a person has stopped with Ctrl+Z. No shell waits for it, so nobody else would, and the
// terminal would be dead.
func (p *stageProcess) goesOn() {
	if p.screen == nil {
		return
	}
	p.screen.give(p.cmd.Process.Pid)
	p.signal(syscall.SIGCONT)
}

// takeBack gives the terminal back to whoever had it, as it was. Without a screen it does nothing. It fails only if the
// terminal is gone, and then nobody needs it.
func (s *screen) takeBack() {
	if s != nil {
		s.give(s.group)
		term.Restore(int(s.terminal.Fd()), s.modes)
		s.terminal.Close()
	}
}

// give brings a process group to the foreground. Whoever does that from the background gets a signal that would stop spl.
func (s *screen) give(group int) {
	signal.Ignore(syscall.SIGTTOU)
	defer signal.Reset(syscall.SIGTTOU)
	unix.IoctlSetPointerInt(int(s.terminal.Fd()), unix.TIOCSPGRP, group)
}
