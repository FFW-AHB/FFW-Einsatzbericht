// Command appicons generates platform PNGs from the central shield artwork.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

func run() error {
	f, err := os.Open("img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		return err
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	if src.Bounds().Dx() != src.Bounds().Dy() {
		return fmt.Errorf("source must be square")
	}
	for _, spec := range []struct {
		name    string
		size    int
		fill    int // Percent of the canvas occupied by the source square.
		backing color.Color
	}{
		// iOS applies its own corner mask; supply a full-bleed RGB image.
		{"img/AppIcon-iOS.png", 1024, 78, color.RGBA{R: 34, G: 45, B: 71, A: 255}},
		// Keep the shield's shoulders within a circular launcher mask.
		{"img/AppIcon-Android.png", 192, 70, nil},
		{"img/AppIcon-Linux.png", 256, 100, nil},
	} {
		dst := image.NewRGBA(image.Rect(0, 0, spec.size, spec.size))
		if spec.backing != nil {
			draw.Draw(dst, dst.Bounds(), image.NewUniform(spec.backing), image.Point{}, draw.Src)
		}
		inset := (spec.size - spec.size*spec.fill/100) / 2
		draw.CatmullRom.Scale(dst, dst.Bounds().Inset(inset), src, src.Bounds(), draw.Over, nil)
		out, err := os.Create(spec.name)
		if err != nil {
			return err
		}
		err = png.Encode(out, dst)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Println(spec.name)
	}
	out, err := os.Create("img/AppIcon-Windows.ico")
	if err != nil {
		return err
	}
	err = writeICO(out, src)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Println("img/AppIcon-Windows.ico")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
