package loop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

const (
	// mostWaiting is how much of the output may wait for the disk. With more, the log ends.
	mostWaiting = 16 << 20

	// tooFast is then the last line. The log does not go on after a gap, because nobody could tell there
	// what belongs to a private key.
	tooFast = "[the log ends here, because the output came faster than it could be written]"
)

// sessionLog is the file with what a session and its checks print. A goroutine of its own takes the secrets
// out and writes, so that the loop never waits for the disk.
type sessionLog struct {
	file    *os.File
	secrets *redact.Secrets

	mutex   sync.Mutex
	changed sync.Cond
	waiting []byte
	ended   bool // nothing more comes
	full    bool // the output was too fast
	broken  bool // the file takes nothing any more

	written chan struct{}
	problem error // once everything is written
}

// createLog makes the file for a session, which only the owner can read. The name says when it started.
func createLog(directory string, at time.Time, task, stage string) (*os.File, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	parts := []string{at.UTC().Format("20060102T150405"), task, stage, "*.log"}
	return os.CreateTemp(directory, strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), "-"))
}

// newLog writes to a file in its own time, and closes it.
func newLog(file *os.File, secrets *redact.Secrets) *sessionLog {
	l := &sessionLog{file: file, secrets: secrets, written: make(chan struct{})}
	l.changed.L = &l.mutex
	go l.run()
	return l
}

// logPath is the path of a log from the directory of the database.
func logPath(file *os.File) string {
	return filepath.Join(filepath.Base(filepath.Dir(file.Name())), filepath.Base(file.Name()))
}

// add takes a line, and never waits.
func (l *sessionLog) add(line string) {
	if len(line) >= longest/2 {
		// Its start can be gone, and then nobody could tell a secret that was cut. See output.split.
		line = fmt.Sprintf("[a line of %d bytes is left out]", len(line))
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.ended || l.broken {
		return
	}
	if len(l.waiting)+len(line) >= mostWaiting {
		l.full, l.ended = true, true
	} else {
		l.waiting = append(append(l.waiting, line...), '\n')
	}
	l.changed.Signal()
}

// end says that nothing more comes.
func (l *sessionLog) end() {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.ended = true
	l.changed.Signal()
}

// finish waits until everything is written, or until it is stopped. The error says why the log is not complete.
func (l *sessionLog) finish(stopped <-chan struct{}) error {
	select {
	case <-l.written:
		return l.problem
	default:
	}
	select {
	case <-l.written:
		return l.problem
	case <-stopped:
		return fmt.Errorf("the log %s: the disk took too long", l.file.Name())
	}
}

func (l *sessionLog) run() {
	defer close(l.written)
	l.problem = l.write()
	if err := l.file.Close(); l.problem == nil {
		l.problem = err
	}
	if l.problem != nil {
		l.mutex.Lock()
		l.broken, l.waiting = true, nil
		l.mutex.Unlock()
		l.problem = fmt.Errorf("the log: %w", l.problem) // which has the path
	}
}

func (l *sessionLog) write() error {
	to := l.secrets.NewWriter(l.file)
	var lines []byte
	for {
		if lines = l.next(lines[:0]); len(lines) == 0 {
			break
		}
		if _, err := to.Write(lines); err != nil {
			return err
		}
	}
	if err := to.Close(); err != nil {
		return err
	}
	if !l.full {
		return nil
	}
	_, err := fmt.Fprintln(l.file, tooFast)
	return errors.Join(err, fmt.Errorf("%s ends early, because the output came faster than it could be written", l.file.Name()))
}

// next has all that waits, and nothing after the end. What comes from then on goes into the other buffer.
func (l *sessionLog) next(other []byte) []byte {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	for len(l.waiting) == 0 && !l.ended {
		l.changed.Wait()
	}
	lines := l.waiting
	l.waiting = other
	return lines
}
