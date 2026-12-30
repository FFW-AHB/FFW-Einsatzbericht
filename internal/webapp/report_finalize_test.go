package webapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/model"
)

func TestDraftReportCannotBeSharedButCanBeGenerated(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any) (any, error) {
		t.Helper()
		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		return app.call(Request{Method: method, Params: data})
	}
	// With both protections disabled, an unguarded export would hand off immediately.
	off := false
	if _, err := call("settings.save", map[string]any{"settings": model.Settings{
		PDFSigningEnabled: &off, PDFEncryptionEnabled: &off,
	}}); err != nil {
		t.Fatal(err)
	}
	var handoffs int
	app.shareFile = func(string) (bool, error) { handoffs++; return true, nil }
	result, err := call("new", map[string]string{"type": "uebung"})
	if err != nil {
		t.Fatal(err)
	}
	draft := result.(reportView)
	params := map[string]string{"id": draft.ID, "action": "share", "status": "fertig"}
	if result, err := call("export", params); err == nil || !strings.Contains(err.Error(), "abgeschlossen") || handoffs != 0 {
		t.Fatalf("draft share: result=%+v, error=%v, handoffs=%d", result, err, handoffs)
	}
	dir := filepath.Join(root, "export", draft.ID)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("rejected draft share created an export directory: %v", err)
	}
	params["action"] = "generate"
	result, err = call("export", params)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, result.(map[string]string)["filename"]))
	if err != nil || !strings.HasPrefix(string(data), "%PDF-") || handoffs != 0 {
		t.Fatalf("draft generation did not produce a PDF without handoff: error=%v, handoffs=%d", err, handoffs)
	}
}

func TestLegacyFinalizedReportIsReadOnly(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any) (any, error) {
		t.Helper()
		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		return app.call(Request{Method: method, Params: data})
	}
	// Older applications could save a finished report before template pinning.
	legacy := model.New("uebung", model.Defaults())
	legacy.Status = "fertig"
	legacy.Data["thema"] = "Original"
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "reports", legacy.ID+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	params := map[string]string{"id": legacy.ID}
	result, err := call("reports", nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := result.([]reportView)
	if len(listed) != 1 || listed[0].Status != "fertig" || listed[0].Template.Version != "1.0.0" || listed[0].UpdatedAt != legacy.UpdatedAt {
		t.Fatalf("bad migration of finished report: %+v", listed)
	}
	// Repeated finalization skips modern validation of older finished reports.
	result, err = call("report.finalize", params)
	if err != nil {
		t.Fatal(err)
	}
	finished := result.(reportView)
	if finished.Template != listed[0].Template || finished.UpdatedAt != legacy.UpdatedAt || finished.Status != "fertig" {
		t.Fatalf("changed legacy report: %+v", finished.Report)
	}
	finished.Data["thema"] = "Änderung"
	for _, status := range []string{"fertig", "entwurf"} {
		finished.Status = status
		if _, err := call("save", map[string]any{"report": finished.Report}); err == nil || !strings.Contains(err.Error(), "bereits abgeschlossen") {
			t.Fatalf("save with status %q: %v", status, err)
		}
	}
	result, err = call("duplicate", params)
	if err != nil {
		t.Fatal(err)
	}
	copy := result.(reportView)
	if copy.ID == legacy.ID || copy.Status != "entwurf" || copy.Data.String("thema") != "Original" || copy.Template != listed[0].Template {
		t.Fatalf("bad duplication: %+v", copy.Report)
	}
	copy.Data["thema"] = "Bearbeitbare Kopie"
	if _, err := call("save", map[string]any{"report": copy.Report}); err != nil {
		t.Fatalf("copy is not editable: %v", err)
	}
	if _, err := call("delete", params); err != nil {
		t.Fatal(err)
	}
	if _, err := call("report.finalize", params); !os.IsNotExist(err) {
		t.Fatalf("finished report not deleted: %v", err)
	}
}
