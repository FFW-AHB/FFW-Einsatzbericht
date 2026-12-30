//go:build windows

package webhost

import (
	"log"
	"runtime/cgo"
	"syscall"
	"unsafe"
)

var (
	getClientRect        = user32.NewProc("GetClientRect")
	getDPIForWindow      = user32.NewProc("GetDpiForWindow")
	isIconic             = user32.NewProc("IsIconic")
	isZoomed             = user32.NewProc("IsZoomed")
	comctl32             = syscall.NewLazyDLL("comctl32.dll")
	setWindowSubclass    = comctl32.NewProc("SetWindowSubclass")
	removeWindowSubclass = comctl32.NewProc("RemoveWindowSubclass")
	defSubclassProc      = comctl32.NewProc("DefSubclassProc")
	resizeSubclass       uintptr
)

func init() { resizeSubclass = syscall.NewCallback(handleWindowsResize) }

func windowDPI(hwnd uintptr) int {
	if getDPIForWindow.Find() == nil {
		if result, _, _ := getDPIForWindow.Call(hwnd); result != 0 {
			return int(result)
		}
	}
	return 96
}

func normalClientSize(hwnd uintptr) windowSize {
	if iconic, _, _ := isIconic.Call(hwnd); iconic != 0 {
		return windowSize{}
	}
	if zoomed, _, _ := isZoomed.Call(hwnd); zoomed != 0 {
		return windowSize{}
	}
	var rect windowRect
	if ok, _, _ := getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return windowSize{}
	}
	// WebView2 SetSize consumes 96-DPI units, not current-monitor pixels.
	dpi := windowDPI(hwnd)
	return windowSize{
		Width:  (int(rect.right-rect.left)*96 + dpi/2) / dpi,
		Height: (int(rect.bottom-rect.top)*96 + dpi/2) / dpi,
	}
}

type windowsResize struct {
	window WindowState
	start  windowSize
	sizing bool
}

func handleWindowsResize(hwnd, message, wParam, lParam, id, data uintptr) uintptr {
	const (
		wmNCDestroy     = 0x0082
		wmSizing        = 0x0214
		wmEnterSizeMove = 0x0231
		wmExitSizeMove  = 0x0232
	)
	r := cgo.Handle(data).Value().(*windowsResize)
	switch message {
	case wmEnterSizeMove:
		r.start = normalClientSize(hwnd)
		r.sizing = false
	case wmSizing:
		// WM_SIZE also fires at startup, maximize, minimize and DPI changes;
		// WM_SIZING identifies an interactive sizing loop rather than a move.
		r.sizing = true
	case wmExitSizeMove:
		if r.sizing && r.start.valid() {
			if size := normalClientSize(hwnd); size != r.start {
				r.window.record(size.Width, size.Height)
			}
		}
		r.sizing = false
	case wmNCDestroy:
		removeWindowSubclass.Call(hwnd, resizeSubclass, id)
	}
	result, _, _ := defSubclassProc.Call(hwnd, message, wParam, lParam)
	return result
}

func watchWindowsResize(hwnd uintptr, state WindowState) func() {
	handle := cgo.NewHandle(&windowsResize{window: state})
	id := uintptr(handle)
	if ok, _, _ := setWindowSubclass.Call(hwnd, resizeSubclass, id, id); ok == 0 {
		handle.Delete()
		log.Print("Änderungen der Fenstergröße können nicht überwacht werden")
		return func() {}
	}
	return func() {
		removeWindowSubclass.Call(hwnd, resizeSubclass, id)
		handle.Delete()
	}
}
