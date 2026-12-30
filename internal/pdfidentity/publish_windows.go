package pdfidentity

import (
	"os"
	"syscall"
	"unsafe"
)

var moveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func publishIdentity(source, target string, replace bool) error {
	old, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	newPath, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	const moveFileReplaceExisting = 0x1
	const moveFileWriteThrough = 0x8
	flags := uintptr(moveFileWriteThrough)
	if replace {
		flags |= moveFileReplaceExisting
	}
	result, _, err := moveFileEx.Call(uintptr(unsafe.Pointer(old)), uintptr(unsafe.Pointer(newPath)), flags)
	if result == 0 {
		return &os.LinkError{Op: "MoveFileExW", Old: source, New: target, Err: err}
	}
	return nil
}
