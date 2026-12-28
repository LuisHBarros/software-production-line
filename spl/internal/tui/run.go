package tui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

// stopMsg is a signal that ends spl: somebody ends the program, or the terminal is closed.
type stopMsg struct{ signal os.Signal }

// Run shows the app until it ends, and returns the last decision or an empty text. If spl is writing a decision when a
// signal comes, or when the terminal is gone, it takes that back first. A
// new feature is made completely. The error says why spl ended, why nothing was decided, what is left to do after the
// decision, or that there is a new feature that nobody has seen.
func Run(app tea.Model) (decided string, err error) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals) // after everything else, so no second one ends spl in the middle of it
	program := tea.NewProgram(app, tea.WithoutSignalHandler())
	ended := make(chan struct{})
	go func() {
		select {
		case got := <-signals:
			program.Send(stopMsg{got})
		case <-ended:
		}
	}()
	last, err := program.Run()
	close(ended)
	m, ok := last.(model)
	if !ok {
		return "", err
	}
	m = m.settle()
	m.talk.stop()
	if m.stopped != nil { // what the terminal says after that is no news
		err = fmt.Errorf("stopped by a signal: %s", m.stopped)
	}
	return m.decided.text, errors.Join(err, m.left(), m.begin.wait())
}

// settle waits for the end of a decision that the app has left behind, because it ends at once without a terminal.
func (m model) settle() model {
	if writing := m.decision.writing; writing != nil {
		writing.stop()
		m.decision.quitting = true
		next, _ := m.setDecided(writing.wait())
		return next.(model)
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
