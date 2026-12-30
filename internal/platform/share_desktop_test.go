//go:build !android && !ios && !darwin

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopyExport(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.pdf")
	destination := filepath.Join(dir, "destination.pdf")
	if err := os.WriteFile(source, []byte("encrypted-pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyExport(source, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "encrypted-pdf" {
		t.Fatalf("copy failed: %q %v", data, err)
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	// Windows does not expose POSIX permission bits through os.FileMode;
	// Chmod(0600) is therefore only assertable on POSIX platforms.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("export permissions are too broad: %v", info.Mode())
	}
}

func TestCopyExportRejectsSourceAliases(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.pdf")
	if err := os.WriteFile(source, []byte("encrypted-pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		path string
		link func(string, string) error
	}{
		{name: "same path", path: source, link: func(string, string) error { return nil }},
		{name: "hard link", path: filepath.Join(dir, "hard.pdf"), link: os.Link},
		{name: "symbolic link", path: filepath.Join(dir, "symbolic.pdf"), link: os.Symlink},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.path != source {
				if err := tc.link(source, tc.path); err != nil {
					t.Fatal(err)
				}
			}
			if err := copyExport(source, tc.path); err == nil {
				t.Fatal("source alias was accepted")
			}
			data, err := os.ReadFile(source)
			if err != nil || string(data) != "encrypted-pdf" {
				t.Fatalf("source was changed: %q %v", data, err)
			}
		})
	}
}

func TestCopyExportPreservesExistingDestinationOnCopyFailure(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source-directory")
	destination := filepath.Join(dir, "destination.pdf")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing-pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyExport(source, destination); err == nil {
		t.Fatal("copying a directory unexpectedly succeeded")
	}
	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "existing-pdf" {
		t.Fatalf("existing destination was changed: %q %v", data, err)
	}
}
