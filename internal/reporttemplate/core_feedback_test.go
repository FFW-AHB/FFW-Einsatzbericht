package reporttemplate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFeedbackCoreUpgradePreservesOriginalDefinitions(t *testing.T) {
	originals := []*Template{coreEinsatz(), coreSicherheitswache(), coreUebung()}
	const einsatzDigest = "sha256:e331fb99e3b5355596615a14388b5238b0c2fb6f946cfa15431e612fb1f10d37"
	const swDigest = "sha256:58d605d581d137998aff554135aab434b126588ab0713ece0468bae1cc5d5457"
	const uebungDigest = "sha256:c495213b69a88126dd1124296e9c01598a6c2df0bfbd25a8dcfb76562362235d"
	for i, digest := range []string{einsatzDigest, swDigest, uebungDigest} {
		if originals[i].Digest != digest {
			t.Fatalf("original definition changed: %s = %s", originals[i].ID, originals[i].Digest)
		}
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "templates"), 0700); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(state{Templates: originals})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "index.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, root, t.TempDir()} {
		m, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, old := range originals {
			newCore := m.Core(old.LegacyType)
			if newCore.Version != "1.1.0" || !newCore.Active {
				t.Errorf("%s current version = %s active=%t; previous identity %s", old.ID, newCore.Version, newCore.Active, old.Digest)
			}
			if historical := m.Resolve(old.Ref()); historical == nil || historical.Active || historical.Digest != coreDefinitionDigest(historical) {
				t.Errorf("%s original definition missing, mutated or active", old.ID)
			}
			if legacy := m.LegacyCore(old.LegacyType); legacy == nil || legacy.Ref() != old.Ref() {
				t.Errorf("%s unversioned report fallback is not the original definition", old.ID)
			}
			if err := m.SetActive(old.Ref(), true); err == nil {
				t.Errorf("%s historical definition could be made available for creation", old.ID)
			}
		}
	}
}

func TestFeedbackCorePeriodOrdering(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, startDate, endDate, startTime, endTime, message string }{
		{"einsatz", "datum", "endeDatum", "beginn", "ende", "Das Einsatzende darf nicht vor dem Einsatzbeginn liegen."},
		{"uebung", "datum", "endeDatum", "beginn", "ende", "Das Übungsende darf nicht vor dem Übungsbeginn liegen."},
		{"sicherheitswache", "datum", "endeDatum", "dienstantritt", "dienstende", "Das Dienstende darf nicht vor dem Dienstantritt liegen."},
		{"sicherheitswache", "beginnVeranstaltungDatum", "endeVeranstaltungDatum", "beginnVeranstaltung", "endeVeranstaltung", "Das Veranstaltungsende darf nicht vor dem Veranstaltungsbeginn liegen."},
	} {
		t.Run(tc.kind+"/"+tc.endTime, func(t *testing.T) {
			tpl := m.Core(tc.kind)
			for _, path := range []string{tc.startDate, tc.endDate} {
				if f := fieldByPath(tpl, path); f == nil || f.Type != "date" {
					t.Errorf("missing calendar field %s", path)
				}
			}
			data := DefaultsWithContext(tpl, nil)
			for _, row := range []struct {
				endDate, endTime string
				invalid          bool
			}{
				{"2026-12-30", "01:15", false},
				{"2026-12-29", "23:45", false},
				{"2026-12-29", "22:00", true},
				{"2026-12-28", "23:59", true},
				{"2026-12-28", "", true},
				{"2026-12-29", "", false},
				{"", "01:15", false},
				{"2026-02-31", "01:15", false},
			} {
				data[tc.startDate], data[tc.startTime] = "2026-12-29", "23:45"
				data[tc.endDate], data[tc.endTime] = row.endDate, row.endTime
				if got := slices.Contains(Validate(tpl, data), tc.message); got != row.invalid {
					t.Errorf("end %s %s: cross-field error = %t, want %t", row.endDate, row.endTime, got, row.invalid)
				}
			}
		})
	}
}

func TestFeedbackCoreDefaultsAndWaterHelp(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := map[string]any{"ersteller": "Erika Beispiel"}
	einsatz := m.Core("einsatz")
	if got := Get(DefaultsWithContext(einsatz, settings), "intern.nachbearbeiter"); got != "" {
		t.Errorf("Nachbearbeiter default = %q", got)
	}
	if fieldByPath(einsatz, "sonstigeBeteiligte") != nil || strings.Contains(einsatz.FormHTML, "sonstigeBeteiligte") {
		t.Error("new Einsatz still contains Sonstige Beteiligte")
	}
	if !strings.Contains(einsatz.FormHTML, `<h3>Wasserentnahme</h3><p class="help">Angaben in Litern</p>`) {
		t.Error("water unit help is not immediately below the heading")
	}
	watch := m.Core("sicherheitswache")
	watchData := DefaultsWithContext(watch, settings)
	posts := Get(watchData, "posten").([]any)
	if len(posts) != 1 {
		t.Errorf("new watch default has %d posts", len(posts))
	}
	if Get(watchData, "datum") == "" {
		t.Error("new watch lost its primary start date default")
	}
	for _, key := range []string{"endeDatum", "beginnVeranstaltungDatum", "endeVeranstaltungDatum"} {
		if Get(watchData, key) != "" {
			t.Errorf("new watch invented an unentered date for %s", key)
		}
	}
	mapped := ApplyMapping(watch, watchData)
	for _, key := range []string{"pdf.beginnVeranstaltung", "pdf.endeVeranstaltung", "pdf.dienstantritt", "pdf.dienstende"} {
		if Get(mapped, key) != "" {
			t.Errorf("new watch PDF invented a value for %s", key)
		}
	}
}

func TestFeedbackCorePDFMappingsUseExplicitDates(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"einsatz", "uebung", "sicherheitswache"} {
		tpl := m.Core(name)
		data := map[string]any{"datum": "2026-12-29", "endeDatum": "2026-12-31", "beginn": "23:45", "ende": "00:15", "beginnVeranstaltungDatum": "2027-01-02", "endeVeranstaltungDatum": "2027-01-03"}
		pdfData := ApplyMapping(tpl, data)
		if got := Get(pdfData, "pdf.datumsbereich"); got != "29.12.2026 - 31.12.2026" {
			t.Errorf("%s PDF range = %q", name, got)
		}
		if name != "sicherheitswache" {
			if got := Get(pdfData, "pdf.dauer"); got != "24:30 h" {
				t.Errorf("%s multiday PDF duration = %q", name, got)
			}
		}
		data["endeDatum"] = data["datum"]
		pdfData = ApplyMapping(tpl, data)
		if got := Get(pdfData, "pdf.datumsbereich"); got != "29.12.2026" {
			t.Errorf("%s same-day PDF range = %q", name, got)
		}
		if name != "sicherheitswache" {
			if got := Get(pdfData, "pdf.dauer"); got != "" {
				t.Errorf("%s invalid PDF duration = %q", name, got)
			}
		}
	}
}
