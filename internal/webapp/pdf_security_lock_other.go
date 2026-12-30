//go:build !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !windows

package webapp

import (
	"errors"
	"os"
)

func lockPDFSecurityFile(*os.File) error {
	return errors.New("Dateisperren werden auf dieser Plattform nicht unterstützt")
}
