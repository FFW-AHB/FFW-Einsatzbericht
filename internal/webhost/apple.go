//go:build darwin && !ios

package webhost

import "ffw-einsatzbericht/internal/platform"

func DataRoot() (string, error) { return platform.WebDataRoot() }

func Run(html string, _ []byte, handler func(string) string, window WindowState) error {
	return platform.WebRunMac(html, handler, window.initial.Width, window.initial.Height, window.record)
}
