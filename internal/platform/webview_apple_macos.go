//go:build darwin && !ios

package platform

/*
void ffwMacSetInitialSize(int width, int height);
*/
import "C"

var macWindowResized func(int, int)

func WebRunMac(html string, handler func(string) string, width, height int, resized func(int, int)) error {
	macWindowResized = resized
	defer func() { macWindowResized = nil }()
	C.ffwMacSetInitialSize(C.int(width), C.int(height))
	return WebRun(html, handler)
}

//export ffwMacWindowResized
func ffwMacWindowResized(width, height C.int) {
	if macWindowResized != nil {
		macWindowResized(int(width), int(height))
	}
}
