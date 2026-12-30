//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd

package webapp

import (
	"os"
	"syscall"
)

func lockPDFSecurityFile(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			return err
		}
	}
}
