package tests

import (
	"fmt"
	"os"
	"testing"
)

// Serve the checked-in assets with the same paths used by the app's embed.FS.
var resources = os.DirFS(".")

func TestMain(m *testing.M) {
	// Go starts this test binary in tests/. Keep one working directory for
	// the Go fixtures and their Node.js, Firefox, and Java subprocesses.
	if err := os.Chdir(".."); err != nil {
		fmt.Fprintln(os.Stderr, "enter repository root for integration tests:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
