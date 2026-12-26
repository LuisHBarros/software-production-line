package loop

import (
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

const (
	// mostWaiting is how much of the output may wait for the disk. With more, the log ends.
	mostWaiting = 16 << 20

	// tooFast is then the last line.
	tooFast = "[the log ends here, because the output came faster than it could be written]"
)

// sessionLog is the file with what a session and its checks print.
type sessionLog struct{}

// newLog writes to a file in its own time.
func newLog(file *os.File, secrets *redact.Secrets) *sessionLog { return &sessionLog{} }

// add takes a line.
func (l *sessionLog) add(line string) {}

// end says that nothing more comes.
func (l *sessionLog) end() {}

// finish waits until everything is written.
func (l *sessionLog) finish(stopped <-chan struct{}) error { return nil }

// next has the lines that wait.
func (l *sessionLog) next(other []byte) []byte { return nil }
