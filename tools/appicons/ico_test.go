package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestICO(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	src.SetNRGBA(128, 128, color.NRGBA{255, 0, 0, 255})
	var out bytes.Buffer
	if err := writeICO(&out, src); err != nil {
		t.Fatal(err)
	}
	b := out.Bytes()
	if len(b) < 6 || binary.LittleEndian.Uint16(b[:2]) != 0 || binary.LittleEndian.Uint16(b[2:4]) != 1 || int(binary.LittleEndian.Uint16(b[4:6])) != len(windowsSizes) {
		t.Fatal("invalid ICONDIR")
	}
	end := 6 + 16*len(windowsSizes)
	for i, size := range windowsSizes {
		e := b[6+i*16 : 6+(i+1)*16]
		if int(e[0]) != size%256 || int(e[1]) != size%256 || binary.LittleEndian.Uint16(e[6:8]) != 32 {
			t.Fatal("invalid entry", size)
		}
		n := int(binary.LittleEndian.Uint32(e[8:12]))
		off := int(binary.LittleEndian.Uint32(e[12:16]))
		if off != end || n <= 0 || off+n > len(b) {
			t.Fatal("invalid image offset", size)
		}
		img, err := png.Decode(bytes.NewReader(b[off : off+n]))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != image.Pt(size, size) {
			t.Fatal("invalid image size", size)
		}
		_, _, _, a := img.At(0, 0).RGBA()
		if a != 0 {
			t.Fatal("transparency lost", size)
		}
		end = off + n
	}
	if end != len(b) {
		t.Fatal("trailing bytes")
	}
}
