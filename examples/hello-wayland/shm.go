package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func createSHMFile(size int64) (int, error) {
	for range 100 {
		var b [16]byte
		_, _ = rand.Read(b[:])
		path := "/dev/shm/hello-wayland- " + hex.EncodeToString(b[:])

		fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
		if err != nil {
			if errors.Is(err, unix.EEXIST) {
				continue
			}

			return 0, fmt.Errorf("unix.Open: %w", err)
		}

		_ = unix.Unlink(path)

		if err := unix.Ftruncate(fd, size); err != nil {
			_ = unix.Close(fd)
			return 0, fmt.Errorf("unix.Ftruncate: %w", err)
		}

		return fd, nil
	}

	return 0, errors.New("wtf")
}
