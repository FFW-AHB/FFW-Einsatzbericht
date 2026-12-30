//go:build !android && !ios && !darwin

package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func copyExport(source, destination string) (err error) {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	sourceInfo, err := in.Stat()
	if err != nil {
		return err
	}
	destinationInfo, statErr := os.Stat(destination)
	if statErr == nil && os.SameFile(sourceInfo, destinationInfo) {
		return errors.New("Quelle und Ziel der PDF-Freigabe sind identisch")
	}
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	temporary, err := os.CreateTemp(filepath.Dir(destination), "."+filepath.Base(destination)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}()
	if err = temporary.Chmod(0600); err != nil {
		return err
	}
	if _, err = io.Copy(temporary, in); err != nil {
		return err
	}
	if err = temporary.Sync(); err != nil {
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return replaceExport(temporaryPath, destination)
}
