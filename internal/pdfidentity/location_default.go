//go:build !android

package pdfidentity

import "path/filepath"

func identityDir(root string) (string, error) {
	return filepath.Join(root, "pdf-signing"), nil
}
