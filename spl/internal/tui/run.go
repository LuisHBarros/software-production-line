package tui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

// stopMsg is a signal that ends spl: somebody ends the program, or the terminal is closed.
type stopMsg struct{ signal os.Signal }

// Run shows the app until it ends, and returns the last decision or an empty text. If spl is writing a decision when a
// signal comes, or when the terminal is gone, it takes that back first. A session that still runs or starts then is
// cancelled, because nobody would see it any more, and a new feature is made completely. The error says why spl ended, why
// nothing was decided, what is left to do after the decision or the session, or that there is a new feature that nobody has
// seen.
func Run(app tea.Model) (decided string, err error) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals) // after everything else, so no second one ends spl in the middle of it
	program := tea.NewProgram(app, tea.WithoutSignalHandler())
	ended := make(chan struct{})
	go func() {
		if got := stopped(signals, ended); got != nil {
			program.Send(stopMsg{got})
		}
	}()
	last, err := program.Run()
	close(ended)
	m, ok := last.(model)
	if !ok {
		return "", err
	}
	m = m.settle()
	if m.stopped != nil { // what the terminal says after that is no news
		err = fmt.Errorf("stopped by a signal: %s", m.stopped)
	}
	return m.decided.text, errors.Join(err, m.left(), m.talk.stop(), m.follow.stop(), m.step.stop(m.directory), m.begin.wait())
}

// often is how long the app can go on without its terminal.
const often = time.Second

// stopped waits for a signal, and is nil if the app ends before it. If the program that has the terminal lives on after
// it, nobody gets a signal, so a terminal that is gone counts as one.
func stopped(signals <-chan os.Signal, ended <-chan struct{}) os.Signal {
	stdin := int(os.Stdin.Fd())
	hadTerminal := term.IsTerminal(stdin)
	ticker := time.NewTicker(often)
	defer ticker.Stop()
	for {
		select {
		case got := <-signals:
			return got
		case <-ended:
			return nil
		case <-ticker.C:
			if hadTerminal && !term.IsTerminal(stdin) {
				return syscall.SIGHUP
			}
		}
	}
}

// settle waits for the end of a decision that the app has left behind, because it ends at once without a terminal.
func (m model) settle() model {
	if writing := m.decision.writing; writing != nil {
		writing.stop()
		m.decision.quitting = true
		next, _ := m.setDecided(writing.wait())
		m = next.(model)
		m.decision.quitting = true // whatever still runs
	}
	return m
}

// left is what the person has to know after the end, or nil. On the home screen they have seen it, unless spl ended in
// the middle of the decision.
func (m model) left() error {
	switch {
	case !m.alone && !m.decision.quitting:
		return nil
	case m.decided.problem != "":
		return errors.New(m.decided.problem)
	case m.decision.half != nil:
		return m.decision.half
	}
	return nil
}
