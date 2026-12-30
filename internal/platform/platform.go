//go:build !ios && !android

package platform

import (
	"errors"
	"os/exec"
	"runtime"
)

func Camera(done func([]byte, error)) {
	done(nil, errors.New("Native Kameraaufnahme ist auf dieser Plattform noch nicht angebunden. Ein Foto kann über die Dateiauswahl importiert werden."))
}
func Gallery(done func([]byte, error)) bool { return false }

func Location(done func(string, error)) {
	done("", errors.New("Native GPS-Ermittlung ist noch nicht angebunden. Koordinaten können in das Ortsfeld eingegeben werden."))
}
func Print(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "linux":
		return exec.Command("xdg-open", path).Start()
	case "windows":
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path).Start()
	default:
		return errors.New("Native Druckvorschau noch nicht angebunden; PDF als Datei exportieren.")
	}
}

func PrepareStorage(root string) error { return nil }
