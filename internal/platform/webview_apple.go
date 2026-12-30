//go:build darwin

package platform

/*
#cgo ios LDFLAGS: -framework UIKit -framework Foundation -framework WebKit
#cgo darwin,!ios LDFLAGS: -framework AppKit -framework Foundation -framework WebKit
#include <stdlib.h>
void ffwWebRun(const char *html);
void ffwWebReply(const char *json);
char *ffwWebRoot(void);
*/
import "C"
import (
	"errors"
	"os"
	"runtime"
	"unsafe"
)

func init() { runtime.LockOSThread() }

var callback func(string) string

func WebDataRoot() (string, error) {
	if v := os.Getenv("FFW_DATA_DIR"); v != "" {
		return v, nil
	}
	p := C.ffwWebRoot()
	if p == nil {
		return "", errors.New("Datenverzeichnis nicht verfügbar")
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), nil
}
func WebRun(html string, handler func(string) string) error {
	callback = handler
	p := C.CString(html)
	defer C.free(unsafe.Pointer(p))
	C.ffwWebRun(p)
	return nil
}

//export ffwWebMessage
func ffwWebMessage(raw *C.char) {
	s := C.GoString(raw)
	go func() {
		result := callback(s)
		p := C.CString(result)
		defer C.free(unsafe.Pointer(p))
		C.ffwWebReply(p)
	}()
}
