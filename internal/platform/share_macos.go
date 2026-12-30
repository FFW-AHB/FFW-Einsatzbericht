//go:build darwin && !ios

package platform

/*
#cgo LDFLAGS: -framework AppKit -framework Foundation
#include <stdlib.h>
void ffwMacSave(const char *path);
*/
import "C"
import "unsafe"

func Share(path string) (bool, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.ffwMacSave(p)
	return true, nil
}
