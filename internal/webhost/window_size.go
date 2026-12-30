//go:build (linux && !android) || (darwin && !ios) || windows

package webhost

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

const (
	windowSizeFile     = "window-size.json"
	maxWindowDimension = 32768
	maxWindowSizeBytes = 1024
)

// A client size in platform logical units, not a frame size or a position.
type windowSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

var defaultWindowSize = windowSize{Width: 1000, Height: 850}

func (s windowSize) valid() bool {
	return s.Width > 0 && s.Width <= maxWindowDimension && s.Height > 0 && s.Height <= maxWindowDimension
}

// WindowState carries the requested startup size and the profile-local save path.
// Each native host still clamps the actual startup size to the current work area.
type WindowState struct {
	initial windowSize
	path    string
}

func PrepareWindow(root string, args []string) (WindowState, error) {
	state := WindowState{initial: defaultWindowSize, path: filepath.Join(root, windowSizeFile)}
	// Only recognize our switch. Preserve historical handling of other launch
	// arguments, including arguments supplied by the platform launcher.
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--reset-window-size" {
			if err := state.reset(); err != nil {
				return state, fmt.Errorf("Fenstergröße konnte nicht zurückgesetzt werden: %w", err)
			}
			return state, nil
		}
	}
	if size := loadWindowSize(state.path); size.valid() {
		state.initial = size
	}
	return state, nil
}

func loadWindowSize(path string) windowSize {
	// Ignore non-files (e.g. a pipe) and don't follow a symlink out of the profile.
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxWindowSizeBytes {
		return windowSize{}
	}
	f, err := os.Open(path)
	if err != nil {
		return windowSize{}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxWindowSizeBytes+1))
	var size windowSize
	if err != nil || len(data) > maxWindowSizeBytes || json.Unmarshal(data, &size) != nil {
		return windowSize{}
	}
	return size
}

func (s WindowState) reset() error {
	info, err := os.Lstat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s ist ein Verzeichnis", s.path)
	}
	err = os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s WindowState) record(width, height int) {
	size := windowSize{Width: width, Height: height}
	if !size.valid() {
		return
	}
	if err := s.save(size); err != nil {
		log.Printf("Fenstergröße konnte nicht gespeichert werden: %v", err)
	}
}

func (s WindowState) save(size windowSize) error {
	f, err := os.CreateTemp(filepath.Dir(s.path), ".window-size-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(size)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}
