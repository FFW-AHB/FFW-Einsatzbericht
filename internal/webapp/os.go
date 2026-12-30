package webapp

import "runtime"

func platformIsMobile() bool { return runtime.GOOS == "ios" || runtime.GOOS == "android" }
