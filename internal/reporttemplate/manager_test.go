package reporttemplate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func bundle(t *testing.T, specs ...map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	entries := []ManifestTemplate{}
	for i, files := range specs {
		base := fmt.Sprintf("templates/t%d/", i)
		digest := digestFiles(files)
		entries = append(entries, ManifestTemplate{ID: files["id"], Version: files["version"], Name: files["name"], Description: "Neutraler Test", Path: strings.TrimSuffix(base, "/"), Digest: "sha256:" + digest})
		for name, data := range files {
			if name == "id" || name == "version" || name == "name" {
				continue
			}
			w, err := zw.Create(base + name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
	}
	manifest, _ := json.Marshal(Manifest{FormatVersion: 1, Templates: entries})
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write(manifest)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func digestFiles(files map[string]string) string {
	h := sha256.New()
	names := make([]string, 0, len(files))
	for name := range files {
		if name != "id" && name != "version" && name != "name" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		data := files[name]
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(data))
		h.Write([]byte(data))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func validTemplate(id, version, name string) map[string]string {
	return map[string]string{
		"id": id, "version": version, "name": name,
		"schema.json":     `{"pages":[{"id":"main","title":"Allgemein","groups":[{"id":"base","title":"Basis","layout":"grid"}]}],"fields":[{"path":"subject","type":"text","label":"Betreff","page":"main","group":"base","default":"","required":true,"pattern":"^[A-Za-z0-9 äöüÄÖÜß\\-]{2,40}$"},{"path":"count","type":"number","label":"Anzahl","page":"main","group":"base","default":0,"min":0,"max":10,"step":1}]}`,
		"form.html":       `<div class="template-page" data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="count"></div></section></div>`,
		"form.css":        `.template-page{display:grid;gap:1rem}[data-group="base"]{display:flex;flex-wrap:wrap}`,
		"validation.json": `{"rules":[{"kind":"compare","left":"count","op":">=","rightValue":0,"message":"Anzahl ist ungültig","severity":"error","timing":"change"}]}`,
		"pdf.json":        `{"title":"Neutraler Bericht","subtitlePath":"subject","footer":"Neutraler Test","blocks":[{"type":"section","title":"Basis"},{"type":"rows","columns":2,"items":[{"label":"Betreff","path":"subject"},{"label":"Anzahl","path":"count"}]},{"type":"paragraph","path":"summary"}]}`,
		"mapping.json":    `{"computed":{"summary":{"op":"concat","paths":["subject","count"],"separator":" – "}}}`,
	}
}

func fieldByPath(template *Template, path string) *Field {
	for index := range template.Schema.Fields {
		if template.Schema.Fields[index].Path == path {
			return &template.Schema.Fields[index]
		}
	}
	return nil
}

func TestCoreTemplatesAreActiveImmutableAndOrdered(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got := m.List()
	if len(got) != 6 {
		t.Fatalf("got %d templates", len(got))
	}
	for i, key := range []string{"einsatz", "sicherheitswache", "uebung"} {
		if got[i].ID != "de.ffw.core."+key || got[i].Version != currentCoreVersion || !got[i].Core || !got[i].Active || got[i].Order != i {
			t.Fatalf("unexpected core template %d: %#v", i, got[i])
		}
		if err = m.Delete(got[i].Ref()); err == nil {
			t.Fatal("core deletion must fail")
		}
		if err := validateTemplate(&got[i]); err != nil {
			t.Fatalf("core template %s is not a real declarative template: %v", key, err)
		}
		if len(got[i].Schema.Pages) == 0 || len(got[i].Schema.Fields) == 0 || got[i].FormHTML == "" || len(got[i].PDF.Blocks) == 0 {
			t.Fatalf("core template %s is only metadata: %#v", key, got[i])
		}
	}
	want := map[string][]string{
		"einsatz":          {"einsatzart", "datum", "beginn", "ende", "ort", "geraete.atemschutz.anzahl", "wasser.hydrant", "rettung.gerettet", "anwesend", "intern.nachbearbeiter", "photos"},
		"sicherheitswache": {"veranstaltung", "posten", "checkliste.vor1", "eingesetzt.feuer.aktiv", "vorkommnisse.rwa", "unterschriften.wachhabender", "photos"},
		"uebung":           {"thema", "datum", "beginn", "ende", "leiter", "beschreibung", "themen", "uvv", "photos"},
	}
	for _, tpl := range got {
		paths := map[string]bool{}
		for _, field := range tpl.Schema.Fields {
			paths[field.Path] = true
		}
		for _, path := range want[tpl.LegacyType] {
			if !paths[path] {
				t.Errorf("core %s misses field %s", tpl.LegacyType, path)
			}
		}
	}
}

func TestCorePDFDeclarationsPreserveLegacyRowStructure(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	einsatz := m.LegacyCore("einsatz")
	for _, block := range einsatz.PDF.Blocks {
		if block.Type == "rows" && block.Columns > 1 {
			t.Errorf("Einsatz rows must render one logical item per row: %#v", block)
		}
	}

	sw := m.LegacyCore("sicherheitswache")
	if len(sw.PDF.Blocks) < 6 || sw.PDF.Blocks[0].Type != "rows" || sw.PDF.Blocks[0].Columns != 2 || len(sw.PDF.Blocks[0].Items) != 2 || sw.PDF.Blocks[0].Items[0].Path != "ort" || sw.PDF.Blocks[0].Items[1].Path != "datum" {
		t.Fatalf("Sicherheitswache must begin with the legacy Ort/Datum row: %#v", sw.PDF.Blocks)
	}
	postenField := fieldByPath(sw, "posten")
	if postenField == nil || postenField.MinRows == nil || *postenField.MinRows != 1 || len(postenField.Default.([]any)) != 5 || !postenField.RowFields[0].Required {
		t.Fatalf("Sicherheitswache Posten contract mismatch: %#v", postenField)
	}
	if sw.PDF.Blocks[1].Type != "rows" || len(sw.PDF.Blocks[1].Items) != 2 || sw.PDF.Blocks[1].Columns > 1 {
		t.Fatalf("Sicherheitswache full-width venue rows missing: %#v", sw.PDF.Blocks[1])
	}
	checkedDetails := 0
	blankOccurrenceRows := false
	for _, block := range sw.PDF.Blocks {
		for _, item := range block.Items {
			if item.Format == "checkedDetail" {
				checkedDetails++
			}
			if item.Path == "vorkommnisseText" && !block.OmitEmpty {
				blankOccurrenceRows = true
			}
		}
		if block.Type == "checklist" && block.Path == "checkliste" && block.Columns > 1 {
			t.Errorf("legacy checklist must be one column: %#v", block)
		}
	}
	if checkedDetails != 3 {
		t.Fatalf("got %d checked-detail rows, want 3", checkedDetails)
	}
	if !blankOccurrenceRows {
		t.Fatal("blank occurrence description and weitere Hinweise rows must remain visible")
	}
	if sw.Schema.Pages[0].ID != "ablauf" {
		t.Fatalf("Sicherheitswache GUI must start with checklist page: %#v", sw.Schema.Pages)
	}

	uebung := m.LegacyCore("uebung")
	if len(uebung.PDF.Blocks) == 0 || uebung.PDF.Blocks[0].Type != "rows" || uebung.PDF.Blocks[0].Columns > 1 || len(uebung.PDF.Blocks[0].Items) != 5 || uebung.PDF.Blocks[0].Items[3].Format != "endDuration" {
		t.Fatalf("Übung header rows do not match legacy: %#v", uebung.PDF.Blocks)
	}
}

func TestTemplateValidationAcceptsCheckedDetailAndEndDurationFormats(t *testing.T) {
	spec := validTemplate("org.example.formats", "1.0.0", "Formate")
	spec["pdf.json"] = `{"title":"Formate","blocks":[{"type":"rows","items":[{"label":"Auswahl","paths":["subject","count"],"format":"checkedDetail"},{"label":"Ende","paths":["subject","count"],"format":"endDuration"}]}]}`
	delete(spec, "mapping.json")
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Import(bundle(t, spec)); err != nil {
		t.Fatalf("new declarative formats rejected: %v", err)
	}
}

func TestOpenRetainsExactHistoricalCoreOnDigestAndVersionUpgrade(t *testing.T) {
	for _, change := range []struct {
		name, version string
		changeCSS     bool
	}{
		{"same version new digest", currentCoreVersion, true},
		{"bumped version", "0.9.0", false},
	} {
		t.Run(change.name, func(t *testing.T) {
			root := t.TempDir()
			old := *feedbackCore(coreEinsatz())
			old.Version, old.Active, old.Order = change.version, true, 0
			if change.changeCSS {
				old.FormCSS += `.historical{order:1}`
			}
			old.Digest = coreDefinitionDigest(&old)
			body, err := json.Marshal(state{Templates: []*Template{&old}})
			if err != nil {
				t.Fatal(err)
			}
			if err = os.MkdirAll(filepath.Join(root, "templates"), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root, "templates", "index.json"), body, 0600); err != nil {
				t.Fatal(err)
			}
			m, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Resolve(old.Ref()); got == nil || got.Active {
				t.Fatalf("historical core not retained inactive: %#v", got)
			}
			current := feedbackCore(coreEinsatz())
			if got := m.Resolve(current.Ref()); got == nil || !got.Active {
				t.Fatalf("current core missing or inactive: %#v", got)
			}
			if got := m.Core("einsatz"); got == nil || got.Ref() != current.Ref() {
				t.Fatalf("creation resolved historical core: %#v", got)
			}
		})
	}
}

func TestOpenMigratesLegacyCoreDigestAsInactiveHistory(t *testing.T) {
	root := t.TempDir()
	old := coreEinsatz()
	old.Digest = legacyCoreDefinitionDigest(old)
	body, _ := json.Marshal(state{Templates: []*Template{old}})
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "index.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if historical := m.Resolve(old.Ref()); historical == nil || historical.Active {
		t.Fatalf("legacy core digest not migrated inactive: %#v", historical)
	}
	if current := m.Core("einsatz"); current == nil || current.Digest == old.Digest {
		t.Fatalf("current core missing after migration: %#v", current)
	}
}

func TestOpenRejectsInvalidPersistedTemplate(t *testing.T) {
	root := t.TempDir()
	bad := *coreEinsatz()
	bad.FormHTML = `<div data-page="basis"><div data-bind="missing"></div>`
	body, _ := json.Marshal(state{Templates: []*Template{&bad}})
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "index.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); err == nil {
		t.Fatal("invalid persisted template accepted")
	}
}

func TestImportRequiresEveryPageGroupAndFieldExactlyOnce(t *testing.T) {
	base := validTemplate("org.example.layout", "1.0.0", "Layout")
	cases := map[string]string{
		"missing field":   `<div data-page="main"><section data-group="base"><div data-bind="subject"></div></section></div>`,
		"duplicate field": `<div data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="subject"></div><div data-bind="count"></div></section></div>`,
		"missing group":   `<div data-page="main"><div data-bind="subject"></div><div data-bind="count"></div></div>`,
		"duplicate page":  `<div data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="count"></div></section></div><div data-page="main"></div>`,
	}
	for name, markup := range cases {
		t.Run(name, func(t *testing.T) {
			spec := clone(base)
			spec["form.html"] = markup
			m, _ := Open(t.TempDir())
			if _, err := m.Import(bundle(t, spec)); err == nil {
				t.Fatal("invalid authoritative layout accepted")
			}
		})
	}
}

func TestPatternsUsePortableFullMatchSubset(t *testing.T) {
	for _, pattern := range []string{`(?i)abc`, `\Aabc\z`, `a++`, `(?P<name>a)`, `a\1`, `[A-Z-]`, `[-A-Z]`} {
		if err := safePattern(pattern); err == nil {
			t.Errorf("accepted non-portable pattern %q", pattern)
		}
	}
	tpl := &Template{Schema: Schema{Fields: []Field{{Path: "value", Type: "text", Label: "Value", Pattern: `[0-9]+`}}}}
	if got := Validate(tpl, map[string]any{"value": "x12y"}); len(got) == 0 {
		t.Fatal("backend regex is not full-match")
	}
	if got := Validate(tpl, map[string]any{"value": "12"}); len(got) != 0 {
		t.Fatalf("portable match rejected: %v", got)
	}
}

func TestFeedbackUpgradePreservesCoreActivationAndOrder(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := []*Template{m.LegacyCore("uebung"), m.LegacyCore("einsatz"), m.LegacyCore("sicherheitswache")}
	for i, tpl := range old {
		tpl.Order, tpl.Active = i, i != 1
	}
	payload, err := json.Marshal(state{Templates: old})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.statePath(), payload, 0600); err != nil {
		t.Fatal(err)
	}
	m, err = Open(m.root)
	if err != nil {
		t.Fatal(err)
	}
	if m.Core("einsatz").Active || !m.Core("uebung").Active || m.Core("uebung").Order >= m.Core("einsatz").Order {
		t.Fatal("core upgrade discarded activation or ordering preferences")
	}
	for _, tpl := range m.List() {
		if tpl.Version == "1.0.0" && (!tpl.Historical || tpl.Active) {
			t.Fatalf("historical renderer exposed for new reports: %s", tpl.ID)
		}
	}
}

func TestImportMultipleTemplatesPersistsAndReimportIsIdempotent(t *testing.T) {
	root := t.TempDir()
	m, _ := Open(root)
	data := bundle(t, validTemplate("org.example.neutral-a", "1.2.3", "Neutral A"), validTemplate("org.example.neutral-b", "2.0.0-beta.1", "Neutral B"))
	installed, err := m.Import(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 || len(m.List()) != 8 {
		t.Fatalf("installed=%d total=%d", len(installed), len(m.List()))
	}
	if again, err := m.Import(data); err != nil || len(again) != 0 || len(m.List()) != 8 {
		t.Fatalf("idempotent import: %#v %v", again, err)
	}
	m2, err := Open(root)
	if err != nil || len(m2.List()) != 8 {
		t.Fatalf("persistence: %v %#v", err, m2.List())
	}
}

func TestDeleteReimportAndDigestConflict(t *testing.T) {
	m, _ := Open(t.TempDir())
	first := validTemplate("org.example.neutral", "1.0.0", "Neutral")
	data := bundle(t, first)
	installed, err := m.Import(data)
	if err != nil {
		t.Fatal(err)
	}
	ref := installed[0].Ref()
	if err = m.Delete(ref); err != nil {
		t.Fatal(err)
	}
	if m.Resolve(ref) != nil {
		t.Fatal("deleted template still resolves")
	}
	if got, err := m.Import(data); err != nil || len(got) != 1 {
		t.Fatalf("reinstall failed: %#v %v", got, err)
	}
	changed := validTemplate("org.example.neutral", "1.0.0", "Neutral")
	changed["form.css"] += `.changed{color:red}`
	if _, err = m.Import(bundle(t, changed)); err == nil || !strings.Contains(err.Error(), "Konflikt") {
		t.Fatalf("digest conflict not rejected: %v", err)
	}
}

func TestImportRejectsUnsafeArchivesAndTemplateContent(t *testing.T) {
	base := validTemplate("org.example.safe", "1.0.0", "Safe")
	cases := map[string]func() []byte{
		"script": func() []byte {
			x := clone(base)
			x["form.html"] = `<script>alert(1)</script><div data-bind="subject"></div>`
			return bundle(t, x)
		},
		"event handler": func() []byte {
			x := clone(base)
			x["form.html"] = `<div onclick="x" data-bind="subject"></div>`
			return bundle(t, x)
		},
		"remote URL": func() []byte {
			x := clone(base)
			x["form.css"] = `.x{background:url(https://example.test/a)}`
			return bundle(t, x)
		},
		"fixed overlay CSS": func() []byte {
			x := clone(base)
			x["form.css"] = `.template-page{position:fixed;inset:0;z-index:999999}`
			return bundle(t, x)
		},
		"host selector with comments": func() []byte {
			x := clone(base)
			x["form.css"] = `:/*x*/host { display:grid }`
			return bundle(t, x)
		},
		"obfuscated positioning": func() []byte {
			x := clone(base)
			x["form.css"] = `.x{pos/**/ition : fixed; z/**/-index:9}`
			return bundle(t, x)
		},
		"nested template HTML": func() []byte {
			x := clone(base)
			x["form.html"] = `<template><div data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="count"></div></section></div></template>`
			return bundle(t, x)
		},
		"malformed HTML": func() []byte {
			x := clone(base)
			x["form.html"] = `<div data-page="main"><section data-group="base"><div data-bind="subject"></section><div data-bind="count"></div></div>`
			return bundle(t, x)
		},
		"unknown binding": func() []byte {
			x := clone(base)
			x["form.html"] += `<div data-bind="secret"></div>`
			return bundle(t, x)
		},
		"unsafe regex": func() []byte {
			x := clone(base)
			x["schema.json"] = strings.Replace(x["schema.json"], `^[A-Za-z0-9 äöüÄÖÜß\\-]{2,40}$`, `(?=x)(a+)+`, 1)
			return bundle(t, x)
		},
		"unknown validation timing": func() []byte {
			x := clone(base)
			x["validation.json"] = `{"rules":[{"kind":"compare","left":"count","op":">=","rightValue":0,"message":"bad","timing":"sometimes"}]}`
			return bundle(t, x)
		},
		"malformed repeater default": func() []byte {
			x := clone(base)
			x["schema.json"] = `{"pages":[{"id":"main","title":"Main","groups":[{"id":"base","title":"Base"}]}],"fields":[{"path":"rows","type":"repeater","label":"Rows","page":"main","group":"base","default":"bad","rowFields":[{"path":"name","type":"text","label":"Name"}]}]}`
			x["form.html"] = `<div data-page="main"><section data-group="base"><div data-bind="rows"></div></section></div>`
			x["validation.json"] = `{"rules":[]}`
			x["pdf.json"] = `{"title":"Rows","blocks":[{"type":"repeater","path":"rows","fields":[{"label":"Name","path":"name"}]}]}`
			delete(x, "mapping.json")
			return bundle(t, x)
		},
		"unknown PDF condition": func() []byte {
			x := clone(base)
			x["pdf.json"] = `{"title":"Unsafe","blocks":[{"type":"section","title":"X","when":{"path":"missing","op":"truthy"}}]}`
			return bundle(t, x)
		},
		"bad version":                     func() []byte { x := clone(base); x["version"] = "v1"; return bundle(t, x) },
		"numeric prerelease leading zero": func() []byte { x := clone(base); x["version"] = "1.0.0-01"; return bundle(t, x) },
		"traversal":                       func() []byte { return rawZip(t, map[string]string{"../manifest.json": `{}`}) },
		"backslash":                       func() []byte { return rawZip(t, map[string]string{`..\manifest.json`: `{}`}) },
		"duplicate":                       func() []byte { return duplicateZip(t) },
		"unlisted script":                 func() []byte { return addZipEntry(t, bundle(t, base), "evil.js", "alert(1)") },
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			m, _ := Open(t.TempDir())
			if _, err := m.Import(build()); err == nil {
				t.Fatal("unsafe bundle accepted")
			}
		})
	}
}

func TestActivationAndOrderingPersistPerVersion(t *testing.T) {
	root := t.TempDir()
	m, _ := Open(root)
	one := validTemplate("org.example.same", "1.0.0", "Same")
	two := validTemplate("org.example.same", "2.0.0", "Same")
	got, err := m.Import(bundle(t, one, two))
	if err != nil {
		t.Fatal(err)
	}
	if err = m.SetActive(got[0].Ref(), true); err != nil {
		t.Fatal(err)
	}
	if err = m.SetActive(got[1].Ref(), true); err != nil {
		t.Fatal(err)
	}
	if err = m.Move(got[1].Ref(), -1); err != nil {
		t.Fatal(err)
	}
	m, _ = Open(root)
	if !m.Resolve(got[0].Ref()).Active || !m.Resolve(got[1].Ref()).Active || m.Resolve(got[1].Ref()).Order >= m.Resolve(got[0].Ref()).Order {
		t.Fatal("per-version state/order lost")
	}
}

func TestConditionsMayReferenceLaterFields(t *testing.T) {
	spec := validTemplate("org.example.conditions", "1.0.0", "Conditions")
	spec["schema.json"] = `{"pages":[{"id":"main","title":"Allgemein","groups":[{"id":"base","title":"Basis"}]}],"fields":[{"path":"details","type":"text","label":"Details","page":"main","group":"base","default":"","visibleWhen":{"path":"enabled","op":"truthy"}},{"path":"enabled","type":"checkbox","label":"Aktiv","page":"main","group":"base","default":false}]}`
	spec["form.html"] = `<div data-page="main"><section data-group="base"><div data-bind="details"></div><div data-bind="enabled"></div></section></div>`
	spec["pdf.json"] = `{"title":"Conditions","blocks":[{"type":"rows","items":[{"label":"Details","path":"details"}]}]}`
	spec["validation.json"] = `{"rules":[]}`
	delete(spec, "mapping.json")
	m, _ := Open(t.TempDir())
	if _, err := m.Import(bundle(t, spec)); err != nil {
		t.Fatalf("forward condition rejected: %v", err)
	}
}

func TestHiddenGroupDoesNotValidateItsRequiredFields(t *testing.T) {
	tpl := &Template{Schema: Schema{Pages: []Page{{ID: "main", Groups: []Group{{ID: "conditional", VisibleWhen: &Condition{Path: "enabled", Op: "truthy"}}}}}, Fields: []Field{{Path: "enabled", Type: "checkbox", Page: "main", Group: "conditional"}, {Path: "detail", Type: "text", Label: "Detail", Page: "main", Group: "conditional", Required: true}}}, Validation: Validation{Rules: []Rule{{Kind: "compare", Left: "detail", Op: "==", RightValue: "ok", Message: "versteckte Regel"}}}}
	if got := Validate(tpl, map[string]any{"enabled": false, "detail": ""}); len(got) != 0 {
		t.Fatalf("hidden group validated: %v", got)
	}
	if got := Validate(tpl, map[string]any{"enabled": true, "detail": ""}); len(got) == 0 {
		t.Fatal("visible group required field was not validated")
	}
}

func TestComplexEmptinessAndWarningsMatchCompletionSemantics(t *testing.T) {
	tpl := &Template{Schema: Schema{Pages: []Page{{ID: "main", Groups: []Group{{ID: "base"}}}}, Fields: []Field{
		{Path: "signature", Type: "signature", Label: "Unterschrift", Page: "main", Group: "base", Required: true},
		{Path: "rows", Type: "repeater", Label: "Zeilen", Page: "main", Group: "base", Required: true},
		{Path: "people", Type: "attendance", Label: "Personen", Page: "main", Group: "base", RequiredWhen: &Condition{Path: "additional", Op: "falsy"}},
		{Path: "additional", Type: "list", Label: "Weitere", Page: "main", Group: "base"},
		{Path: "warn", Type: "text", Label: "Warnung", Page: "main", Group: "base", Required: true, Severity: "warning"},
	}}}
	data := map[string]any{"signature": map[string]any{"paths": []any{}}, "rows": []any{map[string]any{"name": " ", "checked": false}}, "people": []any{}, "additional": []any{" "}, "warn": ""}
	got := Validate(tpl, data)
	joined := strings.Join(got, "\n")
	for _, want := range []string{"Unterschrift", "Zeilen", "Personen"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s error in %v", want, got)
		}
	}
	if strings.Contains(joined, "Warnung") {
		t.Fatalf("warning blocked completion: %v", got)
	}
}

func TestImportRetainsAndConsumesOptionalTranslationsAndAssets(t *testing.T) {
	root := t.TempDir()
	spec := validTemplate("org.example.localized", "1.0.0", "Localized")
	spec["translations/de.json"] = `{"heading":"Lokalisierte Überschrift"}`
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	spec["assets/mark.png"] = string(png)
	spec["form.html"] = `<div class="template-page" data-page="main"><section data-group="base"><h2 data-i18n="heading">Heading</h2><img data-asset="mark.png" alt="Marke"/><div data-bind="subject"></div><div data-bind="count"></div></section></div>`
	m, _ := Open(root)
	installed, err := m.Import(bundle(t, spec))
	if err != nil || len(installed) != 1 {
		t.Fatalf("optional members rejected: %#v %v", installed, err)
	}
	ref := installed[0].Ref()
	m, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Resolve(ref)
	if got == nil || got.Translations["de"]["heading"] != "Lokalisierte Überschrift" || !bytes.Equal(got.Assets["mark.png"], png) {
		t.Fatalf("optional digest members discarded: %#v", got)
	}
}

func TestImportRetainsDigestBoundTemplateIcon(t *testing.T) {
	root := t.TempDir()
	spec := validTemplate("org.example.icon", "1.0.0", "Icon template")
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	spec["assets/icon.png"] = string(png)
	spec["presentation.json"] = `{"iconAsset":"icon.png"}`
	m, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	installed, err := m.Import(bundle(t, spec))
	if err != nil || len(installed) != 1 {
		t.Fatalf("template icon rejected: %#v %v", installed, err)
	}
	if installed[0].IconAsset != "icon.png" || !bytes.Equal(installed[0].Assets[installed[0].IconAsset], png) {
		t.Fatalf("template icon not bound to imported asset: %#v", installed[0])
	}
	m, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Resolve(installed[0].Ref())
	if got == nil || got.IconAsset != "icon.png" || !bytes.Equal(got.Assets[got.IconAsset], png) {
		t.Fatalf("template icon not persisted: %#v", got)
	}
}

func TestImportRejectsMissingTemplateIconAsset(t *testing.T) {
	spec := validTemplate("org.example.icon-missing", "1.0.0", "Missing icon")
	spec["presentation.json"] = `{"iconAsset":"missing.png"}`
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Import(bundle(t, spec)); err == nil || !strings.Contains(err.Error(), "Icon-Asset") {
		t.Fatalf("missing template icon accepted: %v", err)
	}
}

func TestImportRejectsMalformedTemplatePresentation(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "null": "null", "empty object": `{}`} {
		t.Run(name, func(t *testing.T) {
			spec := validTemplate("org.example.icon-"+strings.ReplaceAll(name, " ", "-"), "1.0.0", "Malformed icon")
			spec["presentation.json"] = content
			m, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if _, err = m.Import(bundle(t, spec)); err == nil {
				t.Fatalf("malformed presentation %q accepted", content)
			}
		})
	}
}

func TestImportRejectsOversizedAssetDimensions(t *testing.T) {
	spec := validTemplate("org.example.oversized-asset", "1.0.0", "Oversized Asset")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 5000, 1))); err != nil {
		t.Fatal(err)
	}
	spec["assets/too-wide.png"] = encoded.String()
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Import(bundle(t, spec)); err == nil {
		t.Fatal("oversized asset dimensions accepted")
	}
}

func TestExampleBundleInstallsTwoNeutralTemplates(t *testing.T) {
	data, err := os.ReadFile("../../examples/neutral-templates.ffwt")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := Open(t.TempDir())
	installed, err := m.Import(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 || len(installed[0].Schema.Pages) < 2 {
		t.Fatalf("synthetic bundle incomplete: %#v", installed)
	}
}

func clone(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}
func rawZip(t *testing.T, entries map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range entries {
		w, _ := z.Create(n)
		_, _ = w.Write([]byte(s))
	}
	_ = z.Close()
	return b.Bytes()
}
func addZipEntry(t *testing.T, data []byte, name, content string) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, file := range reader.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		w, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	w, _ := writer.Create(name)
	_, _ = w.Write([]byte(content))
	_ = writer.Close()
	return out.Bytes()
}

func duplicateZip(t *testing.T) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < 2; i++ {
		h := &zip.FileHeader{Name: "manifest.json", Method: zip.Store}
		w, _ := z.CreateHeader(h)
		_, _ = w.Write([]byte(`{"formatVersion":1,"templates":[]}`))
	}
	_ = z.Close()
	return b.Bytes()
}

func TestFreshOpenPersistsCoreAndMappingChangesDigest(t *testing.T) {
	root := t.TempDir()
	m, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(m.statePath()); err != nil {
		t.Fatalf("fresh core index missing: %v", err)
	}
	a := *coreEinsatz()
	b := a
	b.Mapping = Mapping{Computed: map[string]Computed{"x": {Op: "concat", Paths: []string{"ort"}}}}
	if coreDefinitionDigest(&a) == coreDefinitionDigest(&b) {
		t.Fatal("mapping omitted from core digest")
	}
}

func TestDeleteTombstoneSurvivesRestartAndRejectsAlteredDigest(t *testing.T) {
	root := t.TempDir()
	m, _ := Open(root)
	spec := validTemplate("org.example.deleted", "1.0.0", "Deleted")
	data := bundle(t, spec)
	installed, err := m.Import(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Delete(installed[0].Ref()); err != nil {
		t.Fatal(err)
	}
	m, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	changed := clone(spec)
	changed["form.css"] += `.changed{color:red}`
	if _, err = m.Import(bundle(t, changed)); err == nil {
		t.Fatal("altered deleted identity accepted")
	}
	if got, err := m.Import(data); err != nil || len(got) != 1 {
		t.Fatalf("exact reinstall: %#v %v", got, err)
	}
}

func TestOpenRejectsDuplicateImmutableIdentity(t *testing.T) {
	root := t.TempDir()
	first := coreEinsatz()
	second := *first
	body, _ := json.Marshal(state{Templates: []*Template{first, &second}})
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "index.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); err == nil {
		t.Fatal("duplicate persisted identity accepted")
	}
}

func TestMarkupHierarchyCommentsCSSAndPortableRegex(t *testing.T) {
	base := validTemplate("org.example.structure", "1.0.0", "Structure")
	bad := []struct{ name, html, css string }{
		{"comment binding", `<div data-page="main"><section data-group="base"><!-- <div data-bind="subject"></div> --><div data-bind="count"></div></section></div>`, base["form.css"]},
		{"swapped hierarchy", `<section data-group="base"><div data-page="main"><div data-bind="subject"></div><div data-bind="count"></div></div></section>`, base["form.css"]},
		{"self-closing binding", `<div data-page="main"><section data-group="base"><div data-bind="subject"/><div data-bind="count"></div></section></div>`, base["form.css"]},
		{"image set", base["form.html"], `.x{background:image-set("https://example.test/leak.png" 1x)}`},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			x := clone(base)
			x["form.html"] = tc.html
			x["form.css"] = tc.css
			m, _ := Open(t.TempDir())
			if _, err := m.Import(bundle(t, x)); err == nil {
				t.Fatal("unsafe template accepted")
			}
		})
	}
	if err := safePattern(`\Qabc\E`); err == nil {
		t.Fatal("Go-only quote escape accepted")
	}
	for _, pattern := range []string{`[0-9]+`, `^[A-Za-z äöü\-]{2,40}$`} {
		if err := safePattern(pattern); err != nil {
			t.Fatalf("portable pattern rejected: %v", err)
		}
		if err := exec.Command("node", "-e", `new RegExp(process.argv[1], "v")`, pattern).Run(); err != nil {
			t.Fatalf("accepted pattern fails JS UnicodeSets-v: %v", err)
		}
	}
	for _, pattern := range []string{`[a|b]`, `[a(b)]`, `[a/b]`, `[a{b}]`, `[a&&b]`, `[a--b]`} {
		if err := safePattern(pattern); err == nil {
			t.Fatalf("UnicodeSets-incompatible pattern accepted: %s", pattern)
		}
	}
}

func TestValidateRuntimeShapesMinRowsAndUTF16Length(t *testing.T) {
	min := 2
	one := 1
	tpl := &Template{Schema: Schema{Fields: []Field{
		{Path: "choice", Type: "select", Label: "Choice", Options: []Option{{Value: "a"}}},
		{Path: "items", Type: "list", Label: "Items"},
		{Path: "rows", Type: "repeater", Label: "Rows", MinRows: &min, RowFields: []RowField{{Path: "name", Type: "text", Label: "Name", Required: true}}},
		{Path: "sig", Type: "signature", Label: "Sig"}, {Path: "flag", Type: "checkbox", Label: "Flag"},
		{Path: "short", Type: "text", Label: "Short", MaxLength: &one},
	}}}
	bad := map[string]any{"choice": "nope", "items": []any{"ok", 3.0}, "rows": []any{map[string]any{"name": "", "extra": "x"}}, "sig": map[string]any{"paths": "bad"}, "flag": "true", "short": "😀"}
	if got := Validate(tpl, bad); len(got) < 7 {
		t.Fatalf("malformed shapes under-validated: %v", got)
	}
}

func TestConditionTruthinessParity(t *testing.T) {
	for _, value := range []any{"0", "false", "x"} {
		if !Evaluate(Condition{Path: "x", Op: "truthy"}, map[string]any{"x": value}) {
			t.Fatalf("nonblank string %#v was false", value)
		}
	}
}

func TestMutationPersistenceFailuresRollbackMemory(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	installed, err := m.Import(bundle(t, validTemplate("org.example.rollback", "1.0.0", "Rollback")))
	if err != nil {
		t.Fatal(err)
	}
	ref := installed[0].Ref()
	originalOrder := m.Resolve(ref).Order
	m.persistFn = func(string, []byte) error { return errors.New("forced persist failure") }
	if err = m.SetActive(ref, true); err == nil || m.Resolve(ref).Active {
		t.Fatal("SetActive did not rollback")
	}
	if err = m.Move(ref, -1); err == nil || m.Resolve(ref).Order != originalOrder {
		t.Fatal("Move did not rollback")
	}
	if err = m.Delete(ref); err == nil || m.Resolve(ref) == nil {
		t.Fatal("Delete did not rollback")
	}
	if _, ok := m.deleted[ref.Key()]; ok {
		t.Fatal("failed delete retained tombstone")
	}
}

func TestExactReimportPersistenceFailureRestoresTombstone(t *testing.T) {
	m, _ := Open(t.TempDir())
	data := bundle(t, validTemplate("org.example.restore", "1.0.0", "Restore"))
	got, err := m.Import(data)
	if err != nil {
		t.Fatal(err)
	}
	ref := got[0].Ref()
	if err = m.Delete(ref); err != nil {
		t.Fatal(err)
	}
	m.persistFn = func(string, []byte) error { return errors.New("forced persist failure") }
	if _, err = m.Import(data); err == nil {
		t.Fatal("reimport unexpectedly persisted")
	}
	if _, ok := m.deleted[ref.Key()]; !ok || m.Resolve(ref) != nil {
		t.Fatal("failed reimport did not restore tombstone state")
	}
}

func TestMarkupRejectsBrowserParserAmbiguityAndNonLeafBindings(t *testing.T) {
	base := validTemplate("org.example.browser-tree", "1.0.0", "Browser tree")
	cases := []string{
		`<div data-page="main" data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="count"></div></section></div>`,
		`<div data-page="main"><section data-group="base"><p><div data-bind="subject"></div></p><div data-bind="count"></div></section></div>`,
		`<div data-page="main"><section data-group="base"><div data-bind="subject"><span>child</span></div><div data-bind="count"></div></section></div>`,
		`<div data-page="main"><section data-group="base" data-i18n="container"><div data-bind="subject"></div><div data-bind="count"></div></section></div>`,
		`<section data-page="main"><section data-group="base"><div data-bind="subject"></div><div data-bind="count"></div></section></section>`,
	}
	for _, markup := range cases {
		spec := clone(base)
		spec["form.html"] = markup
		m, _ := Open(t.TempDir())
		if _, err := m.Import(bundle(t, spec)); err == nil {
			t.Errorf("ambiguous browser tree accepted: %s", markup)
		}
	}
}

func TestConditionsOnlyTargetScalarCompatibleFields(t *testing.T) {
	base := validTemplate("org.example.scalar-condition", "1.0.0", "Scalar condition")
	base["schema.json"] = `{"pages":[{"id":"main","title":"Main","groups":[{"id":"base","title":"Base","visibleWhen":{"path":"items","op":"truthy"}}]}],"fields":[{"path":"items","type":"list","label":"Items","page":"main","group":"base","default":[]},{"path":"name","type":"text","label":"Name","page":"main","group":"base","default":""}]}`
	base["form.html"] = `<div data-page="main"><section data-group="base"><div data-bind="items"></div><div data-bind="name"></div></section></div>`
	base["validation.json"] = `{"rules":[]}`
	base["pdf.json"] = `{"title":"Scalar","blocks":[{"type":"rows","items":[{"path":"name"}]}]}`
	delete(base, "mapping.json")
	m, _ := Open(t.TempDir())
	if _, err := m.Import(bundle(t, base)); err == nil {
		t.Fatal("condition on list field accepted")
	}
	base["schema.json"] = strings.Replace(base["schema.json"], `"path":"items","op":"truthy"`, `"path":"name","op":"contains","value":"x"`, 1)
	if _, err := m.Import(bundle(t, base)); err != nil {
		t.Fatalf("string contains rejected: %v", err)
	}
}

func TestImportRejectsTruncatedImageAfterDecodeConfig(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	for cut := len(data) - 1; cut > 24; cut-- {
		candidate := data[:cut]
		if _, _, err := image.DecodeConfig(bytes.NewReader(candidate)); err != nil {
			continue
		}
		if _, _, err := image.Decode(bytes.NewReader(candidate)); err == nil {
			continue
		}
		spec := validTemplate("org.example.truncated", "1.0.0", "Truncated")
		spec["assets/broken.png"] = string(candidate)
		m, _ := Open(t.TempDir())
		if _, err := m.Import(bundle(t, spec)); err == nil {
			t.Fatal("truncated image accepted")
		}
		return
	}
	t.Skip("PNG encoder did not produce a DecodeConfig-only truncation")
}
