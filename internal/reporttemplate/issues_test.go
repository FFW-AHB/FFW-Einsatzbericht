package reporttemplate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIssuesFindsAllRepeaterProblemsWithRowTargets(t *testing.T) {
	minRows := 3
	tpl := &Template{Schema: Schema{Fields: []Field{
		{Path: "details.rows", Label: "Zeilen", Type: "repeater", MinRows: &minRows, RowFields: []RowField{
			{Path: "name", Label: "Name", Type: "text", Required: true},
			{Path: "quantity", Label: "Menge", Type: "number"},
		}},
		{Path: "note", Label: "Notiz", Type: "text", Required: true, Severity: "warning"},
	}}, Validation: Validation{Rules: []Rule{
		{Left: "note", Op: "==", RightValue: "present", Message: "Notiz prüfen", Severity: "warning"},
	}}}
	data := map[string]any{"details": map[string]any{"rows": []any{
		map[string]any{"name": "", "quantity": "unbekannt"},
		map[string]any{"name": ""},
	}}, "note": ""}
	issues := Issues(tpl, data)
	if len(issues) != 6 {
		t.Fatalf("expected the minimum, three row issues and both warnings: %+v", issues)
	}
	for _, want := range []struct {
		row          int
		path, detail string
	}{
		{0, "quantity", "Keine gültige Zahl"}, {0, "name", "Pflichtfeld"}, {1, "name", "Pflichtfeld"},
	} {
		found := false
		for _, issue := range issues {
			if issue.Path == "details.rows" && issue.RowIndex != nil && *issue.RowIndex == want.row && issue.RowPath == want.path && strings.Contains(issue.Message, want.detail) {
				found = true
			}
		}
		if !found {
			t.Errorf("no issue for %+v in %+v", want, issues)
		}
	}
	raw, err := json.Marshal(issues)
	if err != nil || !strings.Contains(string(raw), `"rowIndex":0`) {
		t.Fatalf("first row must be represented on the wire: %s (%v)", raw, err)
	}
	if want := "Mindestens 3 Zeilen erforderlich"; !strings.Contains(issues[0].Message, want) || issues[0].RowIndex != nil {
		t.Errorf("repeater minimum is a container issue: %+v", issues[0])
	}
	if issues[4].Path != "note" || !strings.Contains(issues[4].Message, "Pflichtfeld") || issues[5].Path != "note" || issues[5].Message != "Notiz prüfen" {
		t.Errorf("warnings must retain their field path: %+v", issues[4:])
	}
	if legacy := Validate(tpl, data); len(legacy) != 2 {
		t.Errorf("legacy validation changed: %v", legacy)
	}

	delete(data["details"].(map[string]any), "rows")
	issues = Issues(tpl, data)
	if len(issues) != 3 || issues[0].Path != "details.rows" || !strings.Contains(issues[0].Message, "Mindestens 3 Zeilen erforderlich") {
		t.Errorf("an absent repeater has no rows and violates the minimum: %+v", issues)
	}
}

func TestRuntimeShapesAcceptRenderableValuesWithoutRelaxingCorruptShapes(t *testing.T) {
	minRows := 2
	tpl := &Template{Schema: Schema{Fields: []Field{
		{Path: "selection", Type: "select", Options: []Option{{Value: "valid"}}},
		{Path: "date", Type: "date"}, {Path: "time", Type: "time"},
		{Path: "number", Type: "number"},
		{Path: "photos", Type: "photo"},
		{Path: "rows", Type: "repeater", MinRows: &minRows, RowFields: []RowField{{Path: "value", Type: "number"}}},
	}}}
	data := map[string]any{"selection": "other", "date": "2026-02-31", "time": "25:59", "number": "unbekannt", "rows": []any{map[string]any{"value": "ungültig"}}}
	if got := ValidateRuntimeShapes(tpl, data); len(got) > 0 {
		t.Errorf("form issues are safe to render: %v", got)
	}
	if got := Issues(tpl, data); len(got) != 6 {
		t.Errorf("form issues must still be listed: %v", got)
	}
	data["number"] = map[string]any{"wrong": true}
	data["rows"] = []any{"not a row"}
	data["photos"] = []any{map[string]any{"id": "00000000000000000000000000000000", "file": "../other.jpg", "caption": ""}}
	if got := ValidateRuntimeShapes(tpl, data); len(got) != 3 {
		t.Errorf("unsafe shapes must still be rejected: %v", got)
	}
}
