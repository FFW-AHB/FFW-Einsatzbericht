// Package pdf creates local A4 PDFs with no external renderer or network dependency.
package pdf

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"ffw-einsatzbericht/internal/model"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	pageW  = 595.0
	pageH  = 842.0
	left   = 34.0
	right  = 561.0
	bottom = 40.0
)

type doc struct {
	objs    [][]byte
	pages   []int
	buf     bytes.Buffer
	y       float64
	images  map[string]int
	refs    map[string]int
	nextImg int
	logo    string
	brand   string
	footer  string
	crypt   *publicKeyEncryption
	err     error
}

func (d *doc) obj(b []byte) int { d.objs = append(d.objs, b); return len(d.objs) }
func (d *doc) stream(dict string, b []byte) []byte {
	if d.crypt != nil && d.err == nil {
		b, d.err = d.crypt.encryptObject(len(d.objs)+1, 0, b)
	}
	return append(append([]byte(fmt.Sprintf("<< %s /Length %d >>\nstream\n", dict, len(b))), b...), []byte("\nendstream")...)
}
func (d *doc) cmd(s string, a ...any) { fmt.Fprintf(&d.buf, s, a...); d.buf.WriteByte('\n') }
func pdfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		var c byte
		switch {
		case r >= 32 && r <= 255:
			c = byte(r)
		case r == '–':
			c = 150
		case r == '—':
			c = 151
		case r == '„':
			c = 132
		case r == '“':
			c = 147
		case r == '”':
			c = 148
		case r == '’':
			c = 146
		case r == '€':
			c = 128
		case r == '…':
			c = 133
		case r == '•':
			c = 149
		case r == '✓':
			c = '+'
		default:
			c = '?'
		}
		if c == '(' || c == ')' || c == '\\' {
			b.WriteByte('\\')
		}
		if c >= 127 {
			fmt.Fprintf(&b, "\\%03o", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
func (d *doc) text(x, y, size float64, s string, bold bool, r, g, b float64) {
	f := "F1"
	if bold {
		f = "F2"
	}
	d.cmd("BT /%s %.2f Tf %.3f %.3f %.3f rg 1 0 0 1 %.2f %.2f Tm (%s) Tj ET", f, size, r, g, b, x, y, pdfText(s))
}
func (d *doc) rect(x, y, w, h float64, fill bool, r, g, b float64) {
	op := "S"
	kind := "RG"
	if fill {
		op = "f"
		kind = "rg"
	}
	d.cmd("%.3f %.3f %.3f %s %.2f %.2f %.2f %.2f re %s", r, g, b, kind, x, y, w, h, op)
}
func (d *doc) finishPage() {
	if d.buf.Len() == 0 {
		return
	}
	if d.footer != "" {
		d.text(left, 23, 8, d.footer, false, .45, .45, .45)
	}
	content := d.obj(d.stream("", d.buf.Bytes()))
	var r strings.Builder
	for name, id := range d.refs {
		fmt.Fprintf(&r, "/%s %d 0 R ", name, id)
	}
	p := d.obj([]byte(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> /XObject << %s >> >> /Contents %d 0 R >>", pageW, pageH, r.String(), content)))
	d.pages = append(d.pages, p)
	d.buf.Reset()
	d.refs = map[string]int{}
}
func (d *doc) page() {
	d.finishPage()
	d.y = pageH - 40
	d.rect(0, 0, pageW, pageH, true, 1, 1, 1)
}
func (d *doc) need(h float64) {
	if d.y-h < bottom {
		d.page()
	}
}
func (d *doc) image(data []byte, key string) (string, float64, float64, error) {
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return "", 0, 0, e
	}
	return d.raster(im, key)
}

func (d *doc) raster(im image.Image, key string) (string, float64, float64, error) {
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	if id, ok := d.images[key]; ok {
		return fmt.Sprintf("I%d", id), float64(w), float64(h), nil
	}
	var b bytes.Buffer
	flat := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), im, im.Bounds().Min, draw.Over)
	if e := jpeg.Encode(&b, flat, &jpeg.Options{Quality: 88}); e != nil {
		return "", 0, 0, e
	}
	id := d.obj(d.stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode", w, h), b.Bytes()))
	d.images[key] = id
	return fmt.Sprintf("I%d", id), float64(w), float64(h), nil
}
func (d *doc) drawImage(name string, x, y, w, h float64) {
	id, _ := strconv.Atoi(strings.TrimPrefix(name, "I"))
	d.refs[name] = id
	d.cmd("q %.2f 0 0 %.2f %.2f %.2f cm /%s Do Q", w, h, x, y, name)
}
func helveticaGlyphWidth(r rune) float64 {
	switch r {
	case ' ':
		return 278
	case 'A', 'B', 'E', 'K', 'P', 'V', 'X', 'Y', 'Ä':
		return 667
	case 'C', 'D', 'H', 'N', 'R', 'U', 'Ü':
		return 722
	case 'F', 'T':
		return 611
	case 'G', 'O', 'Q', 'Ö':
		return 778
	case 'I':
		return 278
	case 'J':
		return 500
	case 'L':
		return 556
	case 'M':
		return 833
	case 'S', 'Z':
		return 667
	case 'W':
		return 944
	case 'a', 'b', 'd', 'e', 'g', 'h', 'n', 'o', 'p', 'q', 'u', 'ä', 'ö', 'ü':
		return 556
	case 'c', 'k', 's', 'v', 'x', 'y', 'z':
		return 500
	case 'f', 't':
		return 278
	case 'i', 'j', 'l':
		return 222
	case 'm':
		return 833
	case 'r':
		return 333
	case 'w':
		return 722
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '?', 'ẞ':
		return 556
	case 'ß':
		return 611
	case '.', ',', ':', ';', '!', '\'', '|':
		return 278
	case '-', '–':
		return 556
	case '—', '…':
		return 1000
	default:
		return 1000
	}
}
func headerWidth(s string, size float64) float64 {
	units := 0.0
	for _, r := range s {
		units += helveticaGlyphWidth(r)
	}
	return units * size / 1000
}
func fitHeaderText(s string, maxW float64) (string, float64) {
	size := 9.0
	for size > 7 && headerWidth(s, size) > maxW {
		size -= .5
	}
	if headerWidth(s, size) <= maxW {
		return s, size
	}
	runes := []rune(s)
	for len(runes) > 0 && headerWidth(strings.TrimSpace(string(runes))+"…", size) > maxW {
		runes = runes[:len(runes)-1]
	}
	return strings.TrimSpace(string(runes)) + "…", size
}
func (d *doc) header(title, sub string, logo []byte) {
	d.need(74)
	if name, w, h, e := d.image(logo, "logo"); e == nil {
		width := 44.0
		height := width * h / w
		if height > 58 {
			height = 58
			width = height * w / h
		}
		d.drawImage(name, left, d.y-height, width, height)
	}
	brand, brandSize := fitHeaderText(d.brand, right-left-58)
	d.text(left+58, d.y-12, brandSize, brand, false, .42, .42, .44)
	d.text(left+58, d.y-34, 19, title, true, .89, .02, .07)
	d.text(left+58, d.y-51, 10, sub, false, .27, .27, .27)
	d.rect(left, d.y-65, right-left, 2, true, .89, .02, .07)
	d.y -= 76
}
func (d *doc) section(s string) {
	d.need(42)
	d.y -= 8
	d.rect(left, d.y-21, right-left, 21, true, .89, .02, .07)
	d.text(left+7, d.y-15, 11.5, s, true, 1, 1, 1)
	d.y -= 21
}
func width(s string, size float64) float64 {
	w := 0.
	for _, r := range s {
		switch {
		case strings.ContainsRune("ilI.,:;!|' ", r):
			w += .26
		case strings.ContainsRune("MW@%", r):
			w += .88
		case r >= 'A' && r <= 'Z':
			w += .68
		default:
			w += .54
		}
	}
	return w * size
}
func wrap(s string, maxW, size float64) []string {
	if strings.TrimSpace(s) == "" {
		return []string{"–"}
	}
	out := []string{}
	for _, p := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(p) {
			for width(word, size) > maxW {
				r := []rune(word)
				i := 1
				for i < len(r) && width(string(r[:i+1]), size) <= maxW {
					i++
				}
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, string(r[:i]))
				word = string(r[i:])
			}
			v := strings.TrimSpace(line + " " + word)
			if line != "" && width(v, size) > maxW {
				out = append(out, line)
				line = word
			} else {
				line = v
			}
		}
		out = append(out, line)
	}
	return out
}
func (d *doc) row(cols ...string) { d.rowWidths(nil, cols...) }
func (d *doc) rowWidths(custom []float64, cols ...string) {
	n := len(cols)
	if n == 0 {
		return
	}
	ws := make([]float64, n)
	for i := range ws {
		ws[i] = (right - left) / float64(n)
	}
	if n == 2 {
		ws[0] = 170
		ws[1] = right - left - ws[0]
	}
	if len(custom) == n {
		copy(ws, custom)
	}
	lines := make([][]string, n)
	count := 1
	for i, s := range cols {
		lines[i] = wrap(s, ws[i]-14, 10)
		count = max(count, len(lines[i]))
	}
	for start := 0; start < count; {
		d.need(21)
		capacity := max(1, int((d.y-bottom-7)/12))
		end := min(count, start+capacity)
		h := float64(end-start)*12 + 7
		x := left
		for i, w := range ws {
			if (i == 0 && n > 1) || (n == 4 && i == 2) {
				d.rect(x, d.y-h, w, h, true, .96, .96, .97)
			}
			d.rect(x, d.y-h, w, h, false, .80, .80, .83)
			for j := start; j < end && j < len(lines[i]); j++ {
				d.text(x+7, d.y-12-float64(j-start)*12, 10, lines[i][j], (i == 0 && n > 1) || (n == 4 && i == 2), .11, .11, .12)
			}
			x += w
		}
		d.y -= h
		start = end
	}
}
func duration(a, b string) string {
	x, e := time.Parse("15:04", a)
	y, f := time.Parse("15:04", b)
	if e != nil || f != nil {
		return ""
	}
	m := int(y.Sub(x).Minutes())
	if m < 0 {
		m += 1440
	}
	return fmt.Sprintf("%d:%02d h", m/60, m%60)
}
func yes(s string) string {
	if s == "ja" {
		return "Ja"
	}
	if s == "nein" {
		return "Nein"
	}
	return ""
}
func timeVal(s string) string {
	if s != "" {
		return s + " Uhr"
	}
	return ""
}
func check(v bool, s string) string {
	if v {
		return "[X] " + s
	}
	return "[ ] " + s
}
func (d *doc) signatures(data model.Data) {
	d.need(120)
	w := (right - left) / 3
	entries := []struct{ k, l, name string }{{"kontrolle", "Kontrolle durchgeführt", data.String("kontrolleName")}, {"wachhabender", "Wachhabender", data.String("wachhabender")}, {"betreiber", "Betreiber / Veranstalter", data.String("betreiberName")}}
	for i, e := range entries {
		x := left + float64(i)*w
		d.rect(x, d.y-100, w, 100, false, .8, .8, .83)
		d.text(x+5, d.y-13, 9, e.l, true, .1, .1, .1)
		if i == 0 {
			d.text(x+5, d.y-26, 9, data.String("kontrolleVon")+" bis "+data.String("kontrolleBis"), false, .1, .1, .1)
		}
		if s := data.Map("unterschriften").Signature(e.k); s != nil && s.Width > 0 && s.Height > 0 {
			scale := min((w-10)/float64(s.Width), 53/float64(s.Height))
			d.cmd("0.06 0.13 0.29 RG 1.5 w 1 J 1 j")
			re := regexp.MustCompile(`([ML])\s*(-?[0-9.]+)\s+(-?[0-9.]+)`)
			for _, path := range s.Paths {
				started := false
				for _, m := range re.FindAllStringSubmatch(path, -1) {
					px, _ := strconv.ParseFloat(m[2], 64)
					py, _ := strconv.ParseFloat(m[3], 64)
					if m[1] == "M" || !started {
						d.cmd("%.2f %.2f m", x+5+px*scale, d.y-30-py*scale)
						started = true
					} else {
						d.cmd("%.2f %.2f l", x+5+px*scale, d.y-30-py*scale)
					}
				}
				if started {
					d.cmd("S")
				}
			}
		}
		d.text(x+5, d.y-92, 8, e.name, false, .3, .3, .3)
	}
	d.y -= 100
}
func Write(path string, r *model.Report, logo []byte, feuerwehrName string, photoPath func(string) string) error {
	return writePDF(path, r, logo, feuerwehrName, photoPath, nil)
}

func WriteEncrypted(path string, r *model.Report, logo []byte, feuerwehrName string, photoPath func(string) string, cert *x509.Certificate) error {
	crypt, err := newPublicKeyEncryption(cert, rand.Reader)
	if err != nil {
		return err
	}
	return writePDF(path, r, logo, feuerwehrName, photoPath, crypt)
}

func writePDF(path string, r *model.Report, logo []byte, feuerwehrName string, photoPath func(string) string, crypt *publicKeyEncryption) error {
	feuerwehrName = strings.TrimSpace(feuerwehrName)
	if feuerwehrName == "" {
		feuerwehrName = "Feuerwehr"
	}
	d := &doc{images: map[string]int{}, refs: map[string]int{}, brand: strings.ToUpper(feuerwehrName), crypt: crypt}
	d.obj([]byte("<< /Type /Catalog /Pages 2 0 R >>"))
	d.obj(nil)
	d.obj([]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"))
	d.obj([]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>"))
	d.footer = "Feuerwehr Berichte · " + model.Date(r.Data.String("datum"))
	if t, e := time.Parse(time.RFC3339Nano, r.UpdatedAt); e == nil {
		d.footer += " · Stand " + t.Local().Format("02.01.2006 15:04")
	}
	d.page()
	v := r.Data
	fields := func(data model.Data, p ...string) {
		for i := 0; i < len(p); i += 2 {
			d.row(p[i+1], data.String(p[i]))
		}
	}
	dates := func(k, l string) { d.row(l, model.Date(v.String(k))) }
	times := func(p ...string) {
		for i := 0; i < len(p); i += 2 {
			d.row(p[i+1], timeVal(v.String(p[i])))
		}
	}
	list := func(k string) string { return strings.Join(model.Clean(v.List(k)), "\n") }
	switch r.Type {
	case "einsatz":
		d.header("Einsatzbericht", model.Date(v.String("datum"))+" · "+v.String("beginn")+" – "+v.String("ende")+" · "+duration(v.String("beginn"), v.String("ende")), logo)
		d.section("Allgemeine Einsatzdaten")
		a := []string{}
		for _, o := range model.EINSATZARTEN {
			a = append(a, check(v.String("einsatzart") == o.Key, o.Label))
		}
		d.row("Einsatzart", strings.Join(a, "  "))
		if v.String("einsatzart") == "thl_freiw" {
			d.row("Haftungsschein", yes(v.String("haftungsschein")))
		}
		dates("datum", "Datum")
		d.row("Einsatzbeginn / Einsatzende", timeVal(v.String("beginn"))+" – "+timeVal(v.String("ende"))+" "+duration(v.String("beginn"), v.String("ende")))
		d.row("Sondersignal", yes(v.String("sondersignal")))
		fields(v, "einsatzleiter", "Einsatzleiter")
		d.section("Berichtstext")
		fields(v, "ort", "Ort", "lage", "Lage", "massnahmen", "Maßnahmen", "schluss", "Schlussbemerkungen")
		d.section("Eingesetzte Fahrzeuge")
		d.row(strings.Join(v.List("fahrzeuge"), ", "))
		if v.String("fahrzeugeSonstiges") != "" {
			fields(v, "fahrzeugeSonstiges", "Sonstiges")
		}
		d.section("Geräte, Material – Anzahl und ca. Einsatzzeit")
		used := false
		for _, o := range model.GERAETE {
			u := v.Map("geraete").Map(o.Key)
			if u.String("anzahl") != "" || u.String("zeit") != "" {
				if !used {
					d.row("Gerät", "Anzahl", "Einsatzzeit")
					used = true
				}
				d.row(o.Label, u.String("anzahl"), u.String("zeit"))
			}
		}
		if !used {
			d.row("Keine Geräte erfasst")
		}
		d.section("Wasserentnahme (Anzahl)")
		for _, o := range model.WASSERENTNAHME {
			d.row(o.Label, v.Map("wasser").String(o.Key))
		}
		d.section("Personenrettung")
		for _, o := range model.PERSONENRETTUNG {
			d.row(o.Label, v.Map("rettung").String(o.Key))
		}
		d.section("Adressen / Verursacher oder Kennzeichen / Geburtstag")
		a = model.Clean(v.List("beteiligte"))
		if len(a) == 0 {
			a = []string{""}
		}
		for i, s := range a {
			d.row(fmt.Sprintf("Beteiligter %d", i+1), s)
		}
		fields(v, "sonstigeBeteiligte", "Sonstige Beteiligte")
		if v.String("einsatzart") == "brand" || v.String("brandobjekt")+v.String("ausbreitung")+v.String("brandgut") != "" {
			d.section("Brandumfang")
			fields(v, "brandobjekt", "Brandobjekt", "ausbreitung", "Ausbreitung", "brandgut", "Brandgut")
		}
		a = append(v.List("anwesend"), model.Clean(v.List("anwesendZusatz"))...)
		d.section(fmt.Sprintf("Einsatzanwesenheitsliste (%d Personen)", len(a)))
		if len(a) == 0 {
			d.row("Keine Personen erfasst")
		} else {
			d.row(strings.Join(a, "\n"))
		}
		extra := [][]string{}
		if list("andereFeuerwehren") != "" {
			extra = append(extra, []string{"Andere Feuerwehren", list("andereFeuerwehren")})
		}
		for _, o := range model.STELLEN {
			if s := v.Map("stellen").String(o.Key); s != "" {
				extra = append(extra, []string{o.Label, s})
			}
		}
		if s := v.String("sonstigeStellen"); s != "" {
			extra = append(extra, []string{"sons. anwesende Stellen", s})
		}
		if len(extra) > 0 {
			d.section("Andere Feuerwehren & sonstige Stellen")
			for _, x := range extra {
				d.row(x...)
			}
		}
		d.section("Interner Vermerk")
		in := v.Map("intern")
		fields(in, "einsatznummer", "Einsatznummer", "zenBericht", "zEN Bericht", "mpFeuer", "MP-Feuer", "nachbearbeiter", "Nachbearbeiter")
		d.row("Datum Bericht", model.Date(in.String("datumBericht")))
	case "sicherheitswache":
		d.header("Bericht der Sicherheitswache", v.String("veranstaltung")+" · "+model.Date(v.String("datum")), logo)
		d.rowWidths([]float64{160, 150, 90, 127}, "Ort", v.String("ort"), "Datum", model.Date(v.String("datum")))
		fields(v, "veranstaltungsort", "Veranstaltungsort (Theater, Gebäude)", "veranstaltung", "Veranstaltung")
		d.rowWidths([]float64{160, 100, 167, 100}, "Beginn der Veranstaltung", timeVal(v.String("beginnVeranstaltung")), "Ende der Veranstaltung", timeVal(v.String("endeVeranstaltung")))
		d.rowWidths([]float64{160, 100, 167, 100}, "Dienstantritt der Sicherheitswache", timeVal(v.String("dienstantritt")), "Dienstende der Sicherheitswache", timeVal(v.String("dienstende")))
		fields(v, "wachhabender", "Wachhabender")
		d.section("Posten")
		d.rowWidths([]float64{56, 235, 236}, "Posten", "Name", "Ersatz- bzw. Fehlvermerk")
		for i, p := range v.Rows("posten") {
			n := p.String("name")
			if p.Bool("zusatz") {
				n += " (Z)"
			}
			d.rowWidths([]float64{56, 235, 236}, strconv.Itoa(i+1), n, p.String("vermerk"))
		}
		d.row("Anmerkung: Freiwilliger Zusatzmann mit Z kennzeichnen. Bei Nichterscheinen eines Postens sofort die Feuerwache/den Kommandanten verständigen.")
		d.section("Bei der Veranstaltung wurden eingesetzt")
		for _, o := range model.SW_EINGESETZT {
			u := v.Map("eingesetzt").Map(o.Key)
			s := ""
			if u.Bool("aktiv") {
				s = u.String("details")
			}
			d.row(check(u.Bool("aktiv"), o.Label), s)
		}
		d.row("Der Schutzvorhang wurde um", "geprüft: "+timeVal(v.String("schutzvorhangGeprueft"))+" · herabgelassen: "+timeVal(v.String("schutzvorhangHerabgelassen")))
		d.section("Besondere Vorkommnisse")
		a := []string{}
		for _, o := range model.SW_VORKOMMNISSE {
			a = append(a, check(v.Map("vorkommnisse").Bool(o.Key), o.Label))
		}
		d.row(strings.Join(a, "  "))
		d.row(v.String("vorkommnisseText"))
		fields(v, "weitereHinweise", "Weitere Hinweise")
		d.need(151)
		d.section("Kontrolle & Unterschriften")
		d.signatures(v)
		d.page()
		d.header("Checkliste Sicherheitswache", v.String("veranstaltung")+" · "+model.Date(v.String("datum")), logo)
		for _, g := range model.SW_CHECKLISTE {
			d.section(g.Title)
			for _, o := range g.Items {
				d.row(check(v.Map("checkliste").Bool(o.Key), o.Label))
			}
		}
	case "uebung":
		d.footer = model.UEBUNG_FOOTER + " · " + model.UEBUNG_VERSION
		d.header("Übungsdokumentation", v.String("thema")+" · "+model.Date(v.String("datum")), logo)
		fields(v, "thema", "Thema")
		dates("datum", "Datum")
		times("beginn", "Uhrzeit Beginn")
		d.row("Uhrzeit Ende", timeVal(v.String("ende"))+" "+duration(v.String("beginn"), v.String("ende")))
		d.row("Übungsleiter", list("leiter"))
		d.section("Beschreibung der Übung")
		d.row(v.String("beschreibung"))
		d.section("Vermittelte Themen")
		d.row(list("themen"))
		d.section("UVV-Themen und Sicherheitshinweise")
		d.row(list("uvv"))
	}
	if len(r.Photos) > 0 {
		d.page()
		d.section(fmt.Sprintf("Fotos (%d)", len(r.Photos)))
		for _, p := range r.Photos {
			n, w, h, e := d.reportPhoto(p, photoPath)
			if e != nil {
				return e
			}
			scale := min(250/w, 245/h)
			w *= scale
			h *= scale
			d.need(h + 30)
			d.drawImage(n, left, d.y-h, w, h)
			d.y -= h + 5
			d.row(p.Caption)
		}
	}
	d.finishPage()
	if d.err != nil {
		return d.err
	}
	var kids strings.Builder
	for _, id := range d.pages {
		fmt.Fprintf(&kids, "%d 0 R ", id)
	}
	d.objs[1] = []byte(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(d.pages), kids.String()))
	encryptID := 0
	var fileID []byte
	if d.crypt != nil {
		dict := fmt.Sprintf("<< /Filter /Adobe.PubSec /SubFilter /adbe.pkcs7.s5 /V 4 /P -1 /CF << /DefaultCryptFilter << /Type /CryptFilter /CFM /AESV2 /AuthEvent /DocOpen /Length 128 /Recipients [<%s>] /EncryptMetadata true >> >> /StmF /DefaultCryptFilter /StrF /DefaultCryptFilter >>", hex.EncodeToString(d.crypt.recipientCMS))
		encryptID = d.obj([]byte(dict))
		fileID, d.err = randomBytes(d.crypt.rand, 16)
		if d.err != nil {
			return d.err
		}
	}
	var b bytes.Buffer
	if d.crypt != nil {
		b.WriteString("%PDF-1.6\n%\xe2\xe3\xcf\xd3\n")
	} else {
		b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	}
	offsets := []int{0}
	for i, o := range d.objs {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(o)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, o := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	if encryptID != 0 {
		id := hex.EncodeToString(fileID)
		fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Encrypt %d 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), encryptID, id, id, xref)
	} else {
		fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	}
	return os.WriteFile(path, b.Bytes(), 0600)
}
