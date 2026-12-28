//go:build !linux

package session

import "golang.org/x/sys/unix"

// exited waits until a child of spl has ended, and does not reap it. It is false if that is not possible. Only Linux says
// if the child was stopped.
func exited(child int, _ func()) bool {
	queue, err := unix.Kqueue()
	if err != nil {
		return false
	}
	defer unix.Close(queue)
	event := unix.Kevent_t{Fflags: unix.NOTE_EXIT}
	unix.SetKevent(&event, child, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	for {
		_, err := unix.Kevent(queue, []unix.Kevent_t{event}, make([]unix.Kevent_t, 1), nil)
		if err != unix.EINTR {
			return err == nil || err == unix.ESRCH // it has ended already
		}
	}
}

// processes finds nothing, because only Linux says which processes have a variable. The loop has the same limit.
func (mark) processes(int, bool) []string { return nil }
