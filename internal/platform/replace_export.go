//go:build !windows && !android && !ios && !darwin

package platform

import "os"

func replaceExport(source, destination string) error {
	return os.Rename(source, destination)
}
