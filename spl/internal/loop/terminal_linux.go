package loop

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// openTerminal makes a terminal of the same size as the one of spl. What the loop prints comes out of it
// unchanged, and the terminal of spl then does with it what it always does.
func (o *output) openTerminal() error {
	ours, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	loops, err := otherSide(ours)
	if err != nil {
		ours.Close()
		return err
	}
	o.ours, o.loops = ours, loops
	o.resized = func() {
		if size, err := unix.IoctlGetWinsize(int(o.to.Fd()), unix.TIOCGWINSZ); err == nil {
			control(ours, func(file int) error { return unix.IoctlSetWinsize(file, unix.TIOCSWINSZ, size) })
		}
	}
	o.resized()
	return nil
}

// otherSide opens the side of a new terminal that a program prints to.
func otherSide(ours *os.File) (*os.File, error) {
	number := 0
	err := control(ours, func(file int) (err error) {
		if number, err = unix.IoctlGetInt(file, unix.TIOCGPTN); err != nil {
			return err
		}
		if err = unix.IoctlSetPointerInt(file, unix.TIOCSPTLCK, 0); err != nil {
			return err
		}
		mode, err := unix.IoctlGetTermios(file, unix.TCGETS)
		if err != nil {
			return err
		}
		mode.Oflag &^= unix.OPOST
		return unix.IoctlSetTermios(file, unix.TCSETS, mode)
	})
	if err != nil {
		return nil, err
	}
	return os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|unix.O_NOCTTY, 0)
}

// control does something with the descriptor of a file. Fd would make every read of it wait, also after
// its deadline.
func control(file *os.File, do func(file int) error) error {
	raw, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var problem error
	if err := raw.Control(func(descriptor uintptr) { problem = do(int(descriptor)) }); err != nil {
		return err
	}
	return problem
}
