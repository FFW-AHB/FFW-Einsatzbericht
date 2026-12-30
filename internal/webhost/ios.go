//go:build ios

package webhost

import "ffw-einsatzbericht/internal/platform"

func DataRoot() (string, error) { return platform.WebDataRoot() }

// iOS owns the window dimensions; desktop launch arguments have no effect.
type WindowState struct{}

func PrepareWindow(_ string, _ []string) (WindowState, error) { return WindowState{}, nil }

func Run(html string, _ []byte, handler func(string) string, _ WindowState) error {
	return platform.WebRun(html, handler)
}
