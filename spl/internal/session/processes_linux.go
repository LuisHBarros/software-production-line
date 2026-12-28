package session

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// exited waits until a child of spl has ended, and does not reap it. It is false if that is not possible. If the child was
// stopped, as with Ctrl+Z, it calls stopped and goes on.
func exited(child int, stopped func()) bool {
	for {
		var about unix.Siginfo
		err := unix.Waitid(unix.P_PID, child, &about, unix.WEXITED|unix.WSTOPPED|unix.WNOWAIT, nil)
		switch {
		case err == unix.EINTR:
		case err != nil:
			return false
		case about.Code != cldStopped:
			return true
		default:
			unix.Waitid(unix.P_PID, child, nil, unix.WSTOPPED|unix.WNOHANG, nil) // so it does not say this again
			stopped()
		}
	}
}

// cldStopped is the code of a child that was stopped, and has not ended.
const cldStopped = 5

// found is what /proc says about a process.
type found int

const (
	other found = iota // it is not of the session, or it does not run any more
	its
	unclear // it has no variables, or the last one has no end
)

// A process that starts another program in its place has no variables for a moment, or only a part of them can be read.
// So one that is not clear gets so many more looks, with this time between them.
const (
	looks   = 10
	between = time.Millisecond
)

// processes are the IDs of all processes of the session that still run. With kill each gets SIGKILL.
func (m mark) processes(group int, kill bool) (left []string) {
	directory, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return nil
	}
	// Those that need another look stay in the list.
	settled := func(name string) bool {
		id, err := strconv.Atoi(name)
		if err != nil || id == group {
			return true
		}
		what := m.look(name, group)
		if what == its {
			left = append(left, name)
			if kill {
				m.end(id, group)
			}
		}
		return what != unclear
	}
	names = slices.DeleteFunc(names, settled)
	for try := 0; try < looks && len(names) > 0; try++ {
		time.Sleep(between)
		names = slices.DeleteFunc(names, settled)
	}
	return left
}

// end kills a process if it is still the right one. From the start on it is a handle here and no number. So if it has the
// mark then, nobody who gets the number later can get the signal.
func (m mark) end(id, group int) {
	process, err := os.FindProcess(id)
	if err != nil {
		return
	}
	if m.look(strconv.Itoa(id), group) == its {
		process.Kill()
	}
	process.Release()
}

// look says if a process runs and is one of the session. The group is the one of the adapter, or 0.
func (m mark) look(id string, group int) found {
	stat, err := os.ReadFile(filepath.Join("/proc", id, "stat"))
	if err != nil {
		return other
	}
	// After the name, which can have any characters: the state, the parent and the group.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) < 3 || bytes.ContainsAny(fields[0], "ZX") {
		return other
	}
	if group != 0 && string(fields[2]) == strconv.Itoa(group) {
		return its
	}
	environment, err := os.ReadFile(filepath.Join("/proc", id, "environ"))
	switch {
	case err != nil: // it is of somebody else, or gone
		return other
	case bytes.Contains(append([]byte{0}, environment...), []byte("\x00"+m.variable()+"\x00")):
		return its
	case !bytes.HasSuffix(environment, []byte{0}):
		return unclear
	}
	return other
}
