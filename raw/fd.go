package raw

import "golang.org/x/sys/unix"

// This function exists only to avoid importing unix from generated code.

func CloseFD(fd int) {
	_ = unix.Close(fd)
}
