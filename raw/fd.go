package raw

import "golang.org/x/sys/unix"

// CloseFD closes a file descriptor.This function exists only to avoid importing
// golang.org/x/sys/unix from generated code.
func CloseFD(fd int) {
	_ = unix.Close(fd)
}
