// Package loop runs scripts/ralph.sh and records what it does. The loop behaves as without spl: it gets
// the same arguments, input and signals, and its output and exit code are passed on.
package loop

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"
)

// Loop is a start of scripts/ralph.sh.
type Loop struct {
	Script    string // the path of ralph.sh
	Directory string // where it starts
	Args      []string
	Spl       string   // the path of spl, which an adapter starts to read what its agent prints
	Routed    bool     // the adapter asks spl for the route of each session
	Feature   string   // its directory, for the adapter that asks for the routes
	Variables []string // for the environment of the loop, like NAME=value

	Stdin, Stdout, Stderr *os.File

	// For whoever watches the loop. Each can be nil.
	Started func()                        // is told once the loop runs
	Heard   func(at time.Time, line Line) // gets what the recorder hears. It must not take long
	Printed func(line string)             // gets each line of both outputs, after what the recorder hears in it. The same
	Stop    <-chan os.Signal              // has a signal for the loop. SIGKILL goes to it at once
}

// Run runs the loop, and returns its exit code as a shell shows it. The recorder is nil if the run is not
// to be recorded, and missed says why something is not in the database. An error means that the loop
// could not start.
func (l Loop) Run(recorder *Recorder) (code int, missed, err error) {
	var outputs [2]*output
	hear := l.hearers(recorder)
	for i, to := range []*os.File{l.Stdout, l.Stderr} {
		if outputs[i], err = newOutput(to, hear[i]); err != nil {
			return 0, nil, err
		}
		defer outputs[i].ours.Close()
		defer outputs[i].loops.Close()
	}
	cmd := exec.Command(l.Script, l.Args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = l.Directory, l.Stdin, outputs[0].loops, outputs[1].loops
	usage := recorder.usageFile()
	defer usage.remove()
	events := recorder.eventsFile()
	defer events.remove()
	cmd.Env = append(events.environment(usage.routing(usage.environment(l.Spl), l)), l.Variables...)

	signals := catch()
	defer func() {
		signal.Stop(signals)
		close(signals)
	}()
	begin := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, nil, err
	}
	if recorder != nil {
		recorder.terminal = term.IsTerminal(int(l.Stdin.Fd()))
		recorder.heard = l.Heard
		recorder.started(begin)
	}
	if l.Started != nil {
		l.Started()
	}
	go l.passesOn(signals, &passed{process: cmd.Process, outputs: outputs, recorder: recorder})

	var copies sync.WaitGroup
	for _, out := range outputs {
		out.loops.Close()
		out.printer = newPrinter(out.to, func() { out.ours.Close() })
		copies.Go(out.copies)
	}
	// The exit code says all that the error does.
	_ = cmd.Wait()
	for _, out := range outputs {
		out.stop()
	}
	copies.Wait()
	state := cmd.ProcessState.Sys().(syscall.WaitStatus)
	code = state.ExitStatus()
	if state.Signaled() {
		code = 128 + int(state.Signal())
	}
	// At the same time, because a terminal can still be paused.
	recorded := make(chan error, 1)
	go func() {
		if recorder != nil {
			recorded <- recorder.ended(state, code)
		}
		close(recorded)
	}()
	for _, out := range outputs {
		out.printer.end()
		out.handOver()
	}
	missed = <-recorded
	return code, missed, nil
}

// hearers are those of stdout and stderr.
func (l Loop) hearers(recorder *Recorder) (hear [2]hearer) {
	if recorder != nil {
		hear = [2]hearer{recorder.output, recorder.problem}
	}
	if l.Printed == nil {
		return hear
	}
	for i, first := range hear {
		hear[i] = func(line string, late bool) {
			if first != nil {
				first(line, late)
			}
			l.Printed(line)
		}
	}
	return hear
}

// catch gets the signals that would end spl before the loop. What spl was started to ignore, as with
// nohup, stays ignored, also for the loop.
func catch() chan os.Signal {
	signals := make(chan os.Signal, 8)
	for _, one := range []os.Signal{syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGQUIT} {
		if !signal.Ignored(one) {
			signal.Notify(signals, one)
		}
	}
	// Then a write that nobody reads is an error, and does not end spl.
	signal.Notify(signals, syscall.SIGPIPE, syscall.SIGWINCH)
	return signals
}

// afterItsOwn is much longer than the loop takes to hear a signal and to ignore the next ones.
const afterItsOwn = 250 * time.Millisecond

// passed is where the signals go.
type passed struct {
	process  *os.Process
	outputs  [2]*output
	recorder *Recorder
	last     time.Time // when the last one reaches the loop
}

// passesOn passes on the signals that spl gets, and those of whoever watches the loop.
func (l Loop) passesOn(signals <-chan os.Signal, to *passed) {
	for {
		select {
		case received, ok := <-signals:
			if !ok {
				return
			}
			to.passOn(received)
		case wanted := <-l.Stop:
			to.passOn(wanted)
		}
	}
}

// passOn does what a signal is for.
func (p *passed) passOn(received os.Signal) {
	switch received {
	case syscall.SIGPIPE:
	case syscall.SIGWINCH:
		for _, out := range p.outputs {
			if out.resized != nil {
				out.resized()
			}
		}
	case syscall.SIGKILL:
		p.process.Kill()
	default:
		p.sends(received)
	}
}

// sends passes a signal to the loop, but not at once. After Ctrl+C it has one of its own, because the terminal
// sends it to both. A second one right after that would end the next wait of its Bash, in which the session
// cleans up. Later the loop ignores it. Without a loop the signal is for spl, which has only the record to finish.
func (p *passed) sends(received os.Signal) {
	if errors.Is(p.process.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		if p.recorder != nil {
			p.recorder.hurry()
		}
		return
	}
	if p.recorder != nil && received != syscall.SIGQUIT { // Bash ignores that one, so the loop goes on
		p.recorder.asked.Store(true)
	}
	// Two that come together, one from spl and one from whoever watches, are not close to each other either.
	next := time.Now().Add(afterItsOwn)
	if after := p.last.Add(afterItsOwn); after.After(next) {
		next = after
	}
	p.last = next
	// If the loop has ended by then, it was because of its own one.
	time.AfterFunc(time.Until(next), func() { p.process.Signal(received) })
}
