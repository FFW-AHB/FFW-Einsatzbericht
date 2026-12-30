package webapp

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/model"
)

// Four asymmetric, unambiguous corners in stored raster order: red, green, blue, white.
func exifPhoto(t *testing.T, orientation byte, order binary.ByteOrder) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 64, 32))
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			im.SetRGBA(x, y, colors[y/16*2+x/32])
		}
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, im, nil); err != nil {
		t.Fatal(err)
	}
	tiff := make([]byte, 26)
	order.PutUint16(tiff, 0x4949)
	if order == binary.BigEndian {
		order.PutUint16(tiff, 0x4d4d)
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)
	order.PutUint16(tiff[10:], 0x112)
	order.PutUint16(tiff[12:], 3)
	order.PutUint32(tiff[14:], 1)
	order.PutUint16(tiff[18:], uint16(orientation))
	b := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 34}, []byte("Exif\x00\x00")...)
	return append(append(b, tiff...), jpg.Bytes()[2:]...)
}

func checkPhoto(t *testing.T, jpg []byte, w, h int, want string) {
	t.Helper()
	im, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	if b := im.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("got dimensions %v, want %dx%d", b, w, h)
	}
	var got []byte
	for _, p := range []image.Point{{4, 4}, {w - 5, 4}, {4, h - 5}, {w - 5, h - 5}} {
		r, g, b, _ := im.At(p.X, p.Y).RGBA()
		switch {
		case r > 45000 && g > 45000 && b > 45000:
			got = append(got, 'W')
		case r > g && r > b:
			got = append(got, 'R')
		case g > b:
			got = append(got, 'G')
		default:
			got = append(got, 'B')
		}
	}
	if string(got) != want {
		t.Fatalf("image corners %s, want %s", got, want)
	}
}

func TestPhotoReadHandlesAllJPEGEXIFOrientations(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	file := "11111111111111111111111111111111.jpg"
	params, _ := json.Marshal(map[string]string{"file": file})
	want := []string{"RGBW", "GRWB", "WBGR", "BWRG", "RBGW", "BRWG", "WGBR", "GWRB"}
	for i, corners := range want {
		for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			t.Run(fmt.Sprintf("%d/%s", i+1, order), func(t *testing.T) {
				raw := exifPhoto(t, byte(i+1), order)
				if err := os.WriteFile(app.store.PhotoPath(file), raw, 0600); err != nil {
					t.Fatal(err)
				}
				result, err := app.call(Request{Method: "photo.read", Params: params})
				if err != nil {
					t.Fatal(err)
				}
				jpg, err := decodePhoto(result.(string))
				if err != nil {
					t.Fatal(err)
				}
				w, h := 64, 32
				if i >= 4 {
					w, h = h, w
				}
				checkPhoto(t, jpg, w, h, corners)
			})
		}
	}
}

func TestPhotoImportPreservesPNGAndWebPOrientation(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	// Lossless synthetic four-color fixtures with EXIF Orientation 6.
	for format, payload := range map[string]string{
		"png":  "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAgCAIAAAAt/+nTAAAAGmVYSWZNTQAqAAAACAABARIAAwAAAAEABgAAAAAAANZnS2kAAABOSURBVHic7dfBCQAwDMPAuJN383QKIwq6AQwir2SnK7e7f7rzfQbQDKAZQDOAZgDNAJoBtMx0P4ItPxzfX8AAmgE0A2gG0AygGUAzgPYAWJwEvIwcEsMAAAAASUVORK5CYII=",
		"webp": "UklGRmwAAABXRUJQVlA4WAoAAAAIAAAAPwAAHwAAVlA4TCwAAAAvP8AHAB8gEEhSn3wNAUGR/6Pt//wHm1WASIDEk570pIlMjej/BBSPvoJDX0VYSUYaAAAATU0AKgAAAAgAAQESAAMAAAABAAYAAAAAAAA=",
	} {
		t.Run(format, func(t *testing.T) {
			params, _ := json.Marshal(map[string]string{"data": payload})
			result, err := app.call(Request{Method: "photo.import", Params: params})
			if err != nil {
				t.Fatal(err)
			}
			photo := result.(model.Photo)
			b, err := os.ReadFile(app.store.PhotoPath(photo.File))
			if err != nil {
				t.Fatal(err)
			}
			checkPhoto(t, b, 32, 64, "BRWG")
		})
	}
}

func TestPhotoReadRejectsLinksOutsidePhotoDirectory(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.jpg")
	if err := os.WriteFile(outside, exifPhoto(t, 6, binary.BigEndian), 0600); err != nil {
		t.Fatal(err)
	}
	file := "11111111111111111111111111111111.jpg"
	if err := os.Symlink(outside, app.store.PhotoPath(file)); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	params, _ := json.Marshal(map[string]string{"file": file})
	if _, err := app.call(Request{Method: "photo.read", Params: params}); err == nil {
		t.Fatal("read followed a link outside the photo directory")
	}
}

func TestPhotoImportRejectsOversizedJPEGDimensions(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	raw := exifPhoto(t, 6, binary.BigEndian)
	sof := bytes.Index(raw, []byte{0xff, 0xc0})
	if sof < 0 {
		t.Fatal("fixture is not a baseline JPEG")
	}
	// Advertise 100 MP in a file too small to contain that raster.
	binary.BigEndian.PutUint16(raw[sof+5:], 10000)
	binary.BigEndian.PutUint16(raw[sof+7:], 10000)
	params, _ := json.Marshal(map[string]string{"data": base64.StdEncoding.EncodeToString(raw)})
	if _, err := app.call(Request{Method: "photo.import", Params: params}); err == nil || !strings.Contains(err.Error(), "zu groß") {
		t.Fatalf("expected raster limit to reject the file before decoding: %v", err)
	}
}

func TestReportPhotoOrientationAndRotation(t *testing.T) {
	for _, kind := range []string{"import", "legacy"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			app, err := New(root, os.DirFS("../.."))
			if err != nil {
				t.Fatal(err)
			}
			invoke := func(method string, p any) (any, error) {
				b, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				return app.call(Request{Method: method, Params: b})
			}
			call := func(method string, p any) any {
				t.Helper()
				r, err := invoke(method, p)
				if err != nil {
					t.Fatalf("%s: %v", method, err)
				}
				return r
			}
			raw := exifPhoto(t, 6, binary.LittleEndian)
			// Decode the RPC generically so the test fails at runtime before the new schema exists.
			encoded := func(v any) map[string]any {
				t.Helper()
				b, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				var m map[string]any
				if err = json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				return m
			}
			r := call("new", map[string]string{"type": "uebung"}).(reportView)
			r.Data["thema"], r.Data["leiter"] = "Fotoübung", []any{"Testperson"}
			r.Data["datum"], r.Data["beginn"] = "2026-03-01", "09:00"
			r.Data["endeDatum"], r.Data["ende"] = "2026-03-01", "10:00"
			ph := encoded(call("photo.import", map[string]string{"data": base64.StdEncoding.EncodeToString(raw)}))
			path := filepath.Join(root, "photos", ph["file"].(string))
			if kind == "legacy" {
				if err = os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "import" {
				checkPhoto(t, original, 32, 64, "BRWG")
				if bytes.Contains(original, []byte("Exif\x00\x00")) {
					t.Fatal("normalization retained EXIF")
				}
			}
			read := func(turns int) []byte {
				t.Helper()
				url := call("photo.read", map[string]any{"file": ph["file"], "quarterTurns": turns}).(string)
				jpg, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/jpeg;base64,"))
				if e != nil {
					t.Fatal(e)
				}
				return jpg
			}
			checkPhoto(t, read(0), 32, 64, "BRWG")
			checkPhoto(t, read(1), 64, 32, "WBGR")
			report := encoded(r.Report)
			report["photos"] = []any{ph}
			ph["quarterTurns"] = 1
			call("save", map[string]any{"report": report})
			params := map[string]string{"id": r.ID}
			if got := call("get", params).(reportView); encoded(got.Photos[0])["quarterTurns"] != float64(1) {
				t.Fatalf("rotation did not persist: %+v", got.Photos[0])
			}
			ph["quarterTurns"] = 4
			if _, e := invoke("save", map[string]any{"report": report}); e == nil {
				t.Fatal("save accepted invalid turns")
			}
			ph["quarterTurns"] = 1
			review := call("report.issues", params).(reportIssueSnapshot)
			call("report.finalize", map[string]string{"id": r.ID, "revision": review.Revision})
			ph["quarterTurns"] = 2
			if _, e := invoke("save", map[string]any{"report": report}); e == nil {
				t.Fatal("rotated a finalized report")
			}
			result := call("export", map[string]string{"id": r.ID, "action": "generate"}).(map[string]string)
			data, err := os.ReadFile(filepath.Join(root, "export", r.ID, result["filename"]))
			if err != nil {
				t.Fatal(err)
			}
			pattern := regexp.MustCompile(`/Width 64 /Height 32 /ColorSpace /DeviceRGB[^>]* /Length ([0-9]+) >>\nstream\n`)
			m := pattern.FindSubmatchIndex(data)
			if m == nil {
				t.Fatal("rotated photo XObject missing from generated PDF")
			}
			n, err := strconv.Atoi(string(data[m[2]:m[3]]))
			if err != nil || n > len(data)-m[1] {
				t.Fatalf("bad photo stream length %d: %v", n, err)
			}
			checkPhoto(t, data[m[1]:m[1]+n], 64, 32, "WBGR")
			now, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(now, original) {
				t.Fatalf("source photo changed: %v", err)
			}
		})
	}
}
