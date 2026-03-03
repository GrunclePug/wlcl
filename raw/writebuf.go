package raw

import "golang.org/x/sys/unix"

type writeBuf struct {
	nBytes int
	nFDs   int
	bytes  [4096]byte
	fds    [28]int
}

func (b *writeBuf) clear() {
	for _, fd := range b.fds[:b.nFDs] {
		_ = unix.Close(fd)
	}

	b.nBytes = 0
	b.nFDs = 0
}
