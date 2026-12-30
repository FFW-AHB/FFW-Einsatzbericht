package reporttemplate_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/pdf"
	"ffw-einsatzbericht/internal/reporttemplate"
)

func TestFeedbackCorePDFShowsBothDates(t *testing.T) {
	m, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"einsatz", "sicherheitswache", "uebung"} {
		t.Run(kind, func(t *testing.T) {
			tpl := m.Core(kind)
			data := reporttemplate.DefaultsWithContext(tpl, nil)
			data["datum"] = "2026-12-29"
			data["endeDatum"] = "2026-12-30"
			data["beginn"] = "23:45"
			data["beginnVeranstaltungDatum"], data["endeVeranstaltungDatum"] = "2027-01-02", "2027-01-03"
			data["beginnVeranstaltung"], data["endeVeranstaltung"] = "22:35", "01:30"
			data["dienstantritt"] = "23:45"
			data["sonstigeBeteiligte"] = "UNERWUENSCHTER_LEGACY_EINTRAG"
			ref := model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}
			path := filepath.Join(t.TempDir(), "bericht.pdf")
			for _, example := range []struct{ endDate, endTime, rangeText, duration string }{
				{"2026-12-30", "01:15", "29.12.2026 - 30.12.2026", "1:30 h"},
				{"2026-12-29", "23:55", "29.12.2026", "0:10 h"},
			} {
				data["endeDatum"], data["ende"], data["dienstende"] = example.endDate, example.endTime, example.endTime
				r := model.NewTemplate(ref, model.Data(data))
				if err := pdf.WriteTemplate(path, r, tpl, nil, "Feuerwehr", func(string) string { return "" }); err != nil {
					t.Fatal(err)
				}
				content, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if example.endDate == data["datum"] && bytes.Contains(content, []byte("29.12.2026 - 29.12.2026")) {
					t.Error("same-day report repeated the date")
				}
				wanted := []string{example.rangeText}
				if kind == "sicherheitswache" {
					wanted = append(wanted, "02.01.2027 22:35 Uhr", "03.01.2027 01:30 Uhr", "29.12.2026 23:45 Uhr", model.Date(example.endDate)+" "+example.endTime+" Uhr")
				} else {
					wanted = append(wanted, example.duration)
				}
				if kind == "einsatz" {
					wanted = append(wanted, `Wasserentnahme \(Liter\)`)
					if bytes.Contains(content, []byte("UNERWUENSCHTER_LEGACY_EINTRAG")) {
						t.Error("new PDF emitted historical Sonstige Beteiligte field")
					}
				}
				for _, text := range wanted {
					if !bytes.Contains(content, []byte(text)) {
						t.Errorf("PDF missing %q", text)
					}
				}
			}
		})
	}
}
