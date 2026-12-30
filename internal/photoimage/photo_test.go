package photoimage

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestWebPFrameMustMatchExtendedCanvas(t *testing.T) {
	// Synthetic 3×2 red images; exercise both frame decoders with and without VP8X.
	for name, encoded := range map[string]string{
		"VP8":  "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoDAAIAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA=",
		"VP8L": "UklGRhwAAABXRUJQVlA4TA8AAAAvAkAAAAcQ/Y/+ByKi/wEA",
	} {
		t.Run(name, func(t *testing.T) {
			plain, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if im, err := Decode(plain, 0); err != nil || im.Bounds().Size() != image.Pt(3, 2) {
				t.Fatalf("simple image: %v, %v", im, err)
			}
			extended := append(append([]byte(nil), plain[:12]...), []byte("VP8X\x0a\x00\x00\x00\x00\x00\x00\x00\x02\x00\x00\x01\x00\x00")...)
			extended = append(extended, plain[12:]...)
			binary.LittleEndian.PutUint32(extended[4:], uint32(len(extended)-8))
			if im, err := Decode(extended, 0); err != nil || im.Bounds().Size() != image.Pt(3, 2) {
				t.Fatalf("matching extended image: %v, %v", im, err)
			}
			extended[24] = 1 // The declared canvas is now 2×2, but the frame remains 3×2.
			if _, err := Decode(extended, 0); err == nil {
				t.Fatal("accepted an extended canvas that disagrees with the frame")
			}
		})
	}
}

func TestSampledJPEGUsesOriginalOrientationWithoutRecompressing(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			im.SetRGBA(x, y, [4]color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}[y/8*2+x/16])
		}
	}
	var jpegSample bytes.Buffer
	if err := jpeg.Encode(&jpegSample, im, nil); err != nil {
		t.Fatal(err)
	}
	sample := jpegSample.Bytes()
	// Generate a valid 64 MP JPEG that fits the file-size cap without allocating
	// a 64 MP raster. The native sample omits EXIF; each original carries Orientation 6.
	var large bytes.Buffer
	if err := jpeg.Encode(&large, uniformPhoto{image.NewUniform(color.White), image.Rect(0, 0, 8000, 8000)}, nil); err != nil {
		t.Fatal(err)
	}
	jpegWithEXIF := append([]byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"), large.Bytes()[2:]...)
	if _, err := Decode(jpegWithEXIF, 0); err != errTooLarge {
		t.Fatalf("expected the original 64 MP raster to require native sampling, got %v", err)
	}
	for name, original := range map[string][]byte{
		"JPEG": jpegWithEXIF,
		"PNG":  mustPhotoBase64(t, "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAgCAIAAAAt/+nTAAAAGmVYSWZNTQAqAAAACAABARIAAwAAAAEABgAAAAAAANZnS2kAAABOSURBVHic7dfBCQAwDMPAuJN383QKIwq6AQwir2SnK7e7f7rzfQbQDKAZQDOAZgDNAJoBtMx0P4ItPxzfX8AAmgE0A2gG0AygGUAzgPYAWJwEvIwcEsMAAAAASUVORK5CYII="),
		"WebP": mustPhotoBase64(t, "UklGRmwAAABXRUJQVlA4WAoAAAAIAAAAPwAAHwAAVlA4TCwAAAAvP8AHAB8gEEhSn3wNAUGR/6Pt//wHm1WASIDEk570pIlMjej/BBSPvoJDX0VYSUYaAAAATU0AKgAAAAgAAQESAAMAAAABAAYAAAAAAAA="),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := SampledJPEG(sample, original)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasSuffix(got, sample[2:]) {
				t.Fatal("compressed sample was changed")
			}
			rotated, err := Decode(got, 0)
			if err != nil || rotated.Bounds().Size() != image.Pt(16, 32) {
				t.Fatalf("orientation did not reach sample: %v", err)
			}
			r, g, b, _ := rotated.At(3, 3).RGBA()
			if b <= r || b <= g {
				t.Fatal("clockwise orientation did not put the blue corner at top left")
			}
		})
	}
}

type uniformPhoto struct {
	*image.Uniform
	bounds image.Rectangle
}

func (im uniformPhoto) Bounds() image.Rectangle { return im.bounds }

func mustPhotoBase64(t *testing.T, data string) []byte {
	t.Helper()
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}
