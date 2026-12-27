package session

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// exited waits until a child of spl has ended, and does not reap it. It is false if that is not possible.
func exited(child int) bool {
	for {
		err := unix.Waitid(unix.P_PID, child, nil, unix.WEXITED|unix.WNOWAIT, nil)
		if err != unix.EINTR {
			return err == nil
		}
	}
}

// kill sends SIGKILL to every process of the session that still runs, and returns the IDs of those.
func (m mark) kill(group int) (left []string) {
	directory, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return nil
	}
	for _, name := range names {
		id, err := strconv.Atoi(name)
		if err != nil || id == group || !m.has(name, group) {
			continue
		}
		left = append(left, name)
		// From here on the process is a handle and no number. So if it still has the mark, it is the right one, and nobody
		// who gets the number later can get the signal.
		if process, err := os.FindProcess(id); err == nil {
			if m.has(name, group) {
				process.Kill()
			}
			process.Release()
		}
	}
	return left
}

// has says if a process runs and is one of the session. The group is the one of the adapter, or 0.
func (m mark) has(id string, group int) bool {
	stat, err := os.ReadFile(filepath.Join("/proc", id, "stat"))
	if err != nil {
		return false
	}
	// After the name, which can have any characters: the state, the parent and the group.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) < 3 || bytes.ContainsAny(fields[0], "ZX") {
		return false
	}
	if group != 0 && string(fields[2]) == strconv.Itoa(group) {
		return true
	}
	environment, err := os.ReadFile(filepath.Join("/proc", id, "environ"))
	return err == nil && bytes.Contains(append([]byte{0}, environment...), []byte("\x00"+m.variable()+"\x00"))
}
