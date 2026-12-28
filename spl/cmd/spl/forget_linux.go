package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// forget drops what a person has typed in the terminal and no program has read.
func forget(terminal *os.File) error {
	return unix.IoctlSetInt(int(terminal.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
