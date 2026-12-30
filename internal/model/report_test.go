package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFactories(t *testing.T) {
	s := Defaults()
	s.Ersteller = "Test Person"
	for _, typ := range Types {
		r := New(typ.Key, s)
		if r.Status != "entwurf" || r.ID == "" || r.Data.String("datum") == "" {
			t.Fatal(r)
		}
		b, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		var c Report
		if e = json.Unmarshal(b, &c); e != nil {
			t.Fatal(e)
		}
		if c.Type != r.Type || c.Title() != r.Title() {
			t.Fatal("round trip")
		}
		if len(r.Missing()) == 0 {
			t.Fatal("expected missing fields")
		}
	}
	if n := len(New("sicherheitswache", s).Data.Rows("posten")); n != 5 {
		t.Fatal(n)
	}
	n := 0
	for _, g := range SW_CHECKLISTE {
		n += len(g.Items)
	}
	if n != 30 {
		t.Fatal(n)
	}
}
func TestRequired(t *testing.T) {
	r := New("einsatz", Defaults())
	for _, k := range []string{"einsatzart", "beginn", "ende", "einsatzleiter", "ort"} {
		r.Data[k] = "test"
	}
	r.Data["anwesendZusatz"] = []string{" Test "}
	if m := r.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	r = New("uebung", Defaults())
	r.Data["thema"] = "Übung"
	r.Data["leiter"] = []string{"Test"}
	if len(r.Missing()) != 0 {
		t.Fatal(r.Missing())
	}
}

func TestNeutralDefaults(t *testing.T) {
	s := Defaults()
	if s.FeuerwehrName != "" || s.StandardOrt != "" || s.Ersteller != "" || len(s.Aktive) != 0 || len(s.Jugend) != 0 || len(s.Fahrzeuge) != 0 {
		t.Fatal("default settings must be empty")
	}
}

func TestReportPinsTemplateAndKeepsNameSnapshot(t *testing.T) {
	ref := TemplateRef{ID: "org.example.neutral", Version: "1.2.3", Digest: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Name: "Neutraler Bericht"}
	r := NewTemplate(ref, Data{"subject": "Probe"})
	if r.Template != ref || r.Type != "org.example.neutral" || r.Title() != "Probe" {
		t.Fatalf("template pin missing: %#v", r)
	}
	if !strings.Contains(r.Filename(), "Neutraler_Bericht") {
		t.Fatalf("template filename does not use snapshot: %s", r.Filename())
	}
}
