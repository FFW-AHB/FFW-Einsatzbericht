package reporttemplate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"ffw-einsatzbericht/internal/model"
	"fmt"
	"html"
	"strings"
)

type coreOption struct{ key, label string }

type coreGroup struct {
	id, title, layout string
	fields            []Field
	visible           *Condition
}

type corePage struct {
	id, title string
	groups    []coreGroup
}

func coreField(path, typ, label string, required bool) Field {
	var def any = ""
	switch typ {
	case "checkbox":
		def = false
	case "list", "multi", "attendance", "repeater", "photo":
		def = []any{}
	case "signature":
		def = nil
	}
	return Field{Path: path, Type: typ, Label: label, Default: def, Required: required, Severity: "error", Timing: "change"}
}

func coreOptions(values []coreOption) []Option {
	out := make([]Option, len(values))
	for i, value := range values {
		out[i] = Option{Value: value.key, Label: value.label}
	}
	return out
}

func coreTemplate(id, name, description string, order int, pages []corePage, pdf PDFSpec) *Template {
	t := &Template{ID: "de.ffw.core." + id, Version: "1.0.0", Name: name, Description: description, Core: true, Active: true, Order: order, LegacyType: id, PDF: pdf, FormCSS: `.template-page{display:grid;gap:1rem}.template-group{display:grid;gap:.8rem}.template-grid{grid-template-columns:repeat(auto-fit,minmax(15rem,1fr))}.template-wide{grid-column:1/-1}`}
	var markup strings.Builder
	for _, page := range pages {
		t.Schema.Pages = append(t.Schema.Pages, Page{ID: page.id, Title: page.title})
		fmt.Fprintf(&markup, `<div class="template-page" data-page="%s"><h2>%s</h2>`, page.id, html.EscapeString(page.title))
		for _, group := range page.groups {
			layout := group.layout
			if layout == "" {
				layout = "stack"
			}
			last := len(t.Schema.Pages) - 1
			t.Schema.Pages[last].Groups = append(t.Schema.Pages[last].Groups, Group{ID: group.id, Title: group.title, Layout: layout, VisibleWhen: group.visible})
			fmt.Fprintf(&markup, `<section class="template-group template-%s" data-group="%s"><h3>%s</h3>`, layout, group.id, html.EscapeString(group.title))
			for _, field := range group.fields {
				field.Page, field.Group = page.id, group.id
				t.Schema.Fields = append(t.Schema.Fields, field)
				fmt.Fprintf(&markup, `<div class="template-slot" data-bind="%s"></div>`, field.Path)
			}
			markup.WriteString(`</section>`)
		}
		markup.WriteString(`</div>`)
	}
	t.FormHTML = markup.String()
	t.Digest = coreDefinitionDigest(t)
	return t
}

func coreDefinitionDigest(t *Template) string {
	definition := *t
	definition.Digest = ""
	definition.Active = false
	definition.Order = 0
	payload, _ := json.Marshal(definition)
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func legacyCoreDefinitionDigest(t *Template) string {
	payload, _ := json.Marshal(struct {
		Schema     Schema
		HTML, CSS  string
		Validation Validation
		PDF        PDFSpec
	}{t.Schema, t.FormHTML, t.FormCSS, t.Validation, t.PDF})
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func validLegacyCoreDefinition(t *Template, builtins []*Template) bool {
	if t.Digest != legacyCoreDefinitionDigest(t) || len(t.Mapping.Computed) != 0 || len(t.Translations) != 0 || len(t.Assets) != 0 || t.PDF.LogoAsset != "" {
		return false
	}
	for _, current := range builtins {
		if t.ID == current.ID && t.Version == current.Version && t.Name == current.Name && t.Description == current.Description && t.Core && t.LegacyType == current.LegacyType {
			return true
		}
	}
	return false
}

func fieldsToItems(fields []Field) []PDFItem {
	out := make([]PDFItem, 0, len(fields))
	for _, field := range fields {
		if field.Type != "photo" && field.Type != "signature" && field.Type != "repeater" {
			item := PDFItem{Label: field.Label, Path: field.Path, When: field.VisibleWhen}
			switch field.Type {
			case "date":
				item.Format = "date"
			case "time":
				item.Format = "time"
			case "list", "attendance":
				item.Format = "list"
			case "multi":
				item.Format = "commaList"
			case "checkbox":
				item.Format = "checked"
			}
			out = append(out, item)
		}
	}
	return out
}

func coreTemplates() []*Template {
	current := []*Template{feedbackCore(coreEinsatz()), feedbackCore(coreSicherheitswache()), feedbackCore(coreUebung())}
	historical := []*Template{coreEinsatz(), coreSicherheitswache(), coreUebung()}
	for i, old := range historical {
		old.Active = false
		old.Order = len(current) + i
	}
	return append(current, historical...)
}

func coreEinsatz() *Template {
	einsatzarten := coreOptions([]coreOption{{"brand", "Brand"}, {"fehlalarm", "Fehlalarm"}, {"thl", "THL"}, {"thl_freiw", "THL Freiw."}})
	yesno := coreOptions([]coreOption{{"ja", "Ja"}, {"nein", "Nein"}})
	general := []Field{
		func() Field {
			f := coreField("einsatzart", "select", "Einsatzart", true)
			f.Options = einsatzarten
			return f
		}(),
		func() Field {
			f := coreField("haftungsschein", "select", "Haftungsschein?", false)
			f.Options = yesno
			f.VisibleWhen = &Condition{Path: "einsatzart", Op: "eq", Value: "thl_freiw"}
			return f
		}(),
		func() Field { f := coreField("datum", "date", "Datum", true); f.DefaultSource = "today"; return f }(),
		coreField("beginn", "time", "Einsatzbeginn", true), coreField("ende", "time", "Einsatzende", true),
		func() Field {
			f := coreField("sondersignal", "select", "Sondersignal", false)
			f.Options = yesno
			return f
		}(),
		coreField("einsatzleiter", "text", "Einsatzleiter", true),
	}
	text := []Field{coreField("ort", "textarea", "Ort", true), coreField("lage", "textarea", "Lage", false), coreField("massnahmen", "textarea", "Maßnahmen", false), coreField("schluss", "textarea", "Schlussbemerkungen", false)}
	text[0].Helpers, text[0].Action = []string{"locationPrompt"}, "insertLocation"
	text[1].Helpers, text[2].Helpers, text[3].Helpers = []string{"lagePrompt"}, []string{"measuresPrompt"}, []string{"closingPrompt"}
	vehicles := []Field{func() Field {
		f := coreField("fahrzeuge", "multi", "Eingesetzte Fahrzeuge", false)
		f.Source = "settings.fahrzeuge"
		return f
	}(), coreField("fahrzeugeSonstiges", "text", "Sonstiges", false)}
	geraeteOptions := []coreOption{{"atemschutz", "Atemschutzgeräte"}, {"kleinloesch", "Kleinlöschgeräte"}, {"leitern", "tragbare Leitern"}, {"ueberdruck", "Überdrucklüfter"}, {"rauchvorhang", "Rauchschutzvorhang"}, {"schlaeuche", "ca. Schläuche"}, {"pumpen", "Pumpen TP"}, {"wassersauger", "Wassersauger"}, {"waermebild", "Wärmebildkamera"}, {"rettungsgeraete", "Rettungsgeräte"}, {"rettungszylinder", "Rettungszylinder"}, {"exox", "Ex- / OX Meter"}, {"beleuchtung", "Beleuchtung (Stativ)"}, {"motorsaege", "Motorsäge"}, {"stromerzeuger", "Stromerzeuger"}, {"wannen", "Wannen"}, {"oelex", "Öl ex"}, {"it", "IT (Laptop, Tablet)"}}
	geraete := []Field{}
	for _, item := range geraeteOptions {
		geraete = append(geraete, coreField("geraete."+item.key+".anzahl", "stepper", item.label+" – Anzahl", false), coreField("geraete."+item.key+".zeit", "text", item.label+" – Einsatzzeit", false))
	}
	wasser := []Field{}
	for _, item := range []coreOption{{"fahrzeug", "Fahrzeuglöschbehälter"}, {"hydrant", "Hydrant"}, {"behaelter", "Löschwasserbehälter"}, {"gewaesser", "offenes Gewässer"}, {"sonstige", "sons. Löschwasserentnahme"}} {
		wasser = append(wasser, coreField("wasser."+item.key, "stepper", item.label, false))
	}
	rettung := []Field{}
	for _, item := range []coreOption{{"gerettet", "Bei Einsatz gerettete Personen"}, {"verstorben", "Bei Einsatz verstorbene Personen"}, {"mannstaerke", "Mannstärke Personenrettung"}} {
		rettung = append(rettung, coreField("rettung."+item.key, "stepper", item.label, false))
	}
	rettung = append(rettung, coreField("rettung.einsatzzeit", "text", "Einsatzzeit Personenrettung", false))
	beteiligte := []Field{func() Field {
		f := coreField("beteiligte", "list", "Beteiligte", false)
		f.Default = []any{""}
		return f
	}(), coreField("sonstigeBeteiligte", "textarea", "Sonstige Beteiligte", false), coreField("brandobjekt", "text", "Brandobjekt", false), coreField("ausbreitung", "text", "Ausbreitung", false), coreField("brandgut", "text", "Brandgut", false)}
	beteiligte[0].AddLabel = "Beteiligten hinzufügen"
	attendance := []Field{func() Field {
		f := coreField("anwesend", "attendance", "Einsatzanwesenheitsliste", true)
		f.Source = "settings.persons"
		return f
	}(), coreField("anwesendZusatz", "list", "Weitere anwesende Personen", false), coreField("andereFeuerwehren", "list", "Andere Feuerwehren", false)}
	attendance[0].Helpers = []string{"attendance"}
	attendance[1].AddLabel, attendance[2].AddLabel = "Person hinzufügen", "Feuerwehr hinzufügen"
	for _, item := range []coreOption{{"polizei", "Polizei"}, {"rettungsdienst", "Rettungsdienst"}, {"notarzt", "Notarzt"}, {"hvo", "HVO"}, {"hubschrauber", "Hubschrauber"}, {"kbr", "KBR"}, {"kbi", "KBI"}, {"kbm", "KBM"}} {
		attendance = append(attendance, coreField("stellen."+item.key, "text", item.label, false))
	}
	attendance = append(attendance, coreField("sonstigeStellen", "textarea", "sons. anwesende Stellen", false))
	internal := []Field{coreField("intern.einsatznummer", "text", "Einsatznummer", false), coreField("intern.zenBericht", "text", "zEN Bericht", false), coreField("intern.mpFeuer", "text", "MP-Feuer", false), func() Field {
		f := coreField("intern.nachbearbeiter", "text", "Nachbearbeiter", false)
		f.DefaultSource = "settings.ersteller"
		return f
	}(), func() Field {
		f := coreField("intern.datumBericht", "date", "Datum Bericht", false)
		f.DefaultSource = "today"
		return f
	}()}
	photos := []Field{coreField("photos", "photo", "Fotos", false)}
	pages := []corePage{{"basis", "Einsatzdaten", []coreGroup{{"einsatzdaten", "Einsatzart & Einsatzdaten", "grid", general, nil}, {"bericht", "Berichtstext", "stack", text, nil}, {"fahrzeuge", "Eingesetzte Fahrzeuge", "stack", vehicles, nil}}}, {"mittel", "Mittel & Personen", []coreGroup{{"geraete", "Geräte, Material", "grid", geraete, nil}, {"wasser", "Wasserentnahme", "grid", wasser, nil}, {"rettung", "Personenrettung", "grid", rettung, nil}, {"beteiligte", "Beteiligte & Brandumfang", "stack", beteiligte, nil}}}, {"abschluss", "Anwesenheit & Abschluss", []coreGroup{{"anwesenheit", "Einsatzanwesenheitsliste", "stack", attendance, nil}, {"intern", "Interner Vermerk", "grid", internal, nil}, {"fotos", "Fotos", "stack", photos, nil}}}}
	generalPDF := []PDFItem{{Label: "Einsatzart", Path: "einsatzart", Format: "options"}, {Label: "Haftungsschein", Path: "haftungsschein", Format: "yes", When: general[1].VisibleWhen}, {Label: "Datum", Path: "datum", Format: "date"}, {Label: "Einsatzbeginn / Einsatzende", Paths: []string{"beginn", "ende"}, Format: "period"}, {Label: "Sondersignal", Path: "sondersignal", Format: "yes"}, {Label: "Einsatzleiter", Path: "einsatzleiter"}}
	vehiclePDF := []PDFItem{{Path: "fahrzeuge", Format: "commaList"}, {Label: "Sonstiges", Path: "fahrzeugeSonstiges", When: &Condition{Path: "fahrzeugeSonstiges", Op: "truthy"}}}
	equipmentPDF := make([]PDFItem, 0, len(geraeteOptions))
	for _, item := range geraeteOptions {
		equipmentPDF = append(equipmentPDF, PDFItem{Label: item.label, Paths: []string{"geraete." + item.key + ".anzahl", "geraete." + item.key + ".zeit"}})
	}
	brandWhen := []Condition{{Path: "einsatzart", Op: "eq", Value: "brand"}, {Path: "brandobjekt", Op: "truthy"}, {Path: "ausbreitung", Op: "truthy"}, {Path: "brandgut", Op: "truthy"}}
	otherAttendancePDF := fieldsToItems(attendance[2:])
	blocks := []PDFBlock{{Type: "section", Title: "Allgemeine Einsatzdaten"}, {Type: "rows", Items: generalPDF}, {Type: "section", Title: "Berichtstext"}, {Type: "rows", Items: fieldsToItems(text)}, {Type: "section", Title: "Eingesetzte Fahrzeuge"}, {Type: "rows", Items: vehiclePDF}, {Type: "section", Title: "Geräte, Material – Anzahl und ca. Einsatzzeit"}, {Type: "itemTable", Header: []string{"Gerät", "Anzahl", "Einsatzzeit"}, Items: equipmentPDF, EmptyText: "Keine Geräte erfasst"}, {Type: "section", Title: "Wasserentnahme (Anzahl)"}, {Type: "rows", Items: fieldsToItems(wasser)}, {Type: "section", Title: "Personenrettung"}, {Type: "rows", Items: fieldsToItems(rettung)}, {Type: "section", Title: "Adressen / Verursacher oder Kennzeichen / Geburtstag"}, {Type: "numberedList", Path: "beteiligte", Label: "Beteiligter", EmptyText: ""}, {Type: "rows", Items: fieldsToItems(beteiligte[1:2])}, {Type: "section", Title: "Brandumfang", WhenAny: brandWhen}, {Type: "rows", Items: fieldsToItems(beteiligte[2:]), WhenAny: brandWhen}, {Type: "listSummary", Title: "Einsatzanwesenheitsliste ({count} Personen)", Items: []PDFItem{{Path: "anwesend"}, {Path: "anwesendZusatz"}}, EmptyText: "Keine Personen erfasst"}, {Type: "section", Title: "Andere Feuerwehren & sonstige Stellen", Items: otherAttendancePDF, OmitEmpty: true}, {Type: "rows", Items: otherAttendancePDF, OmitEmpty: true}, {Type: "section", Title: "Interner Vermerk"}, {Type: "rows", Items: fieldsToItems(internal)}, {Type: "photos", Path: "photos"}}
	return coreTemplate("einsatz", "Einsatzbericht", "Einsatzdaten, Bericht, Material, Anwesenheit", 0, pages, PDFSpec{Title: "Einsatzbericht", Subtitle: []PDFItem{{Paths: []string{"datum", "beginn", "ende"}, Format: "dateRangeDuration", PreserveEmpty: true}}, Footer: "Feuerwehr Einsatzbericht", FooterDatePath: "datum", FooterStand: true, Blocks: blocks})
}

func coreSicherheitswache() *Template {
	base := []Field{func() Field {
		f := coreField("ort", "text", "Ort", false)
		f.DefaultSource = "settings.standardOrt"
		return f
	}(), func() Field { f := coreField("datum", "date", "Datum", true); f.DefaultSource = "today"; return f }(), coreField("veranstaltungsort", "text", "Veranstaltungsort (Theater, Gebäude)", false), coreField("veranstaltung", "text", "Veranstaltung", true), coreField("beginnVeranstaltung", "time", "Beginn Veranstaltung", false), coreField("endeVeranstaltung", "time", "Ende Veranstaltung", false), coreField("dienstantritt", "time", "Dienstantritt Wache", false), coreField("dienstende", "time", "Dienstende Wache", false), func() Field {
		f := coreField("wachhabender", "text", "Wachhabender", true)
		f.DefaultSource = "settings.ersteller"
		return f
	}()}
	posten := coreField("posten", "repeater", "Posten", false)
	posten.RowFields = []RowField{{Path: "name", Type: "text", Label: "Name", Required: true}, {Path: "vermerk", Type: "text", Label: "Ersatz- bzw. Fehlvermerk"}, {Path: "zusatz", Type: "checkbox", Label: "Freiwilliger Zusatzmann (Z)"}}
	minimumRows := 1
	posten.MinRows = &minimumRows
	posten.AddLabel, posten.Helpers = "Posten hinzufügen", []string{"postenWarning"}
	posten.Default = []any{
		map[string]any{"name": "", "vermerk": "", "zusatz": false},
		map[string]any{"name": "", "vermerk": "", "zusatz": false},
		map[string]any{"name": "", "vermerk": "", "zusatz": false},
		map[string]any{"name": "", "vermerk": "", "zusatz": false},
		map[string]any{"name": "", "vermerk": "", "zusatz": false},
	}
	used := []Field{}
	for _, item := range []coreOption{{"feuer", "offenes Feuer"}, {"schuesse", "Gewehr-/Pistolenschüsse"}, {"rauchwaren", "Rauchwaren"}} {
		used = append(used, coreField("eingesetzt."+item.key+".aktiv", "checkbox", item.label, false), coreField("eingesetzt."+item.key+".details", "text", item.label+" – Menge, Zeitpunkt", false))
	}
	used[0].Helpers = []string{"usedItemsPrompt"}
	used = append(used, coreField("schutzvorhangGeprueft", "time", "Schutzvorhang geprüft", false), coreField("schutzvorhangHerabgelassen", "time", "Schutzvorhang herabgelassen", false))
	occ := []Field{}
	for _, item := range []coreOption{{"bestuhlung", "Bestuhlung"}, {"rettungswege", "Rettungs- und Fluchtwege"}, {"abschlusstueren", "Abschlusstüren/Tore"}, {"ausgangstuere", "Ausgangstüre"}, {"feuermelde", "Feuermeldeanlage"}, {"loescheinrichtungen", "Feuerlöscheinrichtungen"}, {"rwa", "RWA"}, {"flaechen", "Flächen für Feuerwehr"}, {"sonstiges", "Sonstiges"}} {
		occ = append(occ, coreField("vorkommnisse."+item.key, "checkbox", item.label, false))
	}
	occ = append(occ, coreField("vorkommnisseText", "textarea", "Beschreibung", false), coreField("weitereHinweise", "textarea", "Weitere Hinweise", false))
	check := []Field{}
	for groupIndex, group := range model.SW_CHECKLISTE {
		for itemIndex, item := range group.Items {
			field := coreField("checkliste."+item.Key, "checkbox", item.Label, false)
			if itemIndex == 0 {
				field.Heading = group.Title
			}
			if groupIndex == 0 && itemIndex == 0 {
				field.Helpers = []string{"checklistProgress"}
			}
			if groupIndex == len(model.SW_CHECKLISTE)-1 && itemIndex == len(group.Items)-1 {
				field.Helpers = append(field.Helpers, "incidentInstructions")
			}
			check = append(check, field)
		}
	}
	sigs := []Field{coreField("kontrolleVon", "time", "Kontrolle von", false), coreField("kontrolleBis", "time", "Kontrolle bis", false), coreField("kontrolleName", "text", "Name Kontrolle", false), coreField("unterschriften.kontrolle", "signature", "Unterschrift Kontrolle", false), coreField("unterschriften.wachhabender", "signature", "Unterschrift Wachhabender", true), coreField("betreiberName", "text", "Name Betreiber/Veranstalter", false), coreField("unterschriften.betreiber", "signature", "Unterschrift Betreiber/Veranstalter", true)}
	photos := []Field{coreField("photos", "photo", "Fotos", false)}
	pages := []corePage{{"ablauf", "Ablauf", []coreGroup{{"sw_checkliste", "Checkliste Ablauf", "stack", check, nil}, {"sw_eingesetzt", "Eingesetzt & Schutzvorhang", "grid", used, nil}}}, {"veranstaltung", "Veranstaltung", []coreGroup{{"sw_basis", "Veranstaltung & Zeiten", "grid", base, nil}, {"sw_posten", "Posten", "stack", []Field{posten}, nil}}}, {"abschluss_sw", "Abschluss", []coreGroup{{"sw_vorkommnisse", "Besondere Vorkommnisse", "stack", occ, nil}, {"sw_signaturen", "Kontrolle & Unterschriften", "grid", sigs, nil}, {"sw_fotos", "Fotos", "stack", photos, nil}}}}
	usedPDF := []PDFItem{}
	for _, item := range []coreOption{{"feuer", "offenes Feuer"}, {"schuesse", "Gewehr-/Pistolenschüsse"}, {"rauchwaren", "Rauchwaren"}} {
		usedPDF = append(usedPDF, PDFItem{Label: item.label, Paths: []string{"eingesetzt." + item.key + ".aktiv", "eingesetzt." + item.key + ".details"}, Format: "checkedDetail"})
	}
	usedPDF = append(usedPDF, PDFItem{Label: "Der Schutzvorhang wurde um", Paths: []string{"schutzvorhangGeprueft", "schutzvorhangHerabgelassen"}, Format: "curtain"})
	occurrencePDF := []PDFItem{}
	for _, item := range []coreOption{{"bestuhlung", "Bestuhlung"}, {"rettungswege", "Rettungs- und Fluchtwege"}, {"abschlusstueren", "Abschlusstüren/Tore"}, {"ausgangstuere", "Ausgangstüre"}, {"feuermelde", "Feuermeldeanlage"}, {"loescheinrichtungen", "Feuerlöscheinrichtungen"}, {"rwa", "RWA"}, {"flaechen", "Flächen für Feuerwehr"}, {"sonstiges", "Sonstiges"}} {
		occurrencePDF = append(occurrencePDF, PDFItem{Label: item.label, Path: "vorkommnisse." + item.key})
	}
	blocks := []PDFBlock{
		{Type: "rows", Columns: 2, Widths: []float64{160, 150, 90, 127}, Items: []PDFItem{{Label: "Ort", Path: "ort"}, {Label: "Datum", Path: "datum", Format: "date"}}},
		{Type: "rows", Items: []PDFItem{{Label: "Veranstaltungsort (Theater, Gebäude)", Path: "veranstaltungsort"}, {Label: "Veranstaltung", Path: "veranstaltung"}}},
		{Type: "rows", Columns: 2, Widths: []float64{160, 100, 167, 100}, Items: []PDFItem{{Label: "Beginn der Veranstaltung", Path: "beginnVeranstaltung", Format: "time"}, {Label: "Ende der Veranstaltung", Path: "endeVeranstaltung", Format: "time"}}},
		{Type: "rows", Columns: 2, Widths: []float64{160, 100, 167, 100}, Items: []PDFItem{{Label: "Dienstantritt der Sicherheitswache", Path: "dienstantritt", Format: "time"}, {Label: "Dienstende der Sicherheitswache", Path: "dienstende", Format: "time"}}},
		{Type: "rows", Items: []PDFItem{{Label: "Wachhabender", Path: "wachhabender"}}},
		{Type: "section", Title: "Posten"},
		{Type: "repeater", Path: "posten", Header: []string{"Posten", "Name", "Ersatz- bzw. Fehlvermerk"}, Widths: []float64{56, 235, 236}, Fields: []PDFItem{{Label: "Name", Path: "name"}, {Label: "Vermerk", Path: "vermerk"}}, Numbered: true, FlagPath: "zusatz", FlagSuffix: " (Z)"},
		{Type: "paragraph", Label: "Anmerkung: Freiwilliger Zusatzmann mit Z kennzeichnen. Bei Nichterscheinen eines Postens sofort die Feuerwache/den Kommandanten verständigen."},
		{Type: "section", Title: "Bei der Veranstaltung wurden eingesetzt"},
		{Type: "rows", Items: usedPDF},
		{Type: "section", Title: "Besondere Vorkommnisse"},
		{Type: "checkboxSummary", Items: occurrencePDF},
		{Type: "rows", Items: []PDFItem{{Path: "vorkommnisseText"}, {Label: "Weitere Hinweise", Path: "weitereHinweise"}}},
		{Type: "section", Title: "Kontrolle & Unterschriften"},
		{Type: "rows", Items: fieldsToItems(sigs), OmitEmpty: true},
		{Type: "signatures", Items: []PDFItem{{Label: "Kontrolle durchgeführt", Path: "unterschriften.kontrolle", NamePath: "kontrolleName", MetaPaths: []string{"kontrolleVon", "kontrolleBis"}}, {Label: "Wachhabender", Path: "unterschriften.wachhabender", NamePath: "wachhabender"}, {Label: "Betreiber / Veranstalter", Path: "unterschriften.betreiber", NamePath: "betreiberName"}}},
		{Type: "pageBreak", Title: "Checkliste Sicherheitswache", Items: []PDFItem{{Path: "veranstaltung", PreserveEmpty: true}, {Path: "datum", Format: "date", PreserveEmpty: true}}},
	}
	for _, group := range model.SW_CHECKLISTE {
		items := make([]PDFItem, 0, len(group.Items))
		for _, item := range group.Items {
			items = append(items, PDFItem{Label: item.Label, Path: item.Key})
		}
		blocks = append(blocks, PDFBlock{Type: "section", Title: group.Title}, PDFBlock{Type: "checklist", Path: "checkliste", Items: items, Columns: 1})
	}
	blocks = append(blocks,
		PDFBlock{Type: "photos", Path: "photos"},
	)
	return coreTemplate("sicherheitswache", "Sicherheitswache", "Checkliste und Bericht mit Unterschriften", 1, pages, PDFSpec{Title: "Bericht der Sicherheitswache", Subtitle: []PDFItem{{Path: "veranstaltung", PreserveEmpty: true}, {Path: "datum", Format: "date", PreserveEmpty: true}}, Footer: "Feuerwehr Einsatzbericht", FooterDatePath: "datum", FooterStand: true, Blocks: blocks})
}

func coreUebung() *Template {
	fields := []Field{coreField("thema", "text", "Thema", true), func() Field { f := coreField("datum", "date", "Datum", true); f.DefaultSource = "today"; return f }(), coreField("beginn", "time", "Uhrzeit Beginn", false), coreField("ende", "time", "Uhrzeit Ende", false), func() Field {
		f := coreField("leiter", "list", "Übungsleiter", true)
		f.DefaultSource = "settings.ersteller"
		return f
	}(), coreField("beschreibung", "textarea", "Beschreibung der Übung", false), func() Field {
		f := coreField("themen", "list", "Vermittelte Themen", false)
		f.Default = []any{""}
		return f
	}(), func() Field {
		f := coreField("uvv", "list", "UVV-Themen und Sicherheitshinweise", false)
		f.Default = []any{""}
		return f
	}(), coreField("photos", "photo", "Fotos", false)}
	fields[4].AddLabel, fields[6].AddLabel, fields[7].AddLabel = "Übungsleiter hinzufügen", "Thema hinzufügen", "Hinweis hinzufügen"
	pages := []corePage{{"uebung_basis", "Übungsdaten", []coreGroup{{"uebung_thema", "Thema & Zeit", "grid", fields[:4], nil}, {"uebung_leitung", "Übungsleiter", "stack", fields[4:5], nil}}}, {"uebung_inhalt", "Inhalt", []coreGroup{{"uebung_beschreibung", "Beschreibung der Übung", "stack", fields[5:6], nil}, {"uebung_themen", "Vermittelte Themen", "stack", fields[6:7], nil}, {"uebung_uvv", "UVV-Themen und Sicherheitshinweise", "stack", fields[7:8], nil}, {"uebung_fotos", "Fotos", "stack", fields[8:], nil}}}}
	uebungHeader := []PDFItem{{Label: "Thema", Path: "thema"}, {Label: "Datum", Path: "datum", Format: "date"}, {Label: "Uhrzeit Beginn", Path: "beginn", Format: "time"}, {Label: "Uhrzeit Ende", Paths: []string{"beginn", "ende"}, Format: "endDuration"}, {Label: "Übungsleiter", Path: "leiter", Format: "list"}}
	blocks := []PDFBlock{{Type: "rows", Items: uebungHeader}, {Type: "section", Title: "Beschreibung der Übung"}, {Type: "paragraph", Path: "beschreibung"}, {Type: "section", Title: "Vermittelte Themen"}, {Type: "paragraph", Path: "themen"}, {Type: "section", Title: "UVV-Themen und Sicherheitshinweise"}, {Type: "paragraph", Path: "uvv"}, {Type: "photos", Path: "photos"}}
	return coreTemplate("uebung", "Übungsdokumentation", "Thema, Übungsleiter, Inhalte, UVV", 2, pages, PDFSpec{Title: "Übungsdokumentation", Subtitle: []PDFItem{{Path: "thema", PreserveEmpty: true}, {Path: "datum", Format: "date", PreserveEmpty: true}}, Footer: "Übungsdokumentation · V1_01122026", Blocks: blocks})
}

// DefaultsWithContext resolves declarative defaults without coupling templates to the app settings model.
func DefaultsWithContext(t *Template, context map[string]any) map[string]any {
	out := Defaults(t)
	today := model.Today()
	for _, f := range t.Schema.Fields {
		var value any
		switch f.DefaultSource {
		case "today":
			value = today
		case "settings.ersteller":
			value = context["ersteller"]
			if f.Type == "list" {
				if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
					value = []string{s}
				} else {
					value = []string{""}
				}
			}
		case "settings.standardOrt":
			value = context["standardOrt"]
		default:
			continue
		}
		setPath(out, f.Path, cloneJSON(value))
	}
	return out
}
