//go:build linux && !android

package webhost

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
int ffwLinuxRun(const char *html, const unsigned char *icon, size_t iconLen, int width, int height);
void ffwLinuxReply(const char *json);
*/
import "C"
import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

var linuxCallback func(string) string
var linuxWindow WindowState

func init() { runtime.LockOSThread() }
func DataRoot() (string, error) {
	if v := os.Getenv("FFW_DATA_DIR"); v != "" {
		return v, nil
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "ffw-einsatzbericht"), nil
}
func Run(html string, icon []byte, handler func(string) string, window WindowState) error {
	linuxCallback = handler
	linuxWindow = window
	p := C.CString(html)
	defer C.free(unsafe.Pointer(p))
	var iconPtr *C.uchar
	if len(icon) > 0 {
		iconPtr = (*C.uchar)(C.CBytes(icon))
		defer C.free(unsafe.Pointer(iconPtr))
	}
	if C.ffwLinuxRun(p, iconPtr, C.size_t(len(icon)), C.int(window.initial.Width), C.int(window.initial.Height)) != 0 {
		return errors.New("GTK/WebKit konnte nicht gestartet werden")
	}
	return nil
}

//export ffwLinuxWindowResized
func ffwLinuxWindowResized(width, height C.int) {
	linuxWindow.record(int(width), int(height))
}

//export ffwLinuxMessage
func ffwLinuxMessage(raw *C.char) {
	s := C.GoString(raw)
	go func() { r := C.CString(linuxCallback(s)); defer C.free(unsafe.Pointer(r)); C.ffwLinuxReply(r) }()
}
