package pdf

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"testing"
	"unicode/utf16"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

func TestSignedReportMetadata(t *testing.T) {
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer := signingTestIdentity(t, key)
	imported := &reporttemplate.Template{
		ID: "test.report", Name: "Prüfprotokoll 🎯",
		Schema: reporttemplate.Schema{Fields: []reporttemplate.Field{
			{Path: "case.summary", Type: "text"},
			{Path: "case.day", Type: "date"},
			{Path: "case.site", Type: "textarea", Action: "insertLocation"},
		}},
		PDF: reporttemplate.PDFSpec{Title: "Druckkopf", SubtitlePath: "case.summary", FooterDatePath: "case.day"},
	}
	structured := *imported
	structured.PDF.FooterDatePath = ""
	structured.PDF.Subtitle = []reporttemplate.PDFItem{
		{Value: "Fester Text"}, {Path: "case.summary", Prefix: "Betreff: "}, {Path: "case.day", Format: "date"},
	}
	ambiguous := structured
	ambiguous.Schema.Fields = append(append([]reporttemplate.Field(nil), structured.Schema.Fields...),
		reporttemplate.Field{Path: "other.summary", Type: "text"},
		reporttemplate.Field{Path: "other.day", Type: "date"},
		reporttemplate.Field{Path: "other.site", Type: "text", Action: "insertLocation"},
	)
	ambiguous.PDF.Subtitle = append(append([]reporttemplate.PDFItem(nil), structured.PDF.Subtitle...),
		reporttemplate.PDFItem{Path: "other.summary"},
		reporttemplate.PDFItem{Path: "other.day", Format: "date"},
	)
	importedData := model.Data{"case": map[string]any{"summary": "Prüfung (Nord) 🚒", "day": "2026-08-03", "site": "Halle (Ost)"}}
	for _, tc := range []struct {
		name             string
		tpl              *reporttemplate.Template
		data             model.Data
		reason, location string
	}{
		{"incident", manager.Core("einsatz"), model.Data{"einsatzart": "fehlalarm", "datum": "2026-03-07", "ort": "  Straße 3\nKöln  "}, "Einsatzbericht · Fehlalarm · 07.03.2026", "Straße 3\nKöln"},
		{"incident missing subtype and date", manager.Core("einsatz"), model.Data{"einsatzart": "unbekannt", "datum": "", "ort": "München"}, "Einsatzbericht", "München"},
		{"watch specific venue", manager.Core("sicherheitswache"), model.Data{"veranstaltung": " Frühlingsfest 🎭 ", "veranstaltungsort": " Bühne Süd ", "ort": "Köln", "datum": "2026-04-04"}, "Sicherheitswache · 04.04.2026 · Frühlingsfest 🎭", "Bühne Süd"},
		{"watch only town", manager.Core("sicherheitswache"), model.Data{"ort": "Köln", "veranstaltungsort": " ", "veranstaltung": " "}, "Sicherheitswache", "Köln"},
		{"exercise", manager.Core("uebung"), model.Data{"datum": "2026-05-04", "thema": "Löschübung", "ort": "Nicht im Übungsformular"}, "Übungsdokumentation · 04.05.2026 · Löschübung", ""},
		{"exercise no fabricated metadata", manager.Core("uebung"), model.Data{"datum": "", "thema": "  "}, "Übungsdokumentation", ""},
		{"import uses explicit nested bindings", imported, importedData, "Prüfprotokoll 🎯 · 03.08.2026 · Prüfung (Nord) 🚒", "Halle (Ost)"},
		{"import uses direct structured subtitle bindings", &structured, importedData, "Prüfprotokoll 🎯 · 03.08.2026 · Prüfung (Nord) 🚒", "Halle (Ost)"},
		{"import omits ambiguous bindings", &ambiguous, importedData, "Prüfprotokoll 🎯", ""},
		{"import does not borrow incidental keys", imported, model.Data{"thema": "Falsch", "datum": "2026-08-03", "ort": "Falsch"}, "Prüfprotokoll 🎯", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Use a stale type deliberately; the resolved template gives the type.
			r := &model.Report{Type: "old", CreatedAt: "2026-02-01T10:00:00Z", UpdatedAt: "2026-02-02T10:00:00Z", Data: tc.data}
			raw, err := RenderTemplateSecured(r, tc.tpl, nil, "", nil, nil, signer)
			if err != nil {
				t.Fatal(err)
			}
			assertClearSignatureText(t, raw, "Reason", tc.reason)
			assertClearSignatureText(t, raw, "Location", tc.location)
			assertClearSignatureText(t, raw, "ContactInfo", "")
			assertClearSignatureText(t, raw, "Name", signer.Certificate.Subject.CommonName)
		})
	}
}

func assertClearSignatureText(t *testing.T, raw []byte, key, want string) {
	t.Helper()
	sig := regexp.MustCompile(`(?m)^<< /Type /Sig [^\n]*`).Find(raw)
	if sig == nil {
		t.Fatal("PDF signature dictionary missing")
	}
	entry := regexp.MustCompile(` /` + key + ` ([^ ]+)`).FindSubmatch(sig)
	if want == "" {
		if entry != nil {
			t.Fatalf("/%s should be absent, got %s", key, entry[1])
		}
		return
	}
	if entry == nil {
		t.Fatalf("/%s missing, want %q", key, want)
	}
	hexValue := entry[1]
	if !bytes.HasPrefix(hexValue, []byte("<")) || !bytes.HasSuffix(hexValue, []byte(">")) {
		t.Fatalf("/%s is not a hex string: %s", key, hexValue)
	}
	value, err := hex.DecodeString(string(hexValue[1 : len(hexValue)-1]))
	if err != nil || len(value)%2 != 0 || !bytes.HasPrefix(value, []byte{0xfe, 0xff}) {
		t.Fatalf("/%s is not a UTF-16BE PDF text string: %s", key, hexValue)
	}
	units := make([]uint16, 0, len(value)/2-1)
	for i := 2; i < len(value); i += 2 {
		units = append(units, uint16(value[i])<<8|uint16(value[i+1]))
	}
	if got := string(utf16.Decode(units)); got != want {
		t.Fatalf("/%s = %q, want %q", key, got, want)
	}
}
