//go:build darwin || linux

package releasecontrol

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func openLock(name string, flags int) (*os.File, error) {
	fd, err := unix.Open(name, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0o644)
	if err != nil {
		return nil, fmt.Errorf("apertura del lock di attivazione: %w", err)
	}
	return os.NewFile(uintptr(fd), name), nil
}

func tryLock(file *os.File, exclusive bool) error {
	operation := unix.LOCK_SH
	if exclusive {
		operation = unix.LOCK_EX
	}
	if err := unix.Flock(int(file.Fd()), operation|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return ErrBusy
		}
		return fmt.Errorf("acquisizione del lock di attivazione: %w", err)
	}
	return nil
}
