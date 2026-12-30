package webapp

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/model"
)

func TestReportIssueApprovalUsesExactPersistedSnapshot(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any, result any) (message, code string) {
		t.Helper()
		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		req, err := json.Marshal(Request{Method: method, Params: data})
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			Result    json.RawMessage `json:"result"`
			Error     string          `json:"error"`
			ErrorCode string          `json:"errorCode"`
		}
		if err := json.Unmarshal([]byte(app.Handle(string(req))), &response); err != nil {
			t.Fatal(err)
		}
		if result != nil && response.Error == "" {
			if err := json.Unmarshal(response.Result, result); err != nil {
				t.Fatal(err)
			}
		}
		return response.Error, response.ErrorCode
	}
	ok := func(method string, params, result any) {
		t.Helper()
		if msg, _ := call(method, params, result); msg != "" {
			t.Fatalf("%s: %s", method, msg)
		}
	}
	bundle, ref := templateBundle(t)
	if _, err := app.templates.Import(bundle); err != nil {
		t.Fatal(err)
	}
	ok("template.active", map[string]any{"template": ref, "active": true}, nil)
	var draft model.Report
	ok("new", map[string]any{"template": ref}, &draft)
	id := map[string]string{"id": draft.ID}
	save := map[string]any{"report": &draft}
	getIssues := func() (string, map[string]string) {
		t.Helper()
		var result struct {
			Revision string                           `json:"revision"`
			Issues   []struct{ Path, Message string } `json:"issues"`
		}
		ok("report.issues", id, &result)
		if result.Revision == "" {
			t.Fatal("missing revision")
		}
		if result.Issues == nil {
			t.Fatal("issues must be a JSON array, even for complete reports")
		}
		out := map[string]string{}
		for _, issue := range result.Issues {
			out[issue.Path] += issue.Message
		}
		return result.Revision, out
	}
	if _, issues := getIssues(); len(issues) != 0 {
		t.Fatalf("complete report unexpectedly has issues: %#v", issues)
	}
	draft.Data["count"] = map[string]any{"wrong": true}
	ok("save", save, nil)
	corruptRevision, _ := getIssues()
	if msg, _ := call("report.finalize", map[string]any{"id": draft.ID, "acceptIssues": true, "revision": corruptRevision}, nil); !strings.Contains(msg, "ungültiger Berichtsdaten") {
		t.Fatalf("corrupt data must be rejected before finalization: %q", msg)
	}
	draft.Data["subject"], draft.Data["count"] = "?", "ungültig"
	ok("save", save, nil)
	first, issues := getIssues()
	if !strings.Contains(issues["subject"], "Ungültiges Format") || !strings.Contains(issues["count"], "Keine gültige Zahl") {
		t.Fatalf("missing field-specific issues: %#v", issues)
	}
	if same, _ := getIssues(); first != same {
		t.Fatal("unchanged report revision was not stable")
	}
	for _, params := range []any{id, map[string]any{"id": draft.ID, "acceptIssues": true}} {
		if msg, _ := call("report.finalize", params, nil); msg == "" {
			t.Fatal("finalized with no approval for the current snapshot")
		}
	}
	draft.Data["subject"] = "!" // Content changes while the visible issues stay the same.
	ok("save", save, nil)
	approval := map[string]any{"id": draft.ID, "acceptIssues": true, "revision": first}
	if msg, code := call("report.finalize", approval, nil); msg == "" || code != "report_revision_stale" {
		t.Fatalf("stale approval: %q (%q)", msg, code)
	}
	if r, err := app.store.Report(draft.ID); err != nil || r.Status != "entwurf" {
		t.Fatalf("stale request changed the draft: %+v, %v", r, err)
	}
	current, changedIssues := getIssues()
	if first == current || issues["subject"] != changedIssues["subject"] || issues["count"] != changedIssues["count"] {
		t.Fatalf("revision must bind the content, not just its issues: %#v => %#v", issues, changedIssues)
	}
	approval["revision"] = current
	var finished model.Report
	ok("report.finalize", approval, &finished)
	if finished.Status != "fertig" || finished.Data.String("subject") != "!" {
		t.Fatalf("approved finalization: %+v", finished)
	}
	if msg, _ := call("save", save, nil); !strings.Contains(msg, "bereits abgeschlossen") {
		t.Fatalf("approved report must be immutable: %q", msg)
	}
	off := false
	ok("settings.save", map[string]any{"settings": model.Settings{PDFSigningEnabled: &off, PDFEncryptionEnabled: &off}}, nil)
	var shared string
	app.shareFile = func(path string) (bool, error) { shared = path; return true, nil }
	ok("export", map[string]string{"id": draft.ID, "action": "share"}, nil)
	if data, err := os.ReadFile(shared); err != nil || !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("approved report produced no shareable PDF: %q, %v", shared, err)
	}
}
