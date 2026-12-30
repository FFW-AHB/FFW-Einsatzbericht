//go:build ios

package platform

/*
#cgo LDFLAGS: -framework UIKit -framework CoreLocation -framework Foundation -framework CoreGraphics
#include <stdlib.h>
void ffwPhoto(int camera);
void ffwLocation(void);
void ffwShare(const char *path, int print);
int ffwExcludeBackup(const char *path);
int ffwPDFIdentityExcludeBackup(const char *path);
*/
import "C"
import (
	"errors"
	"sync"
	"unsafe"
)

var mu sync.Mutex
var photoCallback func([]byte, error)
var locationCallback func(string, error)

func photo(camera bool, done func([]byte, error)) {
	mu.Lock()
	if photoCallback != nil {
		mu.Unlock()
		done(nil, errors.New("Fotoauswahl läuft bereits"))
		return
	}
	photoCallback = done
	mu.Unlock()
	var c C.int
	if camera {
		c = 1
	}
	C.ffwPhoto(c)
}
func Camera(done func([]byte, error))       { photo(true, done) }
func Gallery(done func([]byte, error)) bool { photo(false, done); return true }
func Location(done func(string, error)) {
	mu.Lock()
	if locationCallback != nil {
		mu.Unlock()
		done("", errors.New("Standortabfrage läuft bereits"))
		return
	}
	locationCallback = done
	mu.Unlock()
	C.ffwLocation()
}
func export(path string, print bool) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	var v C.int
	if print {
		v = 1
	}
	C.ffwShare(p, v)
}
func Share(path string) (bool, error) { export(path, false); return true, nil }
func Print(path string) error         { export(path, true); return nil }

//export ffwPhotoResult
func ffwPhotoResult(p unsafe.Pointer, n C.int, msg *C.char) {
	mu.Lock()
	cb := photoCallback
	photoCallback = nil
	mu.Unlock()
	if cb == nil {
		return
	}
	if msg != nil {
		cb(nil, errors.New(C.GoString(msg)))
		return
	}
	if p == nil {
		cb(nil, nil)
		return
	}
	cb(C.GoBytes(p, n), nil)
}

//export ffwLocationResult
func ffwLocationResult(text, msg *C.char) {
	mu.Lock()
	cb := locationCallback
	locationCallback = nil
	mu.Unlock()
	if cb == nil {
		return
	}
	if msg != nil {
		cb("", errors.New(C.GoString(msg)))
		return
	}
	cb(C.GoString(text), nil)
}

func PrepareStorage(root string) error {
	p := C.CString(root)
	defer C.free(unsafe.Pointer(p))
	if C.ffwExcludeBackup(p) != 0 {
		return errors.New("Lokaler Datenordner konnte nicht vom iCloud-Backup ausgeschlossen werden")
	}
	return nil
}

// PrepareSigningIdentityStorage sets and verifies the iOS backup exclusion.
func PrepareSigningIdentityStorage(dir string) error {
	path := C.CString(dir)
	defer C.free(unsafe.Pointer(path))
	if C.ffwPDFIdentityExcludeBackup(path) != 0 {
		return errors.New("PDF-Signaturverzeichnis konnte nicht vom iOS-Backup ausgeschlossen werden")
	}
	return nil
}
