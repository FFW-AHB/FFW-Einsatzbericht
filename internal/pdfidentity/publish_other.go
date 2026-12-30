//go:build !windows

package pdfidentity

import "os"

func publishIdentity(source, target string, replace bool) error {
	if !replace {
		// Unlike Rename, Link atomically fails if another writer created target.
		return os.Link(source, target)
	}
	return os.Rename(source, target)
}
