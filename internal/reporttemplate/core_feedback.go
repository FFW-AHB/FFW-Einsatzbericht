package reporttemplate

import (
	"slices"
	"strings"
)

const currentCoreVersion = "1.1.0"

const (
	pdfDateRange = "pdf.datumsbereich"
	pdfDuration  = "pdf.dauer"
)

// Derive the new release from freshly built 1.0.0 definitions. Their original
// builders still provide the exact renderers for reports pinned to 1.0.0.
func feedbackCore(t *Template) *Template {
	t.Version = currentCoreVersion
	t.FormCSS += `.template-period{grid-column:1/-1;display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,13rem),1fr));gap:.8rem}`
	t.Mapping.Computed = map[string]Computed{
		pdfDateRange: {Op: "dateRange", Paths: []string{"datum", "endeDatum"}},
	}
	dateHeader := PDFItem{Label: "Datum", Path: pdfDateRange}
	dateSubtitle := PDFItem{Path: pdfDateRange, PreserveEmpty: true}
	if t.LegacyType != "sicherheitswache" {
		t.Mapping.Computed[pdfDuration] = Computed{Op: "dateTimeDuration", Paths: []string{"datum", "beginn", "endeDatum", "ende"}}
	}

	switch t.LegacyType {
	case "einsatz":
		addCorePeriod(t, "datum", "beginn", "endeDatum", "ende", "Einsatzbeginn", "Einsatzende", "Das Einsatzende darf nicht vor dem Einsatzbeginn liegen.", true)
		removeCoreField(t, "sonstigeBeteiligte")
		for i := range t.Schema.Fields {
			if t.Schema.Fields[i].Path == "intern.nachbearbeiter" {
				t.Schema.Fields[i].DefaultSource = ""
			}
		}
		t.FormHTML = strings.Replace(t.FormHTML, `<h3>Wasserentnahme</h3>`, `<h3>Wasserentnahme</h3><p class="help">Angaben in Litern</p>`, 1)
		t.FormCSS += `.template-group>.help{grid-column:1/-1;margin:0}`
		for i := range t.PDF.Blocks {
			block := &t.PDF.Blocks[i]
			if block.Title == "Wasserentnahme (Anzahl)" {
				block.Title = "Wasserentnahme (Liter)"
			}
			for j, item := range block.Items {
				if item.Label == "Datum" && item.Path == "datum" {
					block.Items[j] = dateHeader
				}
				if item.Format == "period" && slices.Equal(item.Paths, []string{"beginn", "ende"}) {
					block.Items = slices.Replace(block.Items, j, j+1,
						PDFItem{Label: "Einsatzbeginn", Path: "beginn", Format: "time"},
						PDFItem{Label: "Einsatzende", Path: "ende", Format: "time"},
						PDFItem{Label: "Dauer", Path: pdfDuration})
					break
				}
			}
		}
		t.PDF.Blocks = slices.DeleteFunc(t.PDF.Blocks, func(block PDFBlock) bool {
			return len(block.Items) == 1 && block.Items[0].Path == "sonstigeBeteiligte"
		})
		t.PDF.Subtitle = []PDFItem{dateSubtitle, {Paths: []string{"beginn", "ende"}, Separator: " – "}, {Path: pdfDuration}}
	case "uebung":
		addCorePeriod(t, "datum", "beginn", "endeDatum", "ende", "Übungsbeginn", "Übungsende", "Das Übungsende darf nicht vor dem Übungsbeginn liegen.", true)
		t.PDF.Blocks[0].Items = []PDFItem{
			{Label: "Thema", Path: "thema"}, dateHeader,
			{Label: "Uhrzeit Beginn", Path: "beginn", Format: "time"}, {Label: "Uhrzeit Ende", Path: "ende", Format: "time"},
			{Label: "Dauer", Path: pdfDuration}, {Label: "Übungsleiter", Path: "leiter", Format: "list"},
		}
		t.PDF.Subtitle[1] = dateSubtitle
	case "sicherheitswache":
		addCorePeriod(t, "beginnVeranstaltungDatum", "beginnVeranstaltung", "endeVeranstaltungDatum", "endeVeranstaltung", "Veranstaltungsbeginn", "Veranstaltungsende", "Das Veranstaltungsende darf nicht vor dem Veranstaltungsbeginn liegen.", false)
		addCorePeriod(t, "datum", "dienstantritt", "endeDatum", "dienstende", "Dienstantritt", "Dienstende", "Das Dienstende darf nicht vor dem Dienstantritt liegen.", true)
		for i := range t.Schema.Fields {
			field := &t.Schema.Fields[i]
			if field.Path == "posten" {
				field.Default = field.Default.([]any)[:1]
			}
		}
		t.PDF.Blocks[0].Items[1] = dateHeader
		for i, spec := range []struct{ date, clock string }{
			{"beginnVeranstaltungDatum", "beginnVeranstaltung"}, {"endeVeranstaltungDatum", "endeVeranstaltung"},
			{"datum", "dienstantritt"}, {"endeDatum", "dienstende"},
		} {
			key := "pdf." + spec.clock
			t.Mapping.Computed[key] = Computed{Op: "dateTime", Paths: []string{spec.date, spec.clock}}
			block := &t.PDF.Blocks[2+i/2]
			block.Widths = []float64{151, 113, 150, 113}
			item := &block.Items[i%2]
			item.Path, item.Format = key, ""
		}
		for i := range t.PDF.Blocks {
			if t.PDF.Blocks[i].Type == "pageBreak" && t.PDF.Blocks[i].Title == "Checkliste Sicherheitswache" {
				t.PDF.Blocks[i].Items[1] = dateSubtitle
			}
		}
		t.PDF.Subtitle[1] = dateSubtitle
	}
	t.Digest = coreDefinitionDigest(t)
	return t
}

func coreSlot(path string) string {
	return `<div class="template-slot" data-bind="` + path + `"></div>`
}

func removeCoreField(t *Template, path string) {
	t.Schema.Fields = slices.DeleteFunc(t.Schema.Fields, func(field Field) bool { return field.Path == path })
	t.FormHTML = strings.Replace(t.FormHTML, coreSlot(path), "", 1)
}

func addCorePeriod(t *Template, startDate, startTime, endDate, endTime, startLabel, endLabel, message string, primary bool) {
	addCoreCalendar(t, startDate, startTime, startLabel, primary)
	addCoreCalendar(t, endDate, endTime, endLabel, primary)
	t.Validation.Rules = append(t.Validation.Rules, Rule{
		Kind: "dateTimeOrder", Left: endTime, LeftDate: endDate, Op: ">=", Right: startTime, RightDate: startDate,
		Message: message, Severity: "error", Timing: "change",
	})
}

func addCoreCalendar(t *Template, path, timePath, label string, required bool) {
	removeCoreField(t, path)
	date := coreField(path, "date", label+" – Datum", required)
	if path == "datum" {
		date.DefaultSource = "today"
	}
	if !required {
		date.RequiredWhen = &Condition{Path: timePath, Op: "truthy"}
	}
	for i, field := range t.Schema.Fields {
		if field.Path == timePath {
			date.Page, date.Group = field.Page, field.Group
			t.Schema.Fields[i].Label = label + " – Uhrzeit"
			t.Schema.Fields = slices.Insert(t.Schema.Fields, i, date)
			t.FormHTML = strings.Replace(t.FormHTML, coreSlot(timePath), `<div class="template-period">`+coreSlot(path)+coreSlot(timePath)+`</div>`, 1)
			return
		}
	}
}
