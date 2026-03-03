package raw

import "golang.org/x/sys/unix"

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

func closeFDs(fds []int) {
	for _, fd := range fds {
		_ = unix.Close(fd)
	}
}
