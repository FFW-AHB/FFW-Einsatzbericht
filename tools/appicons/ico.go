package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"

	"golang.org/x/image/draw"
)

var windowsSizes = []int{16, 24, 32, 48, 64, 128, 256}

// writeICO writes a multi-resolution Windows icon with PNG image entries.
func writeICO(w io.Writer, src image.Image) error {
	entries := make([][]byte, len(windowsSizes))
	for i, size := range windowsSizes {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var b bytes.Buffer
		if err := png.Encode(&b, dst); err != nil {
			return err
		}
		entries[i] = b.Bytes()
	}
	var out bytes.Buffer
	// ICONDIR: reserved, type (icon), number of images.
	if err := binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(entries))}); err != nil {
		return err
	}
	offset := uint32(6 + 16*len(entries))
	for i, data := range entries {
		size := windowsSizes[i]
		// Width and height are represented as zero for 256 pixels.
		out.Write([]byte{byte(size % 256), byte(size % 256), 0, 0})
		if err := binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32}); err != nil {
			return err
		}
		if err := binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(data)), offset}); err != nil {
			return err
		}
		offset += uint32(len(data))
	}
	for _, data := range entries {
		out.Write(data)
	}
	n, err := w.Write(out.Bytes())
	if err != nil {
		return err
	}
	if n != out.Len() {
		return fmt.Errorf("short ICO write: %d of %d bytes", n, out.Len())
	}
	return nil
}
