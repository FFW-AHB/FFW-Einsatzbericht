// Package photoimage bounds and orients report photos before they reach a renderer.
package photoimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/riff"
	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
	_ "golang.org/x/image/webp"
)

const (
	MaxBytes     = 32 << 20 // Also bound the Android gallery bridge's private staging copy.
	maxDimension = 16000
	maxPixels    = 50_000_000
	maxOutput    = 1600
)

var errTooLarge = errors.New("Foto ist zu groß")

func Read(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err == nil && len(b) > MaxBytes {
		return nil, errTooLarge
	}
	return b, err
}

// ReadFile reads a regular file, not a symlink, and does not resolve a filename
// outside its parent directory. Callers must supply the app-owned directory.
func ReadFile(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("Ungültiger Fotopfad")
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	parent, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !parent.IsDir() {
		return nil, errors.New("Ungültiges Fotoverzeichnis")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	if !os.SameFile(parent, opened) {
		return nil, errors.New("Fotoverzeichnis wurde geändert")
	}
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errors.New("Ungültige Fotodatei")
	}
	if before.Size() > MaxBytes {
		return nil, errTooLarge
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, info) {
		return nil, errors.New("Fotodatei wurde geändert")
	}
	return Read(f)
}

func ValidTurns(turns int) bool { return 0 <= turns && turns <= 3 }

func checkedFormat(data []byte) (string, error) {
	if len(data) > MaxBytes {
		return "", errTooLarge
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if !withinSourceBounds(c.Width, c.Height) {
		return "", errTooLarge
	}
	if format == "webp" {
		if err := checkWebPFrame(data, c); err != nil {
			return "", err
		}
	}
	return format, nil
}

func withinSourceBounds(w, h int) bool {
	return w > 0 && h > 0 && w <= maxDimension && h <= maxDimension && w*h <= maxPixels
}

func checkWebPFrame(data []byte, canvas image.Config) error {
	// DecodeConfig can return at VP8X (the canvas), but Decode allocates from
	// the first VP8/VP8L frame. Use the same RIFF and codec readers as Decode.
	_, chunks, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	for {
		id, size, payload, err := chunks.Next()
		if err != nil {
			return err
		}
		var w, h int
		switch string(id[:]) {
		case "VP8 ":
			if size > uint32(len(data)) {
				return io.ErrUnexpectedEOF
			}
			d := vp8.NewDecoder()
			d.Init(payload, int(size))
			frame, err := d.DecodeFrameHeader()
			if err != nil {
				return err
			}
			w, h = frame.Width, frame.Height
		case "VP8L":
			frame, err := vp8l.DecodeConfig(payload)
			if err != nil {
				return err
			}
			w, h = frame.Width, frame.Height
		default:
			continue
		}
		if !withinSourceBounds(w, h) {
			return errTooLarge
		}
		if w != canvas.Width || h != canvas.Height {
			return errors.New("WebP-Bildgröße stimmt nicht mit der Bildfläche überein")
		}
		return nil
	}
}

// Decode corrects source EXIF once, then applies the report's clockwise turns.
func Decode(data []byte, turns int) (image.Image, error) {
	if !ValidTurns(turns) {
		return nil, errors.New("Ungültige Fotodrehung")
	}
	format, err := checkedFormat(data)
	if err != nil {
		return nil, err
	}
	return decode(data, orientation(data, format), turns)
}

func decode(data []byte, exif, turns int) (image.Image, error) {
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) > maxOutput {
		scale := float64(maxOutput) / float64(max(w, h))
		dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))))
		draw.CatmullRom.Scale(dst, dst.Bounds(), im, b, draw.Src, nil)
		im = dst
	}
	im = orient(im, exif)
	if turns != 0 {
		im = orient(im, [4]int{1, 6, 3, 8}[turns])
	}
	return im, nil
}

// JPEG returns display-ready JPEG bytes without rewriting photos on disk.
func JPEG(data []byte, turns int) ([]byte, error) {
	// Do not hand legacy metadata to WebView: it must not apply EXIF again.
	im, err := Decode(data, turns)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, im, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SampledJPEG transfers only orientation from an Android gallery original to
// its native, unoriented JPEG sample. The store can then normalize both the
// original and sampled imports through the same Decode path.
func SampledJPEG(sample, original []byte) ([]byte, error) {
	if len(sample) > MaxBytes || len(original) > MaxBytes {
		return nil, errTooLarge
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(sample))
	if err != nil {
		return nil, err
	}
	if !withinSourceBounds(size.Width, size.Height) || max(size.Width, size.Height) > maxOutput {
		return nil, errTooLarge
	}
	// The native decoder has already sampled the original. Never decode its raster here.
	_, format, err := image.DecodeConfig(bytes.NewReader(original))
	if err != nil {
		return nil, err
	}
	exif := orientation(original, format)
	if exif == 1 {
		return sample, nil
	}
	// APP1 EXIF, big-endian TIFF, one inline SHORT and no linked IFD.
	segment := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	segment[29] = byte(exif)
	if len(sample)+len(segment) > MaxBytes {
		return nil, errTooLarge
	}
	out := make([]byte, 0, len(sample)+len(segment))
	out = append(out, sample[:2]...) // JPEG SOI stays first.
	out = append(out, segment...)
	return append(out, sample[2:]...), nil
}

func orient(im image.Image, exif int) image.Image {
	if exif == 1 {
		return im
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if exif >= 5 {
		ow, oh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x, y
			switch exif {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, im.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func orientation(data []byte, format string) int {
	switch format {
	case "jpeg":
		// Walk actual JPEG marker segments, never scan arbitrary bytes for a TIFF header.
		for p := 2; p < len(data) && data[p] == 0xff; {
			for p < len(data) && data[p] == 0xff {
				p++
			}
			if len(data)-p < 3 || data[p] == 0xda || data[p] == 0xd9 {
				break
			}
			marker := data[p]
			p++
			if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
				continue
			}
			n := int(binary.BigEndian.Uint16(data[p:]))
			if n < 2 || n > len(data)-p {
				break
			}
			segment := data[p+2 : p+n]
			if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
				if v := tiffOrientation(segment[6:]); v != 0 {
					return v
				}
			}
			p += n
		}
	case "png":
		for p := 8; len(data)-p >= 12; {
			n := int64(binary.BigEndian.Uint32(data[p:]))
			if n > int64(len(data)-p-12) {
				break
			}
			if string(data[p+4:p+8]) == "eXIf" {
				if v := tiffOrientation(data[p+8 : p+8+int(n)]); v != 0 {
					return v
				}
			}
			if string(data[p+4:p+8]) == "IEND" {
				break
			}
			p += 12 + int(n)
		}
	case "webp":
		// RIFF chunk lengths are little-endian and padded to an even byte boundary.
		end := min(int64(len(data)), 8+int64(binary.LittleEndian.Uint32(data[4:])))
		for p := 12; end-int64(p) >= 8; {
			n := int64(binary.LittleEndian.Uint32(data[p+4:]))
			if n+n%2 > end-int64(p)-8 {
				break
			}
			if string(data[p:p+4]) == "EXIF" {
				exif := bytes.TrimPrefix(data[p+8:p+8+int(n)], []byte("Exif\x00\x00"))
				if v := tiffOrientation(exif); v != 0 {
					return v
				}
			}
			p += 8 + int(n+n%2)
		}
	}
	return 1
}

// Only the primary TIFF IFD's inline SHORT Orientation is relevant. Never
// follow nested IFDs, embedded thumbnails, or untrusted value offsets.
func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(data[2:]) != 42 {
		return 0
	}
	offset := int64(order.Uint32(data[4:]))
	if offset < 8 || offset > int64(len(data)-2) {
		return 0
	}
	ifd := data[offset:]
	count := int(order.Uint16(ifd))
	if count > (len(ifd)-2)/12 {
		return 0
	}
	for i := 0; i < count; i++ {
		tag := ifd[2+i*12:]
		if order.Uint16(tag) == 0x112 && order.Uint16(tag[2:]) == 3 && order.Uint32(tag[4:]) == 1 {
			v := int(order.Uint16(tag[8:]))
			if v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 0
}
