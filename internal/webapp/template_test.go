package webapp

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

func templateBundle(t *testing.T) ([]byte, reporttemplate.Ref) {
	t.Helper()
	files := map[string]string{
		"schema.json":     `{"pages":[{"id":"main","title":"Allgemein","groups":[{"id":"base","title":"Basis","layout":"grid"}]},{"id":"details","title":"Details","groups":[{"id":"numbers","title":"Zahlen","layout":"flex"}]}],"fields":[{"path":"subject","type":"text","label":"Betreff","page":"main","group":"base","default":"Start","required":true,"pattern":"^[A-Za-z ]{2,30}$"},{"path":"count","type":"number","label":"Anzahl","page":"details","group":"numbers","default":1,"min":0,"max":10,"step":1}]}`,
		"form.html":       `<div class="template-page" data-page="main"><section data-group="base"><div data-bind="subject"></div></section></div><div class="template-page" data-page="details"><section data-group="numbers"><div data-bind="count"></div></section></div>`,
		"form.css":        `.template-page{display:grid;gap:1rem}[data-group="numbers"]{display:flex}`,
		"validation.json": `{"rules":[{"kind":"compare","left":"count","op":">=","rightValue":0,"message":"Anzahl ungültig"}]}`,
		"pdf.json":        `{"title":"Neutraler Bericht","subtitlePath":"subject","footer":"Fiktive Vorlage","blocks":[{"type":"section","title":"Daten"},{"type":"rows","items":[{"label":"Betreff","path":"subject"},{"label":"Anzahl","path":"count"}]},{"type":"paragraph","path":"summary"}]}`,
		"mapping.json":    `{"computed":{"summary":{"op":"concat","paths":["subject","count"],"separator":" – "}}}`,
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s\x00%d\x00", n, len(files[n]))
		h.Write([]byte(files[n]))
		h.Write([]byte{0})
	}
	digest := "sha256:" + hex.EncodeToString(h.Sum(nil))
	manifest, _ := json.Marshal(map[string]any{"formatVersion": 1, "templates": []any{map[string]any{"id": "org.example.neutral", "version": "1.0.0", "name": "Neutral", "description": "Fiktiv", "path": "templates/neutral", "digest": digest}}})
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write(manifest)
	for _, n := range names {
		w, _ = zw.Create("templates/neutral/" + n)
		_, _ = w.Write([]byte(files[n]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), reporttemplate.Ref{ID: "org.example.neutral", Version: "1.0.0", Digest: digest}
}

func TestExerciseRequiresBothTimesToFinish(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	created, err := app.call(Request{Method: "new", Params: json.RawMessage(`{"type":"uebung"}`)})
	if err != nil {
		t.Fatal(err)
	}
	r := created.(reportView).Report
	r.Data["thema"], r.Data["datum"], r.Data["endeDatum"] = "Nachtübung", "2026-03-01", "2026-03-02"
	r.Data["leiter"] = []any{"Testperson"}
	save := func() error {
		params, err := json.Marshal(map[string]any{"report": r})
		if err != nil {
			t.Fatal(err)
		}
		_, err = app.call(Request{Method: "save", Params: params})
		return err
	}
	if err := save(); err != nil {
		t.Fatalf("incomplete draft: %v", err)
	}
	params, err := json.Marshal(map[string]string{"id": r.ID})
	if err != nil {
		t.Fatal(err)
	}
	review := func() string {
		t.Helper()
		v, err := app.call(Request{Method: "report.issues", Params: params})
		if err != nil {
			t.Fatal(err)
		}
		return v.(reportIssueSnapshot).Revision
	}
	finalize := func(revision string) (any, error) {
		t.Helper()
		data, err := json.Marshal(map[string]string{"id": r.ID, "revision": revision})
		if err != nil {
			t.Fatal(err)
		}
		return app.call(Request{Method: "report.finalize", Params: data})
	}
	// Unsaved edits are not part of the persisted draft being validated.
	r.Data["beginn"], r.Data["ende"] = "23:55", "00:05"
	previousRevision := review()
	if _, err := finalize(previousRevision); err == nil || !strings.Contains(err.Error(), "Übungsbeginn – Uhrzeit") || !strings.Contains(err.Error(), "Übungsende – Uhrzeit") {
		t.Fatalf("expected both missing times to be reported, got %v", err)
	}
	if err := save(); err != nil {
		t.Fatalf("save after failed finalization: %v", err)
	}
	r.Status = "fertig"
	if err := save(); err == nil {
		t.Fatal("ordinary save finalized a draft")
	}
	if v, err := app.call(Request{Method: "report.finalize", Params: params}); err != errReportRevisionStale {
		t.Fatalf("complete draft finalized without a checked revision: result=%+v, error=%v", v, err)
	}
	for _, revision := range []string{"", previousRevision} {
		if v, err := finalize(revision); err != errReportRevisionStale {
			t.Fatalf("complete draft accepted unusable revision %q: result=%+v, error=%v", revision, v, err)
		}
	}
	if stored, err := app.store.Report(r.ID); err != nil || stored.Status != "entwurf" {
		t.Fatalf("rejected finalization changed the draft: %+v, %v", stored, err)
	}
	currentRevision := review()
	v, err := finalize(currentRevision)
	if err != nil {
		t.Fatalf("finalize complete overnight exercise: %v", err)
	}
	finished := v.(reportView)
	if finished.ID != r.ID || finished.Status != "fertig" || finished.Template != r.Template || finished.Data.String("ende") != "00:05" || finished.Title == "" {
		t.Fatalf("unexpected finalized report: %+v", finished.Report)
	}
	v, err = finalize(currentRevision)
	if err != nil || v.(reportView).UpdatedAt != finished.UpdatedAt {
		t.Fatalf("repeated finalization was not idempotent: %v, %v", v, err)
	}
}

func TestTemplateLifecycleThroughBridge(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any, out any) string {
		raw, _ := json.Marshal(map[string]any{"id": 1, "method": method, "params": params})
		var response struct {
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if err := json.Unmarshal([]byte(app.Handle(string(raw))), &response); err != nil {
			t.Fatal(err)
		}
		if response.Error == "" && out != nil {
			if err := json.Unmarshal(response.Result, out); err != nil {
				t.Fatal(err)
			}
		}
		return response.Error
	}
	var initial struct {
		Templates []reporttemplate.Template `json:"templates"`
	}
	if msg := call("init", map[string]any{}, &initial); msg != "" {
		t.Fatal(msg)
	}
	if len(initial.Templates) != 6 {
		t.Fatalf("expected current and historical core templates, got %d", len(initial.Templates))
	}
	for i, method := range []string{"get", "reports"} {
		stored := model.New("uebung", model.Settings{})
		stored.ID = fmt.Sprintf("%032x", i+1)
		stored.Data["beginn"], stored.Data["ende"] = "23:45", "00:15"
		if err := app.store.Save(stored); err != nil {
			t.Fatal(err)
		}
		if msg := call(method, map[string]any{"id": stored.ID}, nil); msg != "" {
			t.Fatal(msg)
		}
		var pinned model.Report
		if msg := call("get", map[string]any{"id": stored.ID}, &pinned); msg != "" {
			t.Fatal(msg)
		}
		if pinned.Template.Version != "1.0.0" || pinned.Template.Digest == "" || pinned.Data.String("endeDatum") != "" || pinned.Data.String("ende") != "00:15" {
			t.Fatalf("%s changed legacy report semantics: %#v", method, pinned)
		}
	}
	var legacy model.Report
	if msg := call("new", map[string]any{"type": "uebung"}, &legacy); msg != "" {
		t.Fatal(msg)
	}
	if legacy.Template.ID != "de.ffw.core.uebung" || legacy.Template.Version != "1.1.0" || legacy.Template.Digest == "" {
		t.Fatalf("legacy creation not pinned: %#v", legacy.Template)
	}
	if legacy.Data.String("datum") == "" || len(legacy.Data.List("leiter")) != 1 || legacy.Data.List("leiter")[0] != "" {
		t.Fatalf("core declarative defaults did not restore one blank leader: %#v", legacy.Data)
	}
	var invalidCore struct {
		Validation []string `json:"validation"`
	}
	if msg := call("save", map[string]any{"report": &legacy}, &invalidCore); msg != "" || len(invalidCore.Validation) == 0 {
		t.Fatalf("core template bypassed generic validation: %q %#v", msg, invalidCore.Validation)
	}
	bundle, ref := templateBundle(t)
	var imported []reporttemplate.Template
	if msg := call("template.import", map[string]any{"data": base64.StdEncoding.EncodeToString(bundle)}, &imported); msg != "" {
		t.Fatal(msg)
	}
	if len(imported) != 1 {
		t.Fatal("template not installed")
	}
	if msg := call("template.active", map[string]any{"template": ref, "active": true}, nil); msg != "" {
		t.Fatal(msg)
	}
	var custom model.Report
	if msg := call("new", map[string]any{"template": ref}, &custom); msg != "" {
		t.Fatal(msg)
	}
	if custom.Template.ID != ref.ID || custom.Data.String("subject") != "Start" {
		t.Fatalf("custom report wrong: %#v", custom)
	}
	custom.Data["subject"] = "1"
	var invalidSave struct {
		Validation []string `json:"validation"`
	}
	if msg := call("save", map[string]any{"report": custom}, &invalidSave); msg != "" || len(invalidSave.Validation) == 0 {
		t.Fatalf("draft autosave/authoritative validation failed: %s %#v", msg, invalidSave.Validation)
	}
	custom.Data["count"] = map[string]any{"malformed": true}
	if msg := call("save", map[string]any{"report": custom}, &invalidSave); msg != "" || len(invalidSave.Validation) == 0 {
		t.Fatalf("malformed draft did not return validation: %s %#v", msg, invalidSave.Validation)
	}
	if msg := call("export", map[string]any{"id": custom.ID, "action": "generate"}, nil); !strings.Contains(msg, "ungültiger Berichtsdaten") {
		t.Fatalf("malformed draft reached PDF renderer: %q", msg)
	}
	if _, err := os.Stat(filepath.Join(root, "export", custom.ID)); !os.IsNotExist(err) {
		t.Fatalf("malformed export created output directory: %v", err)
	}
	var review reportIssueSnapshot
	if msg := call("report.issues", map[string]any{"id": custom.ID}, &review); msg != "" {
		t.Fatal(msg)
	}
	if msg := call("report.finalize", map[string]any{"id": custom.ID, "revision": review.Revision}, nil); !strings.Contains(msg, "nicht abgeschlossen") {
		t.Fatalf("malformed report completed: %q", msg)
	}
	custom.Data["count"] = float64(1)
	custom.Data["subject"] = "Probe"
	if msg := call("save", map[string]any{"report": custom}, nil); msg != "" {
		t.Fatal(msg)
	}
	var exported map[string]string
	if msg := call("export", map[string]any{"id": custom.ID, "action": "generate"}, &exported); msg != "" {
		t.Fatal(msg)
	}
	pdfData, err := os.ReadFile(filepath.Join(root, "export", custom.ID, exported["filename"]))
	if err != nil || !bytes.Contains(pdfData, []byte("Neutraler Bericht")) || bytes.Count(pdfData, []byte("Probe")) < 3 {
		index := bytes.LastIndex(pdfData, []byte("Probe"))
		if index < 0 {
			index = 0
		}
		end := min(len(pdfData), index+100)
		t.Fatalf("generic PDF/mapping failed: %v nearby=%q", err, pdfData[index:end])
	}
	if msg := call("template.active", map[string]any{"template": ref, "active": false}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call("new", map[string]any{"template": ref}, nil); msg != "Template ist nicht aktiv" {
		t.Fatalf("inactive template creation=%q", msg)
	}
	if msg := call("export", map[string]any{"id": custom.ID, "action": "generate"}, &exported); msg != "" {
		t.Fatalf("deactivation broke existing report: %s", msg)
	}
	var deletion struct {
		References int `json:"references"`
	}
	if msg := call("template.delete", map[string]any{"template": ref}, &deletion); msg != "" {
		t.Fatal(msg)
	}
	if deletion.References != 1 {
		t.Fatalf("reference count=%d", deletion.References)
	}
	var reports []struct {
		ID              string `json:"id"`
		TemplateMissing bool   `json:"templateMissing"`
	}
	if msg := call("reports", map[string]any{}, &reports); msg != "" {
		t.Fatal(msg)
	}
	found := false
	for _, r := range reports {
		if r.ID == custom.ID {
			found = r.TemplateMissing
		}
	}
	if !found {
		t.Fatal("deleted template report not marked Template fehlt")
	}
	if msg := call("get", map[string]any{"id": custom.ID}, nil); msg != "Template fehlt" {
		t.Fatalf("missing template get=%q", msg)
	}
	if msg := call("export", map[string]any{"id": custom.ID, "action": "generate"}, nil); msg != "Template fehlt" {
		t.Fatalf("missing template export=%q", msg)
	}
	if msg := call("template.import", map[string]any{"data": base64.StdEncoding.EncodeToString(bundle)}, &imported); msg != "" {
		t.Fatal(msg)
	}
	if msg := call("get", map[string]any{"id": custom.ID}, &custom); msg != "" {
		t.Fatalf("exact reinstall did not recover report: %s", msg)
	}
}

func TestPhotoDeleteBridgeProtectsPersistedReferences(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any, out any) string {
		raw, _ := json.Marshal(map[string]any{"id": 1, "method": method, "params": params})
		var response struct {
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if err := json.Unmarshal([]byte(app.Handle(string(raw))), &response); err != nil {
			t.Fatal(err)
		}
		if response.Error == "" && out != nil {
			if err := json.Unmarshal(response.Result, out); err != nil {
				t.Fatal(err)
			}
		}
		return response.Error
	}
	var imageData bytes.Buffer
	if err = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	var photo model.Photo
	payload := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageData.Bytes())
	if msg := call("photo.import", map[string]any{"data": payload}, &photo); msg != "" {
		t.Fatal(msg)
	}
	var report model.Report
	if msg := call("new", map[string]any{"type": "uebung"}, &report); msg != "" {
		t.Fatal(msg)
	}
	report.Photos = []model.Photo{photo}
	if msg := call("save", map[string]any{"report": report}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call("photo.delete", map[string]any{"file": photo.File}, nil); msg == "" {
		t.Fatal("bridge deleted a referenced photo")
	}
	if msg := call("photo.read", map[string]any{"file": photo.File}, nil); msg != "" {
		t.Fatalf("protected photo unreadable: %s", msg)
	}
	report.Photos = nil
	if msg := call("save", map[string]any{"report": report}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call("photo.delete", map[string]any{"file": photo.File}, nil); msg != "" {
		t.Fatal(msg)
	}
}
