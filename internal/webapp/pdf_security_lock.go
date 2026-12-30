package webapp

import (
	"fmt"
	"os"
	"path/filepath"
)

func (a *App) lockPDFSecurity() (*os.File, error) {
	// Never remove this file: every process must lock the same underlying file.
	// Closing the file (including on process exit) releases the kernel lock.
	f, err := os.OpenFile(filepath.Join(a.store.Root, ".pdf-security.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err == nil {
		err = lockPDFSecurityFile(f)
		if err == nil {
			return f, nil
		}
		_ = f.Close()
	}
	return nil, fmt.Errorf("PDF-Sicherheit konnte nicht gesperrt werden: %w", err)
}
