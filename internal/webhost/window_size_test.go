//go:build (linux && !android) || (darwin && !ios) || windows

package webhost

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func prepareForTest(t *testing.T, root string, args ...string) WindowState {
	t.Helper()
	state, err := PrepareWindow(root, args)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestWindowSizeSavedPerProfile(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	first := prepareForTest(t, a, "-psn_0_12345", "--ignored")
	if got := first.initial; got != defaultWindowSize {
		t.Fatalf("initial size = %v", got)
	}
	path := filepath.Join(a, "window-size.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("startup created state, stat error = %v", err)
	}
	for _, size := range []windowSize{{860, 710}, {810, 670}} {
		if err := first.save(size); err != nil {
			t.Fatal(err)
		}
		if got := prepareForTest(t, a).initial; got != size {
			t.Fatalf("reopened size = %v, want %v", got, size)
		}
	}
	if got := prepareForTest(t, b).initial; got != defaultWindowSize {
		t.Fatalf("other profile inherited %v", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("window state permissions = %o", info.Mode().Perm())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{\"width\":810,\"height\":670}\n" {
		t.Fatalf("unreadable window size: %q, %v", data, err)
	}
}

func TestResetWindowSizeOnlyRemovesWindowState(t *testing.T) {
	root := t.TempDir()
	state := prepareForTest(t, root)
	size := windowSize{862, 742}
	if err := state.save(size); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.json", "reports", "identity"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := prepareForTest(t, root, "--", "--reset-window-size").initial; got != size {
		t.Fatalf("reset parsed after --: %v", got)
	}
	for range 2 {
		if got := prepareForTest(t, root, "--reset-window-size").initial; got != defaultWindowSize {
			t.Fatalf("reset produced %v", got)
		}
		if _, err := os.Stat(filepath.Join(root, "window-size.json")); !os.IsNotExist(err) {
			t.Fatalf("reset left window state: %v", err)
		}
	}
	for _, name := range []string{"settings.json", "reports", "identity"} {
		if data, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(data) != "keep" {
			t.Fatalf("reset touched %s: %q, %v", name, data, err)
		}
	}
}

func TestWindowSizeIgnoresInvalidStorage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "window-size.json")
	for name, data := range map[string]string{
		"missing height": `{"width":800}`,
		"zero":           `{"width":800,"height":0}`,
		"negative":       `{"width":-800,"height":600}`,
		"too large":      `{"width":800,"height":9999999}`,
		"overflow":       `{"width":800,"height":99999999999999999999}`,
		"incomplete":     `{"width":800,"height":`,
		"trailing":       `{"width":800,"height":600}{}`,
		"oversized file": `{"width":800,"height":600}` + strings.Repeat(" ", 2048),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if got := prepareForTest(t, root).initial; got != defaultWindowSize {
				t.Fatalf("invalid state restored: %v", got)
			}
			if saved, err := os.ReadFile(path); err != nil || string(saved) != data {
				t.Fatalf("startup changed invalid state: %q, %v", saved, err)
			}
		})
	}
}

func TestInvalidResizeLeavesLastSizeUntouched(t *testing.T) {
	root := t.TempDir()
	state := prepareForTest(t, root)
	size := windowSize{870, 740}
	if err := state.save(size); err != nil {
		t.Fatal(err)
	}
	state.record(0, 400)
	state.record(1000, 400000)
	if got := prepareForTest(t, root).initial; got != size {
		t.Fatalf("invalid resize overwrote previous size: %v", got)
	}
}
