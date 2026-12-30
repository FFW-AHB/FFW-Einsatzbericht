package platform

import (
	"go/build"
	"testing"
)

func TestLinuxShareImplementationIsExcludedFromAndroid(t *testing.T) {
	ctx := build.Default
	ctx.GOOS = "android"
	ctx.GOARCH = "arm64"
	ctx.CgoEnabled = true
	matched, err := ctx.MatchFile(".", "share_linux.go")
	if err != nil {
		t.Fatal(err)
	}
	if matched {
		t.Fatal("Linux GTK sharing implementation must not be selected for Android")
	}
}
