package pdfidentity

import (
	"errors"
	"path/filepath"
)

func identityDir(root string) (string, error) {
	// WebActivity supplies Context.getFilesDir(). AOSP ContextImpl places
	// getNoBackupFilesDir() next to that directory, under the same app data
	// directory. Unlike files/, no_backup/ is excluded from auto and transfer
	// backups even when a device ignores android:allowBackup for transfers.
	files := filepath.Dir(root)
	if filepath.Base(root) != "ffw-einsatzbericht" || filepath.Base(files) != "files" {
		return "", errors.New("Privates Android-Datenverzeichnis für die PDF-Signatur fehlt")
	}
	return filepath.Join(filepath.Dir(files), "no_backup", "pdf-signing"), nil
}
