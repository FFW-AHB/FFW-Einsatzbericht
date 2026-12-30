//go:build ios && cgo

package pdfidentity

import "ffw-einsatzbericht/internal/platform"

func prepareIdentityDir(dir string) error {
	return platform.PrepareSigningIdentityStorage(dir)
}
