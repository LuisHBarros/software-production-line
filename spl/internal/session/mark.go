package session

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
)

// mark is a variable that only the processes of one session have. It finds those that left the process group. Like the
// one of the loop, it has a name of its own, because a session can start spl again.
type mark string

func newMark() mark { return mark("SPL_SESSION_" + rand.Text()) }

func (m mark) variable() string { return string(m) + "=1" }

// enough is how long the processes of a session may take to go after SIGKILL. One that waits for a dead disk stays.
const enough = 10 * time.Second

// clean kills all processes with the mark, and those in this process group if it is not 0. It returns once they are gone,
// and an error names those that stay.
func (m mark) clean(group int) error {
	// A process can start another one while spl looks at the list, so once is not enough.
	for calm, end := 0, time.Now().Add(enough); calm < 2; {
		left := m.processes(group, true)
		switch {
		case len(left) == 0:
			calm++
			continue
		case time.Now().After(end):
			return fmt.Errorf("these processes of the session do not end: %s", strings.Join(left, ", "))
		}
		calm = 0
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// left is an error that names the processes with the mark, or nil.
func (m mark) left() error {
	if left := m.processes(0, false); len(left) > 0 {
		return fmt.Errorf("these processes of the session still run: %s", strings.Join(left, ", "))
	}
	return nil
}
