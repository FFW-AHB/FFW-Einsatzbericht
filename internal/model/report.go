package model

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Data map[string]any

func (d Data) String(k string) string { v, _ := d[k].(string); return v }
func (d Data) Bool(k string) bool     { v, _ := d[k].(bool); return v }
func (d Data) Map(k string) Data {
	if v, ok := d[k].(Data); ok {
		return v
	}
	if v, ok := d[k].(map[string]any); ok {
		return Data(v)
	}
	v := Data{}
	d[k] = v
	return v
}
func (d Data) List(k string) []string {
	if v, ok := d[k].([]string); ok {
		return v
	}
	out := []string{}
	if v, ok := d[k].([]any); ok {
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
func (d Data) Rows(k string) []Data {
	if v, ok := d[k].([]Data); ok {
		return v
	}
	out := []Data{}
	if v, ok := d[k].([]any); ok {
		for _, x := range v {
			if m, ok := x.(map[string]any); ok {
				out = append(out, Data(m))
			}
		}
	}
	return out
}
func (d Data) Signature(k string) *Signature {
	if d[k] == nil {
		return nil
	}
	b, _ := json.Marshal(d[k])
	var s Signature
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

type Signature struct {
	Paths    []string `json:"paths"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	SignedAt string   `json:"signedAt"`
}
type Photo struct {
	ID           string `json:"id"`
	File         string `json:"file"`
	Caption      string `json:"caption"`
	QuarterTurns int    `json:"quarterTurns,omitempty"` // Clockwise, after source orientation.
}
type TemplateRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
	Name    string `json:"name"`
}
type Report struct {
	ID        string      `json:"id"`
	Type      string      `json:"type"`
	Template  TemplateRef `json:"template,omitempty"`
	Status    string      `json:"status"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
	Photos    []Photo     `json:"photos"`
	Data      Data        `json:"data"`
}
type Settings struct {
	FeuerwehrName        string   `json:"feuerwehrName"`
	PDFZertifikat        string   `json:"pdfZertifikat,omitempty"`
	PDFEncryptionEnabled *bool    `json:"pdfEncryptionEnabled,omitempty"`
	PDFSigningEnabled    *bool    `json:"pdfSigningEnabled,omitempty"`
	AdvancedInformation  *bool    `json:"advancedInformation,omitempty"`
	Ersteller            string   `json:"ersteller"`
	StandardOrt          string   `json:"standardOrt"`
	Aktive               []string `json:"aktive"`
	Jugend               []string `json:"jugend"`
	Fahrzeuge            []string `json:"fahrzeuge"`
}

func (s Settings) EncryptPDF() bool { return s.PDFEncryptionEnabled == nil || *s.PDFEncryptionEnabled }
func (s Settings) SignPDF() bool    { return s.PDFSigningEnabled == nil || *s.PDFSigningEnabled }

func Defaults() Settings {
	return Settings{StandardOrt: "", Aktive: []string{}, Jugend: []string{}, Fahrzeuge: []string{}}
}

type TypeInfo struct{ Key, Title, Short, Description string }

var Types = []TypeInfo{{"einsatz", "Einsatzbericht", "Einsatz", "Einsatzdaten, Bericht, Material, Anwesenheit"}, {"sicherheitswache", "Sicherheitswache", "Sicherheitswache", "Checkliste und Bericht mit Unterschriften"}, {"uebung", "Übungsdokumentation", "Übung", "Thema, Übungsleiter, Inhalte, UVV"}}

func Info(t string) TypeInfo {
	for _, i := range Types {
		if i.Key == t {
			return i
		}
	}
	return TypeInfo{Key: t, Title: t}
}
func ID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return fmt.Sprintf("%x", b)
}
func Stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func Today() string { return time.Now().Format("2006-01-02") }
func Date(s string) string {
	if t, e := time.Parse("2006-01-02", s); e == nil {
		return t.Format("02.01.2006")
	}
	return s
}
func Clean(s []string) []string {
	out := []string{}
	for _, v := range s {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
func New(t string, s Settings) *Report {
	d := Data{"datum": Today()}
	fields := func(keys string) {
		for _, k := range strings.Fields(keys) {
			d[k] = ""
		}
	}
	maps := func(keys string) {
		for _, k := range strings.Fields(keys) {
			d[k] = Data{}
		}
	}
	lists := func(keys string) {
		for _, k := range strings.Fields(keys) {
			d[k] = []string{}
		}
	}
	switch t {
	case "einsatz":
		fields("einsatzart haftungsschein beginn ende sondersignal einsatzleiter ort lage massnahmen schluss sonstigeBeteiligte fahrzeugeSonstiges brandobjekt ausbreitung brandgut sonstigeStellen")
		maps("wasser rettung geraete stellen")
		lists("fahrzeuge anwesend anwesendZusatz andereFeuerwehren")
		d["beteiligte"] = []string{""}
		d["intern"] = Data{"einsatznummer": "", "zenBericht": "", "mpFeuer": "", "nachbearbeiter": s.Ersteller, "datumBericht": Today()}
	case "sicherheitswache":
		fields("veranstaltungsort veranstaltung beginnVeranstaltung endeVeranstaltung dienstantritt dienstende schutzvorhangGeprueft schutzvorhangHerabgelassen vorkommnisseText weitereHinweise kontrolleVon kontrolleBis kontrolleName betreiberName")
		maps("checkliste eingesetzt vorkommnisse")
		d["ort"] = s.StandardOrt
		d["wachhabender"] = s.Ersteller
		rows := []Data{}
		for i := 0; i < 5; i++ {
			rows = append(rows, Data{"name": "", "zusatz": false, "vermerk": ""})
		}
		d["posten"] = rows
		d["unterschriften"] = Data{"kontrolle": nil, "wachhabender": nil, "betreiber": nil}
	case "uebung":
		fields("thema beginn ende beschreibung")
		d["leiter"] = []string{s.Ersteller}
		d["themen"] = []string{""}
		d["uvv"] = []string{""}
	}
	now := Stamp()
	return &Report{ID: ID(), Type: t, Status: "entwurf", CreatedAt: now, UpdatedAt: now, Photos: []Photo{}, Data: d}
}
func NewTemplate(ref TemplateRef, data Data) *Report {
	if data == nil {
		data = Data{}
	}
	now := Stamp()
	return &Report{ID: ID(), Type: ref.ID, Template: ref, Status: "entwurf", CreatedAt: now, UpdatedAt: now, Photos: []Photo{}, Data: data}
}
func (r *Report) Title() string {
	d := r.Data
	if r.Template.ID != "" && !strings.HasPrefix(r.Template.ID, "de.ffw.core.") {
		for _, key := range []string{"title", "subject", "thema", "veranstaltung", "ort"} {
			if s := strings.TrimSpace(d.String(key)); s != "" {
				return s
			}
		}
		if r.Template.Name != "" {
			return r.Template.Name
		}
	}
	switch r.Type {
	case "einsatz":
		a := []string{}
		for _, o := range EINSATZARTEN {
			if o.Key == d.String("einsatzart") {
				a = append(a, o.Label)
			}
		}
		if s := strings.TrimSpace(strings.Split(d.String("ort"), "\n")[0]); s != "" {
			a = append(a, s)
		}
		if len(a) > 0 {
			return strings.Join(a, " – ")
		}
		return "Einsatz ohne Angaben"
	case "sicherheitswache":
		for _, k := range []string{"veranstaltung", "veranstaltungsort"} {
			if s := strings.TrimSpace(d.String(k)); s != "" {
				return s
			}
		}
		return "Sicherheitswache ohne Titel"
	default:
		if s := strings.TrimSpace(d.String("thema")); s != "" {
			return s
		}
		return "Übung ohne Thema"
	}
}
func (r *Report) Missing() []string {
	out := []string{}
	d := r.Data
	check := func(k, l string) {
		if strings.TrimSpace(d.String(k)) == "" {
			out = append(out, l)
		}
	}
	switch r.Type {
	case "einsatz":
		check("einsatzart", "Einsatzart")
		check("datum", "Datum")
		check("beginn", "Einsatzbeginn")
		check("ende", "Einsatzende")
		check("einsatzleiter", "Einsatzleiter")
		check("ort", "Ort")
		if len(d.List("anwesend"))+len(Clean(d.List("anwesendZusatz"))) == 0 {
			out = append(out, "Anwesenheitsliste")
		}
	case "sicherheitswache":
		check("datum", "Datum")
		check("veranstaltung", "Veranstaltung")
		check("wachhabender", "Wachhabender")
		for _, p := range []Option{{"wachhabender", "Unterschrift Wachhabender"}, {"betreiber", "Unterschrift Betreiber/Veranstalter"}} {
			if d.Map("unterschriften").Signature(p.Key) == nil {
				out = append(out, p.Label)
			}
		}
	case "uebung":
		check("thema", "Thema")
		check("datum", "Datum")
		if len(Clean(d.List("leiter"))) == 0 {
			out = append(out, "Übungsleiter")
		}
	}
	return out
}
func (r *Report) Filename() string {
	tr := strings.NewReplacer("Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
	title := strings.Trim(regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(tr.Replace(r.Title()), "_"), "_")
	if len(title) > 40 {
		title = title[:40]
	}
	d := r.Data.String("datum")
	if d == "" {
		d = Today()
	}
	if _, e := time.Parse("2006-01-02", d); e != nil {
		d = Today()
	}
	if title != "" {
		title = "_" + title
	}
	name := Info(r.Type).Title
	if r.Template.Name != "" {
		name = r.Template.Name
	}
	name = strings.Trim(regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(tr.Replace(name), "_"), "_")
	return name + "_" + d + title + ".pdf"
}
