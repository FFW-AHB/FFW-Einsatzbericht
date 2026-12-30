package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

func TestTemplatePDFKeepsLargePhotosWithCaptions(t *testing.T) {
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	current := manager.Core("uebung")
	if current == nil || current.Version == "1.0.0" {
		t.Fatal("expected the new bundled exercise template")
	}
	for _, tc := range []struct {
		name string
		tpl  *reporttemplate.Template
	}{
		{name: "new core explicit block", tpl: current},
		{name: "import implicit photos", tpl: &reporttemplate.Template{Version: "1.0.0", PDF: reporttemplate.PDFSpec{Title: "Einsatzbericht", Footer: "Seitenfuss"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			longWord := strings.Repeat("W", 57)
			pages := renderPhotoFixture(t, tc.tpl, []photoFixture{
				{640, 398, color.RGBA{R: 220, A: 255}, "Querformat eins\nZweite Zeile eins"},
				{640, 398, color.RGBA{G: 130, A: 255}, "Querformat zwei\nZweite Zeile zwei\n" + longWord + "\nLetzte Zeile zwei"},
				{400, 600, color.RGBA{B: 220, A: 255}, "Hochformat drei\nLetzte Zeile drei"},
			})
			if len(pages) != 4 {
				t.Fatalf("expected title page and three photo pages, got %d", len(pages))
			}
			if !bytes.Contains(pages[1], []byte("(Fotos \\(3\\))")) {
				t.Fatal("photo heading is not on the first image page")
			}
			for i, want := range []struct {
				ratio, minWidth, minHeight float64
				caption                    []string
			}{
				{640.0 / 398, 525, 320, []string{"Querformat eins", "Zweite Zeile eins"}},
				{640.0 / 398, 525, 320, []string{"Querformat zwei", "Zweite Zeile zwei", longWord[:55], longWord[55:], "Letzte Zeile zwei"}},
				{400.0 / 600, 300, 450, []string{"Hochformat drei", "Letzte Zeile drei"}},
			} {
				page := pages[i+1]
				photos := photoTransforms.FindAllSubmatch(page, -1)
				if len(photos) != 1 {
					t.Fatalf("photo page %d has %d images; expected one", i+1, len(photos))
				}
				photo := photos[0]
				w, h, x, y := pdfNumber(t, photo[1]), pdfNumber(t, photo[2]), pdfNumber(t, photo[3]), pdfNumber(t, photo[4])
				if math.Abs(w/h-want.ratio) > .001 || w < want.minWidth || h < want.minHeight || x < left || x+w > right+.01 {
					t.Errorf("unexpected size or aspect ratio on photo page %d: %s", i+1, photo[0])
				}
				lastY := y
				for _, line := range want.caption {
					text := regexp.MustCompile(`([\d.]+) ([\d.]+) Tm \(` + regexp.QuoteMeta(line) + `\) Tj ET`).FindSubmatch(page)
					if text == nil {
						t.Errorf("caption line %q missing from its photo page %d", line, i+1)
						continue
					}
					xText, yText := pdfNumber(t, text[1]), pdfNumber(t, text[2])
					if xText < x || yText >= lastY || yText < bottom || lastY-yText > 18 {
						t.Errorf("caption line %q is not directly below its photo: %s", line, text[0])
					}
					lastY = yText
				}
			}
		})
	}
}

func TestTemplatePDFContinuesCaptionOnlyWhenTooLongForPhotoPage(t *testing.T) {
	tpl := &reporttemplate.Template{PDF: reporttemplate.PDFSpec{Title: "Bericht"}}
	lines := make([]string, 70)
	for i := range lines {
		lines[i] = fmt.Sprintf("Beschriftung %02d", i+1)
	}
	pages := renderPhotoFixture(t, tpl, []photoFixture{{400, 600, color.White, strings.Join(lines, "\n")}})
	if len(pages) != 3 || !bytes.Contains(pages[1], []byte("(Beschriftung 01)")) || !photoTransforms.Match(pages[1]) || photoTransforms.Match(pages[2]) {
		t.Fatalf("expected the image followed by the caption and one continuation page, got %d pages", len(pages))
	}
	label := []byte(pdfText("Bildunterschrift zu Foto 1 (Fortsetzung)"))
	if !bytes.Contains(pages[2], label) || !bytes.Contains(pages[2], []byte("(Beschriftung 70)")) {
		t.Fatal("missing caption continuation label or final line")
	}
	for _, line := range lines {
		needle := []byte("(" + line + ")")
		if bytes.Count(pages[1], needle)+bytes.Count(pages[2], needle) != 1 {
			t.Errorf("caption line missing or duplicated: %q", line)
		}
	}
}

var photoTransforms = regexp.MustCompile(`q ([\d.]+) 0 0 ([\d.]+) ([\d.]+) ([\d.]+) cm /I\d+ Do Q`)
var plainPDFPageStream = regexp.MustCompile(`(?s)<<\s*/Length \d+ >>\nstream\n(.*?)\nendstream`)

type photoFixture struct {
	width, height int
	color         color.Color
	caption       string
}

func renderPhotoFixture(t *testing.T, tpl *reporttemplate.Template, fixtures []photoFixture) [][]byte {
	t.Helper()
	dir := t.TempDir()
	r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest}, model.Data{})
	for i, fixture := range fixtures {
		id := fmt.Sprintf("%032x", i+1)
		photo := model.Photo{ID: id, File: id + ".jpg", Caption: fixture.caption}
		r.Photos = append(r.Photos, photo)
		im := image.NewRGBA(image.Rect(0, 0, fixture.width, fixture.height))
		draw.Draw(im, im.Bounds(), image.NewUniform(fixture.color), image.Point{}, draw.Src)
		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, im, nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, photo.File), encoded.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "photos.pdf")
	if err := WriteTemplate(path, r, tpl, nil, "Testfeuerwehr", func(name string) string { return filepath.Join(dir, name) }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var pages [][]byte
	for _, m := range plainPDFPageStream.FindAllSubmatch(data, -1) {
		pages = append(pages, m[1])
	}
	return pages
}

func pdfNumber(t *testing.T, b []byte) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
