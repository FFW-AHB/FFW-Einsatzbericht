//go:build !darwin && !android && !ios && !linux && !windows

package platform

func Share(path string) (bool, error) { return false, nil }
