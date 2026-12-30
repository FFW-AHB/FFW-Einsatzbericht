package webapp

import (
	"os"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

func lockPDFSecurityFile(f *os.File) error {
	const lockfileExclusiveLock = 0x2
	// The file is opened synchronously. Lock one byte at offset zero, even
	// though the file is empty; closing this handle releases that lock.
	var offset syscall.Overlapped
	result, _, err := lockFileEx.Call(f.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&offset)))
	if result != 0 {
		return nil
	}
	return err
}
