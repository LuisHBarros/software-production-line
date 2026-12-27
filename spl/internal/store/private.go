package store

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

// PrivateFile is a file for one run, in a directory of its own, and only its owner can open them. What the run starts
// appends lines to it. Once that directory is gone, a session that outlives its run cannot make the file again.
type PrivateFile struct {
	Path string

	held   *os.File // the directory, locked for as long as spl uses it
	file   *os.File
	buffer []byte
	rest   []byte // the start of a line whose end is not there yet
	broken bool   // nothing more is read
}

// leftName has the names of those directories. What else is in the directory of the database stays.
var leftName = regexp.MustCompile(`^(events|session|usage)-[0-9]+$`)

// NewPrivateFile makes an empty file in the directory of the database. The name is events, session or usage. The files
// that a killed spl left there are gone after it.
func NewPrivateFile(directory, name string) (*PrivateFile, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	// So nobody takes a new directory for one that was left, before it is locked. Without the lock nothing is removed.
	if all, err := os.Open(directory); err == nil {
		defer all.Close()
		if Lock(all, time.Second) == nil {
			removeLeft(directory)
		}
	}
	private, err := os.MkdirTemp(directory, name+"-*")
	if err != nil {
		return nil, err
	}
	f := &PrivateFile{Path: filepath.Join(private, name+".jsonl"), buffer: make([]byte, 32<<10)}
	if f.held, err = os.Open(private); err == nil {
		_ = Lock(f.held, 0) // where there are no locks, nobody can remove it either
		f.file, err = os.OpenFile(f.Path, os.O_CREATE|os.O_EXCL|os.O_RDONLY, 0o600)
	}
	if err != nil {
		f.Remove()
		return nil, err
	}
	return f, nil
}

// removeLeft removes the directories that no running spl has locked.
func removeLeft(directory string) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !leftName.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		left, err := os.Open(path)
		if err != nil {
			continue
		}
		if Lock(left, 0) == nil {
			os.RemoveAll(path)
		}
		left.Close()
	}
}

// Lock takes the lock of an open file for this program alone, and gives up after a while. The lock ends with the last
// copy of the open file, or with syscall.LOCK_UN.
func Lock(file *os.File, patience time.Duration) error {
	for end := time.Now().Add(patience); ; time.Sleep(20 * time.Millisecond) {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR || time.Now().After(end) {
			return err
		}
	}
}

// Remove ends the use of the file. What is left after an error is removed by a later run.
func (f *PrivateFile) Remove() {
	if f == nil {
		return
	}
	os.RemoveAll(filepath.Dir(f.Path))
	f.file.Close() // nil is an error that nobody needs
	f.held.Close()
}

// longestLine is much longer than anything that is written there.
const longestLine = 16 << 20

// Next has the lines that came since the last time. A line without an end is not complete, and waits.
func (f *PrivateFile) Next() (lines []string) {
	for !f.broken {
		// An error is like the end of the file: then the end of the run is missing.
		n, _ := f.file.Read(f.buffer)
		if n == 0 {
			break
		}
		piece := f.buffer[:n]
		for {
			line, rest, whole := bytes.Cut(piece, []byte("\n"))
			f.rest = append(f.rest, line...)
			if !whole {
				break
			}
			lines = append(lines, string(f.rest))
			f.rest, piece = f.rest[:0], rest
		}
		f.broken = len(f.rest) > longestLine
	}
	return lines
}
