//go:build windows

package webhost

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	webview "github.com/webview/webview_go"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	monitorFromWindow = user32.NewProc("MonitorFromWindow")
	getMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	getWindowRect     = user32.NewProc("GetWindowRect")
	setWindowPos      = user32.NewProc("SetWindowPos")
)

type windowRect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size    uint32
	monitor windowRect
	work    windowRect
	flags   uint32
}

func sizeInitialWindow(w webview.WebView, size windowSize) {
	hwnd := uintptr(w.Window())
	const monitorDefaultToNearest = 2
	monitor, _, _ := monitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	var info monitorInfo
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		w.SetSize(size.Width, size.Height, webview.HintNone)
		return
	}
	area := info.work
	// Avoid applying an oversized client area even temporarily, then let WebView2
	// scale the desired client size for the monitor DPI and add the decorations.
	dpi := windowDPI(hwnd)
	widthLimit := max(1, int(area.right-area.left)*96/dpi)
	heightLimit := max(1, int(area.bottom-area.top)*96/dpi)
	w.SetSize(min(size.Width, widthLimit), min(size.Height, heightLimit), webview.HintNone)
	// Clamp the resulting native frame (including title bar and borders) to the work area.
	var frame windowRect
	if ok, _, _ := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&frame))); ok == 0 {
		return
	}
	width := min(frame.right-frame.left, area.right-area.left)
	height := min(frame.bottom-frame.top, area.bottom-area.top)
	if width <= 0 || height <= 0 {
		return
	}
	x := area.left + (area.right-area.left-width)/2
	y := area.top + (area.bottom-area.top-height)/2
	const swpNoZOrderOrActivate = 0x0004 | 0x0010
	setWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), swpNoZOrderOrActivate)
}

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
func Run(html string, _ []byte, handler func(string) string, window WindowState) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := webview.New(false)
	if w == nil {
		return errors.New("WebView konnte nicht geöffnet werden")
	}
	defer w.Destroy()
	w.SetTitle("Feuerwehr Berichte")
	sizeInitialWindow(w, window.initial)
	var nonce [32]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return e
	}
	token := hex.EncodeToString(nonce[:])
	encoded, _ := json.Marshal(token)
	html = strings.Replace(html, "<script>", "<script>window.FFW_CAPABILITY="+string(encoded)+";", 1)
	if e := w.Bind("ffwNative", func(key, raw string) (string, error) {
		if key != token {
			return "", errors.New("Nicht autorisierter WebView-Aufruf")
		}
		return handler(raw), nil
	}); e != nil {
		return e
	}
	w.SetHtml(html)
	stopWatching := watchWindowsResize(uintptr(w.Window()), window)
	defer stopWatching()
	w.Run()
	return nil
}
