//go:build ios && !cgo

package pdfidentity

import "errors"

func prepareIdentityDir(string) error {
	return errors.New("iOS-Backup-Ausschluss für das PDF-Signaturverzeichnis ist nicht verfügbar")
}
