package raw

import (
	"slices"

	"golang.org/x/sys/unix"
)

type writeBuf struct {
	nBytes int
	nFDs   int
	bytes  [nMaxBytes]byte
	fds    [nMaxFDs]int
}

func (b *writeBuf) clear() {
	closeFDs(b.fds[:b.nFDs])

	b.nBytes = 0
	b.nFDs = 0
}

// closeDistinctFDs closes each fd in fds once, even if it is listed more
// than once: a second close could hit a descriptor another goroutine opened
// with the same number in between.
func closeDistinctFDs(fds []int) {
	for i, fd := range fds {
		if !slices.Contains(fds[:i], fd) {
			_ = unix.Close(fd)
		}
	}
}

func closeFDs(fds []int) {
	for _, fd := range fds {
		_ = unix.Close(fd)
	}
}
