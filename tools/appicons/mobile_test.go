package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestMobileLauncherAssets(t *testing.T) {
	original, err := filepath.Abs("../../img")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(original, "FFW-Einsatzbericht-Schild.png"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("img", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("img/FFW-Einsatzbericht-Schild.png", source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct {
		name string
		size int
	}{
		{"AppIcon-Android.png", 192},
		{"AppIcon-iOS.png", 1024},
	} {
		t.Run(spec.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("img", spec.name))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != spec.size || img.Bounds().Dy() != spec.size {
				t.Fatalf("got %s, want square %d px", img.Bounds(), spec.size)
			}
			if spec.size == 192 {
				// Check the full visible shield against a circular mask with a small safety margin.
				center, radius := float64(spec.size)/2, float64(spec.size)*0.475
				var opaquePixels int
				for y := 0; y < spec.size; y++ {
					for x := 0; x < spec.size; x++ {
						_, _, _, a := img.At(x, y).RGBA()
						dx, dy := float64(x)+0.5-center, float64(y)+0.5-center
						if a != 0 && dx*dx+dy*dy > radius*radius {
							t.Fatalf("visible Android pixel (%d,%d) outside mask safety area", x, y)
						}
						if a == 0xffff {
							opaquePixels++
						}
					}
				}
				if opaquePixels < spec.size*spec.size/3 {
					t.Fatal("Android shield is too small")
				}
			} else {
				// PNG IHDR color type 2 is truecolor RGB without an alpha channel.
				backing := img.At(0, 0)
				r, g, b, a := backing.RGBA()
				if data[25] != 2 || a != 0xffff || (r == 0xffff && g == 0xffff && b == 0xffff) {
					t.Fatal("iOS must be truecolor RGB with opaque, nonwhite, full-bleed backing")
				}
				// A rounded square with a conservative corner radius should only clip backing.
				radius := spec.size * 24 / 100
				for y := 0; y < spec.size; y++ {
					for x := 0; x < spec.size; x++ {
						dx := max(0, radius-min(x, spec.size-1-x))
						dy := max(0, radius-min(y, spec.size-1-y))
						if dx*dx+dy*dy > radius*radius && img.At(x, y) != backing {
							t.Fatalf("iOS shield intersects rounded corner at (%d,%d)", x, y)
						}
					}
				}
				if img.At(spec.size/2, spec.size/2) == backing {
					t.Fatal("iOS shield is missing")
				}
			}
			checkedIn, err := os.ReadFile(filepath.Join(original, spec.name))
			if err != nil {
				t.Fatal(err)
			}
			asset, err := png.Decode(bytes.NewReader(checkedIn))
			if err != nil {
				t.Fatal(err)
			}
			if asset.Bounds() != img.Bounds() || checkedIn[25] != data[25] {
				t.Fatal("regenerate the checked-in assets with go run ./tools/appicons")
			}
			for y := 0; y < spec.size; y++ {
				for x := 0; x < spec.size; x++ {
					if asset.At(x, y) != img.At(x, y) {
						t.Fatal("regenerate the checked-in assets with go run ./tools/appicons")
					}
				}
			}
		})
	}
}
