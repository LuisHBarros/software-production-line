package loop

import (
	"errors"
	"os"
	"sync"
	"syscall"
	"time"
)

const (
	// ahead is how much output may wait to be printed. With more, spl stops to read, and then the loop has
	// to wait, as it would without spl. It is not more, because all of it still comes after Ctrl+C.
	ahead = 1 << 20

	// farewell is how long the loop may still print after its terminal is gone. It gets a signal then, and
	// its last line says how it ended. That is more than it gives a session to end.
	farewell = 5 * time.Second
)

// printer prints in its own time, so that a terminal that is paused, for example with Ctrl+S, does not keep
// spl from hearing what the loop does. The state files that belong to a line are soon gone.
type printer struct {
	to     *os.File
	refuse func() // lets the loop see that nobody takes its output any more

	mutex   sync.Mutex
	changed sync.Cond
	waiting []byte
	ended   bool // nothing more comes
	broken  bool // nothing can be printed any more
	printed chan struct{}
}

func newPrinter(to *os.File, refuse func()) *printer {
	p := &printer{to: to, refuse: refuse, printed: make(chan struct{})}
	p.changed.L = &p.mutex
	go p.run()
	return p
}

// add takes a piece of the output, and returns how long it had to wait for the earlier ones.
func (p *printer) add(piece []byte) (waited time.Duration) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for begin := time.Now(); len(p.waiting) >= ahead && !p.broken; waited = time.Since(begin) {
		p.changed.Wait()
	}
	if !p.broken {
		p.waiting = append(p.waiting, piece...)
		p.changed.Broadcast()
	}
	return waited
}

// end waits until everything is printed.
func (p *printer) end() {
	p.mutex.Lock()
	p.ended = true
	p.changed.Broadcast()
	p.mutex.Unlock()
	<-p.printed
}

func (p *printer) run() {
	defer close(p.printed)
	var pieces []byte
	for {
		if pieces = p.next(pieces[:0]); len(pieces) == 0 {
			return
		}
		if _, err := p.to.Write(pieces); err != nil {
			p.breaks(err)
			return
		}
	}
}

// next has all that waits, and nothing after the end. What comes from then on goes into the other buffer.
func (p *printer) next(other []byte) []byte {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for len(p.waiting) == 0 && !p.ended {
		p.changed.Wait()
	}
	pieces := p.waiting
	p.waiting = other
	p.changed.Broadcast()
	return pieces
}

// breaks gives up. The loop gets an error the next time that it prints, as it would without spl.
func (p *printer) breaks(err error) {
	p.mutex.Lock()
	p.broken, p.waiting = true, nil
	p.changed.Broadcast()
	p.mutex.Unlock()
	if errors.Is(err, syscall.EIO) { // the terminal is gone
		time.AfterFunc(farewell, p.refuse)
		return
	}
	p.refuse()
}
