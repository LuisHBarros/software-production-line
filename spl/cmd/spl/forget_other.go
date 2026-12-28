//go:build !linux

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// forget drops what a person has typed in the terminal and no program has read.
func forget(terminal *os.File) error {
	const input = 1 // FREAD in sys/fcntl.h
	return unix.IoctlSetPointerInt(int(terminal.Fd()), unix.TIOCFLUSH, input)
}
