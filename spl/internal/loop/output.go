package loop

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/term"
)

// output is where a stream of the loop goes: into ours, and from there to the stream of spl.
type output struct {
	ours, loops *os.File
	to          *os.File
	resized     func()            // after the terminal of spl got another size
	hear        func(line string) // gets each line, or is nil

	line []byte // what came after the last line break
	left bool   // something that outlived the loop can still print
}

// newOutput makes a terminal if spl prints to one, because many programs look for that: for colors, and
// to print a line as soon as it is there. Where that does not work, and otherwise, it is a pipe.
func newOutput(to *os.File, hear func(string)) (*output, error) {
	out := &output{to: to, hear: hear, resized: func() {}}
	if term.IsTerminal(int(to.Fd())) && out.openTerminal() == nil {
		return out, nil
	}
	return out, out.openPipe()
}

func (o *output) openPipe() (err error) {
	o.ours, o.loops, err = os.Pipe()
	return err
}

// copies prints what comes, until nothing can come any more or stop was called.
func (o *output) copies() {
	buffer := make([]byte, 32<<10)
	for {
		n, err := o.ours.Read(buffer)
		if !o.passes(buffer[:n]) {
			return
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			o.rest(buffer)
			break
		}
		if err != nil {
			break // the end of the pipe, or of the terminal
		}
	}
	if len(o.line) > 0 {
		o.hears(string(o.line))
	}
}

// stop is for the time after the loop has ended. What it printed still comes, but something that it left
// behind can keep the stream open for longer.
func (o *output) stop() { o.ours.SetReadDeadline(time.Now()) }

// held is more than the kernel holds for a reader. More is new, and not from the loop.
const held = 1 << 20

// rest copies what is there without waiting for more.
func (o *output) rest(buffer []byte) {
	o.ours.SetReadDeadline(time.Time{})
	raw, err := o.ours.SyscallConn()
	if err != nil {
		return
	}
	for copied := 0; copied < held; {
		var n int
		var problem error
		if err := raw.Read(func(file uintptr) bool {
			n, problem = syscall.Read(int(file), buffer)
			return true
		}); err != nil {
			return
		}
		switch {
		case problem == syscall.EINTR:
			continue
		case problem == syscall.EAGAIN:
			o.left = true
			return
		case problem != nil || n <= 0 || !o.passes(buffer[:n]):
			return
		}
		copied += n
	}
	o.left = true
}

// passes hears and prints a piece of the output. If it cannot be printed, the loop gets the same error
// the next time that it prints, as it would without spl.
func (o *output) passes(piece []byte) bool {
	o.split(piece) // first, because the terminal can make spl wait
	if _, err := o.to.Write(piece); err != nil {
		o.ours.Close()
		return false
	}
	return true
}

// longest is how much of a line is kept. The reasons of a failure can name thousands of tests.
const longest = 16 << 20

func (o *output) split(piece []byte) {
	if o.hear == nil {
		return
	}
	for {
		end := bytes.IndexByte(piece, '\n')
		if end < 0 {
			break
		}
		o.hears(string(append(o.line, piece[:end]...)))
		o.line, piece = o.line[:0], piece[end+1:]
	}
	o.line = append(o.line, piece...)
	if len(o.line) > longest {
		o.line = append([]byte{}, o.line[len(o.line)-longest/2:]...)
	}
}

func (o *output) hears(line string) {
	if o.hear != nil {
		o.hear(line)
	}
}

// handOver lets what outlived the loop go on printing without spl: a session goes on if only its loop is
// killed, and would end at the first word that it cannot print.
func (o *output) handOver() {
	if !o.left {
		return
	}
	cat := exec.Command("/bin/cat")
	cat.Stdin, cat.Stdout = o.ours, o.to
	// Like the session, so that Ctrl+C ends only what a person started later.
	cat.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if cat.Start() == nil {
		cat.Process.Release()
	}
}
