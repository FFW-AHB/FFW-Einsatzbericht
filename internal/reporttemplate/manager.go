// Package reporttemplate validates, installs and manages offline report templates.
package reporttemplate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"ffw-einsatzbericht/internal/model"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	maxEntries   = 256
	maxFileSize  = 2 << 20
	maxTotalSize = 8 << 20
	maxRatio     = 100
)

type Ref struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

func (r Ref) Key() string          { return r.ID + "@" + r.Version }
func (r Ref) ImmutableKey() string { return r.ID + "@" + r.Version + "@" + r.Digest }

type Template struct {
	ID           string                       `json:"id"`
	Version      string                       `json:"version"`
	Digest       string                       `json:"digest"`
	Name         string                       `json:"name"`
	Description  string                       `json:"description,omitempty"`
	Core         bool                         `json:"core"`
	Active       bool                         `json:"active"`
	Historical   bool                         `json:"historical,omitempty"`
	Order        int                          `json:"order"`
	LegacyType   string                       `json:"legacyType,omitempty"`
	IconAsset    string                       `json:"iconAsset,omitempty"`
	Schema       Schema                       `json:"schema"`
	FormHTML     string                       `json:"formHTML,omitempty"`
	FormCSS      string                       `json:"formCSS,omitempty"`
	Validation   Validation                   `json:"validation"`
	PDF          PDFSpec                      `json:"pdf"`
	Mapping      Mapping                      `json:"mapping"`
	Translations map[string]map[string]string `json:"translations,omitempty"`
	Assets       map[string][]byte            `json:"assets,omitempty"`
}

func (t Template) Ref() Ref { return Ref{t.ID, t.Version, t.Digest} }

type Manifest struct {
	FormatVersion int                `json:"formatVersion"`
	Templates     []ManifestTemplate `json:"templates"`
}
type ManifestTemplate struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	Digest      string `json:"digest"`
}
type Presentation struct {
	IconAsset string `json:"iconAsset,omitempty"`
}
type Schema struct {
	Pages  []Page  `json:"pages"`
	Fields []Field `json:"fields"`
}
type Page struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Groups []Group `json:"groups"`
}
type Group struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Layout      string     `json:"layout,omitempty"`
	VisibleWhen *Condition `json:"visibleWhen,omitempty"`
}
type Field struct {
	Path          string     `json:"path"`
	Type          string     `json:"type"`
	Label         string     `json:"label"`
	Page          string     `json:"page"`
	Group         string     `json:"group"`
	Default       any        `json:"default,omitempty"`
	Required      bool       `json:"required,omitempty"`
	Pattern       string     `json:"pattern,omitempty"`
	MinLength     *int       `json:"minlength,omitempty"`
	MaxLength     *int       `json:"maxlength,omitempty"`
	Min           *float64   `json:"min,omitempty"`
	Max           *float64   `json:"max,omitempty"`
	Step          *float64   `json:"step,omitempty"`
	Options       []Option   `json:"options,omitempty"`
	Message       string     `json:"message,omitempty"`
	Severity      string     `json:"severity,omitempty"`
	Timing        string     `json:"timing,omitempty"`
	VisibleWhen   *Condition `json:"visibleWhen,omitempty"`
	RequiredWhen  *Condition `json:"requiredWhen,omitempty"`
	Source        string     `json:"source,omitempty"`
	DefaultSource string     `json:"defaultSource,omitempty"`
	RowFields     []RowField `json:"rowFields,omitempty"`
	Helpers       []string   `json:"helpers,omitempty"`
	Action        string     `json:"action,omitempty"`
	AddLabel      string     `json:"addLabel,omitempty"`
	Heading       string     `json:"heading,omitempty"`
	MinRows       *int       `json:"minRows,omitempty"`
}
type RowField struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	Required bool   `json:"required,omitempty"`
}
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type Condition struct {
	Path  string `json:"path"`
	Op    string `json:"op"`
	Value any    `json:"value,omitempty"`
}
type Validation struct {
	Rules []Rule `json:"rules"`
}
type Rule struct {
	Kind       string     `json:"kind"`
	Left       string     `json:"left"`
	LeftDate   string     `json:"leftDate,omitempty"`
	Op         string     `json:"op"`
	Right      string     `json:"right,omitempty"`
	RightDate  string     `json:"rightDate,omitempty"`
	RightValue any        `json:"rightValue,omitempty"`
	Message    string     `json:"message"`
	Severity   string     `json:"severity,omitempty"`
	Timing     string     `json:"timing,omitempty"`
	When       *Condition `json:"when,omitempty"`
}
type PDFSpec struct {
	Title             string     `json:"title"`
	SubtitlePath      string     `json:"subtitlePath,omitempty"`
	Subtitle          []PDFItem  `json:"subtitle,omitempty"`
	SubtitleSeparator string     `json:"subtitleSeparator,omitempty"`
	Footer            string     `json:"footer,omitempty"`
	FooterDatePath    string     `json:"footerDatePath,omitempty"`
	FooterStand       bool       `json:"footerStand,omitempty"`
	Blocks            []PDFBlock `json:"blocks"`
	LogoAsset         string     `json:"logoAsset,omitempty"`
}
type PDFBlock struct {
	Type         string      `json:"type"`
	Title        string      `json:"title,omitempty"`
	Path         string      `json:"path,omitempty"`
	Label        string      `json:"label,omitempty"`
	Columns      int         `json:"columns,omitempty"`
	Widths       []float64   `json:"widths,omitempty"`
	Items        []PDFItem   `json:"items,omitempty"`
	Fields       []PDFItem   `json:"fields,omitempty"`
	When         *Condition  `json:"when,omitempty"`
	KeepTogether bool        `json:"keepTogether,omitempty"`
	Header       []string    `json:"header,omitempty"`
	OmitEmpty    bool        `json:"omitEmpty,omitempty"`
	EmptyText    string      `json:"emptyText,omitempty"`
	Numbered     bool        `json:"numbered,omitempty"`
	FlagPath     string      `json:"flagPath,omitempty"`
	FlagSuffix   string      `json:"flagSuffix,omitempty"`
	WhenAny      []Condition `json:"whenAny,omitempty"`
}
type PDFItem struct {
	Label         string     `json:"label,omitempty"`
	Path          string     `json:"path,omitempty"`
	Value         string     `json:"value,omitempty"`
	Paths         []string   `json:"paths,omitempty"`
	Format        string     `json:"format,omitempty"`
	Separator     string     `json:"separator,omitempty"`
	Prefix        string     `json:"prefix,omitempty"`
	Suffix        string     `json:"suffix,omitempty"`
	When          *Condition `json:"when,omitempty"`
	NamePath      string     `json:"namePath,omitempty"`
	MetaPaths     []string   `json:"metaPaths,omitempty"`
	PreserveEmpty bool       `json:"preserveEmpty,omitempty"`
}
type Mapping struct {
	Computed map[string]Computed `json:"computed,omitempty"`
}
type Computed struct {
	Op        string   `json:"op"`
	Paths     []string `json:"paths"`
	Separator string   `json:"separator,omitempty"`
}

type state struct {
	Templates []*Template `json:"templates"`
	Deleted   []Ref       `json:"deleted,omitempty"`
}
type Manager struct {
	root        string
	templates   []*Template
	currentCore map[string]Ref
	legacyCore  map[string]Ref
	deleted     map[string]Ref
	persistFn   func(string, []byte) error
}

func Open(root string) (*Manager, error) {
	if root == "" {
		return nil, errors.New("Template-Verzeichnis fehlt")
	}
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0700); err != nil {
		return nil, err
	}
	builtins := coreTemplates()
	m := &Manager{root: root, templates: builtins, currentCore: map[string]Ref{}, legacyCore: map[string]Ref{}, deleted: map[string]Ref{}, persistFn: atomic}
	for _, core := range builtins {
		if core.Version == currentCoreVersion {
			m.currentCore[core.LegacyType] = core.Ref()
		} else if core.Version == "1.0.0" {
			m.legacyCore[core.LegacyType] = core.Ref()
		}
	}
	b, err := os.ReadFile(m.statePath())
	if os.IsNotExist(err) {
		if err = m.persist(); err != nil {
			return nil, err
		}
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	var saved state
	if err = json.Unmarshal(b, &saved); err != nil {
		return nil, fmt.Errorf("Template-Index: %w", err)
	}
	for _, ref := range saved.Deleted {
		if !idRE.MatchString(ref.ID) || !semverRE.MatchString(ref.Version) || !digestRE.MatchString(ref.Digest) {
			return nil, errors.New("Template-Index enthält ungültigen Löschvermerk")
		}
		if _, exists := m.deleted[ref.Key()]; exists {
			return nil, fmt.Errorf("Doppelter Löschvermerk %s", ref.Key())
		}
		m.deleted[ref.Key()] = ref
	}
	cores := map[string]*Template{}
	legacyPreferences := map[string]*Template{}
	seenIdentities := map[string]bool{}
	for _, c := range m.templates {
		cores[c.Ref().ImmutableKey()] = c
	}
	m.templates = nil
	for _, v := range saved.Templates {
		if v == nil {
			return nil, errors.New("Template-Index enthält leeren Eintrag")
		}
		if seenIdentities[v.Ref().ImmutableKey()] {
			return nil, fmt.Errorf("Doppelte immutable Template-Identität %s", v.Ref().ImmutableKey())
		}
		seenIdentities[v.Ref().ImmutableKey()] = true
		if _, deleted := m.deleted[v.Ref().Key()]; deleted {
			return nil, fmt.Errorf("Template %s ist zugleich installiert und gelöscht", v.Ref().Key())
		}
		if !idRE.MatchString(v.ID) || !semverRE.MatchString(v.Version) || !digestRE.MatchString(v.Digest) {
			return nil, fmt.Errorf("Gespeichertes Template %q hat ungültige Identität", v.Name)
		}
		if err := validateTemplate(v); err != nil {
			return nil, fmt.Errorf("Gespeichertes Template %s: %w", v.Ref().ImmutableKey(), err)
		}
		if v.Core && v.Digest != coreDefinitionDigest(v) && !validLegacyCoreDefinition(v, builtins) {
			return nil, fmt.Errorf("Gespeichertes Core-Template %s hat einen ungültigen Digest", v.Ref().ImmutableKey())
		}
		if c := cores[v.Ref().ImmutableKey()]; c != nil {
			if c.Ref() == m.legacyCore[c.LegacyType] {
				legacyPreferences[c.LegacyType] = v
			}
			c.Active = v.Active && c.Ref() == m.currentCore[c.LegacyType]
			c.Order = v.Order
			m.templates = append(m.templates, c)
			delete(cores, v.Ref().ImmutableKey())
			continue
		}
		if v.Core {
			v.Active = false
		}
		m.templates = append(m.templates, v)
	}
	for _, c := range builtins {
		if cores[c.Ref().ImmutableKey()] != nil {
			if previous := legacyPreferences[c.LegacyType]; c.Ref() == m.currentCore[c.LegacyType] && previous != nil {
				c.Active, c.Order = previous.Active, previous.Order
			}
			m.templates = append(m.templates, c)
		}
	}
	m.normalize()
	if err = m.persist(); err != nil {
		return nil, err
	}
	return m, nil
}
func (m *Manager) statePath() string { return filepath.Join(m.root, "templates", "index.json") }
func (m *Manager) persist() error {
	deleted := make([]Ref, 0, len(m.deleted))
	for _, ref := range m.deleted {
		deleted = append(deleted, ref)
	}
	sort.Slice(deleted, func(i, j int) bool { return deleted[i].ImmutableKey() < deleted[j].ImmutableKey() })
	b, e := json.MarshalIndent(state{Templates: m.templates, Deleted: deleted}, "", "  ")
	if e != nil {
		return e
	}
	return m.persistFn(m.statePath(), b)
}
func atomic(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".template-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return replaceAtomic(n, p)
}
func (m *Manager) normalize() {
	sort.SliceStable(m.templates, func(i, j int) bool { return m.templates[i].Order < m.templates[j].Order })
	for i, t := range m.templates {
		t.Order = i
	}
}
func (m *Manager) List() []Template {
	m.normalize()
	out := make([]Template, len(m.templates))
	for i, t := range m.templates {
		out[i] = *t
		out[i].Historical = t.Core && t.Ref() != m.currentCore[t.LegacyType]
	}
	return out
}
func (m *Manager) Resolve(ref Ref) *Template {
	for _, t := range m.templates {
		if t.ID == ref.ID && t.Version == ref.Version && t.Digest == ref.Digest {
			return t
		}
	}
	return nil
}
func (m *Manager) ResolveVersion(id, version string) *Template {
	for _, t := range m.templates {
		if t.ID == id && t.Version == version {
			return t
		}
	}
	return nil
}
func (m *Manager) Core(legacyType string) *Template {
	return m.Resolve(m.currentCore[legacyType])
}

// LegacyCore provides the exact 1.0.0 renderer for reports stored without a template reference.
func (m *Manager) LegacyCore(legacyType string) *Template {
	return m.Resolve(m.legacyCore[legacyType])
}

func (m *Manager) SetActive(ref Ref, v bool) error {
	t := m.Resolve(ref)
	if t == nil {
		return errors.New("Template nicht gefunden")
	}
	if v && t.Core && t.Ref() != m.currentCore[t.LegacyType] {
		return errors.New("Historische Core-Vorlagen sind nur für bestehende Berichte verfügbar")
	}
	old := t.Active
	t.Active = v
	if err := m.persist(); err != nil {
		t.Active = old
		return err
	}
	return nil
}
func (m *Manager) Move(ref Ref, delta int) error {
	t := m.Resolve(ref)
	if t == nil {
		return errors.New("Template nicht gefunden")
	}
	m.normalize()
	before := append([]*Template(nil), m.templates...)
	from := t.Order
	// Clamp the offset before adding it; RPC callers can supply any int.
	to := from + max(-from, min(delta, len(m.templates)-1-from))
	if from == to {
		return nil
	}
	x := m.templates[from]
	m.templates = append(m.templates[:from], m.templates[from+1:]...)
	m.templates = append(m.templates, nil)
	copy(m.templates[to+1:], m.templates[to:])
	m.templates[to] = x
	for i, item := range m.templates {
		item.Order = i
	}
	if err := m.persist(); err != nil {
		m.templates = before
		for i, item := range m.templates {
			item.Order = i
		}
		return err
	}
	return nil
}
func (m *Manager) Delete(ref Ref) error {
	t := m.Resolve(ref)
	if t == nil {
		return errors.New("Template nicht gefunden")
	}
	if t.Core {
		return errors.New("Core-Template kann nicht gelöscht werden")
	}
	before := append([]*Template(nil), m.templates...)
	for i, x := range m.templates {
		if x == t {
			m.templates = append(m.templates[:i], m.templates[i+1:]...)
			break
		}
	}
	m.deleted[ref.Key()] = ref
	m.normalize()
	if err := m.persist(); err != nil {
		m.templates = before
		delete(m.deleted, ref.Key())
		for i, item := range m.templates {
			item.Order = i
		}
		return err
	}
	return nil
}

func (m *Manager) Import(data []byte) ([]Template, error) {
	files, err := readArchive(data)
	if err != nil {
		return nil, err
	}
	manifestRaw, ok := files["manifest.json"]
	if !ok {
		return nil, errors.New("manifest.json fehlt")
	}
	var man Manifest
	if err = json.Unmarshal(manifestRaw, &man); err != nil {
		return nil, fmt.Errorf("Manifest ungültig: %w", err)
	}
	if man.FormatVersion != 1 || len(man.Templates) == 0 || len(man.Templates) > 64 {
		return nil, errors.New("Manifest-Format oder Template-Anzahl ungültig")
	}
	seen := map[string]bool{}
	seenPaths := map[string]bool{}
	usedFiles := map[string]bool{"manifest.json": true}
	pending := []*Template{}
	restored := map[string]Ref{}
	for _, entry := range man.Templates {
		if err = validateManifestEntry(entry); err != nil {
			return nil, err
		}
		key := entry.ID + "@" + entry.Version
		if seen[key] {
			return nil, fmt.Errorf("Template %s doppelt", key)
		}
		seen[key] = true
		if seenPaths[entry.Path] {
			return nil, fmt.Errorf("Template-Pfad %s doppelt", entry.Path)
		}
		seenPaths[entry.Path] = true
		prefix := entry.Path + "/"
		parts := map[string][]byte{}
		for n, b := range files {
			if strings.HasPrefix(n, prefix) {
				parts[strings.TrimPrefix(n, prefix)] = b
				usedFiles[n] = true
			}
		}
		t, parseErr := parseTemplate(entry, parts)
		if parseErr != nil {
			return nil, fmt.Errorf("%s: %w", key, parseErr)
		}
		if deleted, exists := m.deleted[t.Ref().Key()]; exists {
			if deleted.Digest != t.Digest {
				return nil, fmt.Errorf("Konflikt: %s %s wurde mit anderem Digest gelöscht", t.ID, t.Version)
			}
			restored[t.Ref().Key()] = deleted
		}
		if old := m.ResolveVersion(t.ID, t.Version); old != nil {
			if old.Digest != t.Digest {
				return nil, fmt.Errorf("Konflikt: %s %s ist mit anderem Digest installiert", t.ID, t.Version)
			}
			continue
		}
		pending = append(pending, t)
	}
	for name := range files {
		if !usedFiles[name] {
			return nil, fmt.Errorf("Nicht im Manifest zugeordnete Datei %q", name)
		}
	}
	start := len(m.templates)
	for key := range restored {
		delete(m.deleted, key)
	}
	for i, t := range pending {
		t.Order = start + i
		m.templates = append(m.templates, t)
	}
	if len(pending) > 0 || len(restored) > 0 {
		if err = m.persist(); err != nil {
			m.templates = m.templates[:start]
			for key, ref := range restored {
				m.deleted[key] = ref
			}
			return nil, err
		}
	}
	out := make([]Template, len(pending))
	for i, t := range pending {
		out[i] = *t
	}
	return out, nil
}

func readArchive(data []byte) (map[string][]byte, error) {
	if len(data) == 0 || len(data) > 16<<20 {
		return nil, errors.New("Template-Archiv ist leer oder zu groß")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("Template-Archiv ungültig: %w", err)
	}
	if len(zr.File) == 0 || len(zr.File) > maxEntries {
		return nil, errors.New("Unzulässige Anzahl Archiveinträge")
	}
	out := map[string][]byte{}
	seen := map[string]bool{}
	total := uint64(0)
	for _, f := range zr.File {
		n := f.Name
		if n == "" || strings.Contains(n, "\\") || strings.HasPrefix(n, "/") || path.Clean(n) != n || strings.HasPrefix(n, "../") || n == ".." {
			return nil, fmt.Errorf("Unsicherer Archivpfad %q", n)
		}
		if seen[n] {
			return nil, fmt.Errorf("Doppelter Archiveintrag %q", n)
		}
		seen[n] = true
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			return nil, fmt.Errorf("Unzulässiger Archiveintrag %q", n)
		}
		if mode.IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxFileSize {
			return nil, fmt.Errorf("Archiveintrag %q ist zu groß", n)
		}
		total += f.UncompressedSize64
		if total > maxTotalSize {
			return nil, errors.New("Entpackte Template-Daten sind zu groß")
		}
		if f.CompressedSize64 == 0 && f.UncompressedSize64 > 0 {
			return nil, errors.New("Verdächtiges Kompressionsverhältnis")
		}
		if f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > maxRatio {
			return nil, errors.New("Verdächtiges Kompressionsverhältnis")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(r, maxFileSize+1))
		ce := r.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			return nil, e
		}
		if len(b) > maxFileSize {
			return nil, errors.New("Archiveintrag ist zu groß")
		}
		out[n] = b
	}
	return out, nil
}

var idRE = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[.-][a-z0-9]+){2,}$`)
var semverRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
var digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func semverHasLeadingZeroPrerelease(version string) bool {
	main := strings.SplitN(version, "+", 2)[0]
	parts := strings.SplitN(main, "-", 2)
	if len(parts) != 2 {
		return false
	}
	for _, identifier := range strings.Split(parts[1], ".") {
		if len(identifier) > 1 && identifier[0] == '0' {
			if _, err := strconv.ParseUint(identifier, 10, 64); err == nil {
				return true
			}
		}
	}
	return false
}

func validateManifestEntry(e ManifestTemplate) error {
	if !idRE.MatchString(e.ID) {
		return errors.New("Stabile Template-ID ungültig")
	}
	if !semverRE.MatchString(e.Version) || semverHasLeadingZeroPrerelease(e.Version) {
		return errors.New("Semantische Version ungültig")
	}
	if strings.TrimSpace(e.Name) == "" || len(e.Name) > 100 {
		return errors.New("Template-Name ungültig")
	}
	if !digestRE.MatchString(e.Digest) {
		return errors.New("Template-Digest ungültig")
	}
	if e.Path == "" || path.Clean(e.Path) != e.Path || strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, "\\") || strings.HasPrefix(e.Path, "../") {
		return errors.New("Template-Pfad ungültig")
	}
	return nil
}

func parseTemplate(e ManifestTemplate, files map[string][]byte) (*Template, error) {
	allowed := map[string]bool{"schema.json": true, "form.html": true, "form.css": true, "validation.json": true, "pdf.json": true, "mapping.json": true, "presentation.json": true}
	for n, content := range files {
		if allowed[n] {
			continue
		}
		if regexp.MustCompile(`^translations/[A-Za-z0-9_-]+\.json$`).MatchString(n) {
			var translated map[string]string
			if err := decodeStrict(content, &translated); err != nil {
				return nil, fmt.Errorf("Übersetzung %q ungültig: %w", n, err)
			}
			continue
		}
		if regexp.MustCompile(`^assets/[A-Za-z0-9_-]+\.(?:png|jpg|jpeg)$`).MatchString(strings.ToLower(n)) {
			if err := validateAssetImage(n, content); err != nil {
				return nil, err
			}
			continue
		}
		return nil, fmt.Errorf("nicht unterstützte Datei %q", n)
	}
	for _, n := range []string{"schema.json", "form.html", "form.css", "validation.json", "pdf.json"} {
		if _, ok := files[n]; !ok {
			return nil, fmt.Errorf("%s fehlt", n)
		}
	}
	if got := "sha256:" + digestParts(files); got != e.Digest {
		return nil, fmt.Errorf("Digest stimmt nicht: %s", got)
	}
	t := &Template{ID: e.ID, Version: e.Version, Digest: e.Digest, Name: strings.TrimSpace(e.Name), Description: strings.TrimSpace(e.Description), FormHTML: string(files["form.html"]), FormCSS: string(files["form.css"]), Translations: map[string]map[string]string{}, Assets: map[string][]byte{}}
	for name, content := range files {
		if strings.HasPrefix(name, "translations/") {
			var catalog map[string]string
			if err := decodeStrict(content, &catalog); err != nil {
				return nil, err
			}
			locale := strings.TrimSuffix(strings.TrimPrefix(name, "translations/"), ".json")
			t.Translations[locale] = catalog
		}
		if strings.HasPrefix(name, "assets/") {
			t.Assets[strings.TrimPrefix(name, "assets/")] = append([]byte(nil), content...)
		}
	}
	if err := decodeStrict(files["schema.json"], &t.Schema); err != nil {
		return nil, fmt.Errorf("schema.json: %w", err)
	}
	if err := decodeStrict(files["validation.json"], &t.Validation); err != nil {
		return nil, fmt.Errorf("validation.json: %w", err)
	}
	if err := decodeStrict(files["pdf.json"], &t.PDF); err != nil {
		return nil, fmt.Errorf("pdf.json: %w", err)
	}
	if b := files["mapping.json"]; len(b) > 0 {
		if err := decodeStrict(b, &t.Mapping); err != nil {
			return nil, fmt.Errorf("mapping.json: %w", err)
		}
	}
	if b, ok := files["presentation.json"]; ok {
		var presentation Presentation
		if err := decodeStrict(b, &presentation); err != nil {
			return nil, fmt.Errorf("presentation.json: %w", err)
		}
		if presentation.IconAsset == "" {
			return nil, errors.New("presentation.json: Icon-Asset fehlt")
		}
		t.IconAsset = presentation.IconAsset
	}
	if err := validateTemplate(t); err != nil {
		return nil, err
	}
	return t, nil
}

func validateAssetImage(name string, content []byte) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("lokales Bild %q ungültig: %w", name, err)
	}
	ext := strings.ToLower(path.Ext(name))
	if (ext == ".png" && format != "png") || ((ext == ".jpg" || ext == ".jpeg") && format != "jpeg") {
		return fmt.Errorf("lokales Bild %q passt nicht zur Dateiendung", name)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return fmt.Errorf("lokales Bild %q überschreitet die Bildgrenzen", name)
	}
	if _, decodedFormat, err := image.Decode(bytes.NewReader(content)); err != nil {
		return fmt.Errorf("lokales Bild %q ist beschädigt: %w", name, err)
	} else if decodedFormat != format {
		return fmt.Errorf("lokales Bild %q hat widersprüchliche Bilddaten", name)
	}
	return nil
}
func decodeStrict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return errors.New("zusätzliche JSON-Daten")
	}
	return nil
}
func digestParts(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s\x00%d\x00", n, len(files[n]))
		h.Write(files[n])
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func validateTemplate(t *Template) error {
	for name, content := range t.Assets {
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+\.(?:png|jpg|jpeg)$`).MatchString(strings.ToLower(name)) {
			return fmt.Errorf("Asset-Name %q ungültig", name)
		}
		if err := validateAssetImage(name, content); err != nil {
			return err
		}
	}
	if t.IconAsset != "" {
		if _, ok := t.Assets[t.IconAsset]; !ok {
			return fmt.Errorf("Icon-Asset %q fehlt", t.IconAsset)
		}
	}
	if err := validateMarkup(t.FormHTML, t.FormCSS); err != nil {
		return err
	}
	pages, groups, paths := map[string]bool{}, map[string]bool{}, map[string]bool{}
	fields := map[string]Field{}
	for _, p := range t.Schema.Pages {
		if !token(p.ID) || pages[p.ID] {
			return errors.New("Seiten-ID ungültig oder doppelt")
		}
		pages[p.ID] = true
		for _, g := range p.Groups {
			if !token(g.ID) || groups[p.ID+"/"+g.ID] {
				return errors.New("Gruppen-ID ungültig oder doppelt")
			}
			if g.Layout != "" && g.Layout != "grid" && g.Layout != "flex" && g.Layout != "stack" {
				return errors.New("Gruppenlayout ungültig")
			}
			groups[p.ID+"/"+g.ID] = true
			if err := validateCondition(g.VisibleWhen, nil); err != nil {
				return err
			}
		}
	}
	if len(pages) == 0 || len(t.Schema.Fields) == 0 {
		return errors.New("Template benötigt Seiten und Felder")
	}
	for _, f := range t.Schema.Fields {
		if !dataPath(f.Path) || paths[f.Path] {
			return fmt.Errorf("Datenbindung %q ungültig oder doppelt", f.Path)
		}
		paths[f.Path] = true
		fields[f.Path] = f
	}
	for _, p := range t.Schema.Pages {
		for _, g := range p.Groups {
			if err := validateTypedCondition(g.VisibleWhen, fields); err != nil {
				return err
			}
		}
	}
	for _, f := range t.Schema.Fields {
		if !pages[f.Page] || !groups[f.Page+"/"+f.Group] {
			return fmt.Errorf("Feld %s verweist auf unbekannte Seite/Gruppe", f.Path)
		}
		if !map[string]bool{"text": true, "textarea": true, "number": true, "stepper": true, "date": true, "time": true, "checkbox": true, "select": true, "list": true, "multi": true, "attendance": true, "repeater": true, "signature": true, "photo": true}[f.Type] {
			return fmt.Errorf("Feldtyp %q nicht unterstützt", f.Type)
		}
		if f.Source != "" && f.Source != "settings.fahrzeuge" && f.Source != "settings.persons" {
			return fmt.Errorf("Datenquelle %q nicht unterstützt", f.Source)
		}
		if f.DefaultSource != "" && f.DefaultSource != "today" && f.DefaultSource != "settings.ersteller" && f.DefaultSource != "settings.standardOrt" {
			return fmt.Errorf("Defaultquelle %q nicht unterstützt", f.DefaultSource)
		}
		for _, helper := range f.Helpers {
			if !map[string]bool{"locationPrompt": true, "lagePrompt": true, "measuresPrompt": true, "closingPrompt": true, "attendance": true, "checklistProgress": true, "incidentInstructions": true, "postenWarning": true, "usedItemsPrompt": true}[helper] {
				return fmt.Errorf("UI-Hilfe %q nicht unterstützt", helper)
			}
		}
		if f.Action != "" && f.Action != "insertLocation" {
			return fmt.Errorf("UI-Aktion %q nicht unterstützt", f.Action)
		}
		if len(f.AddLabel) > 80 || len(f.Heading) > 120 {
			return errors.New("UI-Beschriftung zu lang")
		}
		if f.Type == "repeater" {
			if len(f.RowFields) == 0 {
				return errors.New("Repeater benötigt rowFields")
			}
			if f.MinRows != nil && *f.MinRows < 0 {
				return errors.New("minRows darf nicht negativ sein")
			}
			seenRows := map[string]bool{}
			for _, row := range f.RowFields {
				if !dataPath(row.Path) || seenRows[row.Path] || !map[string]bool{"text": true, "textarea": true, "checkbox": true, "number": true, "date": true, "time": true}[row.Type] {
					return errors.New("Repeater-Zeilenschema ungültig")
				}
				seenRows[row.Path] = true
			}
		}
		if f.Type != "repeater" && f.MinRows != nil {
			return errors.New("minRows ist nur für Repeater erlaubt")
		}
		if f.Type == "select" {
			if len(f.Options) == 0 {
				return errors.New("Select benötigt Optionen")
			}
			seenOptions := map[string]bool{}
			for _, option := range f.Options {
				if option.Value == "" || seenOptions[option.Value] {
					return errors.New("Select-Option ungültig oder doppelt")
				}
				seenOptions[option.Value] = true
			}
		}
		if err := validateDefault(f); err != nil {
			return fmt.Errorf("Default für %s: %w", f.Path, err)
		}
		if shape := runtimeShapeErrors(f, f.Default); len(shape) > 0 {
			return fmt.Errorf("Default für %s: %s", f.Path, shape[0])
		}
		if f.Type == "photo" && f.Path != "photos" {
			return errors.New("Foto-Widget muss an photos gebunden sein")
		}
		if f.Severity != "" && f.Severity != "error" && f.Severity != "warning" {
			return errors.New("Feld-Schweregrad ungültig")
		}
		if f.Timing != "" && f.Timing != "change" && f.Timing != "blur" && f.Timing != "submit" {
			return errors.New("Feld-Validierungszeitpunkt ungültig")
		}
		if f.Pattern != "" {
			if err := safePattern(f.Pattern); err != nil {
				return fmt.Errorf("Regex für %s: %w", f.Path, err)
			}
		}
		if f.MinLength != nil && f.MaxLength != nil && *f.MinLength > *f.MaxLength {
			return errors.New("minlength größer maxlength")
		}
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			return errors.New("min größer max")
		}
		if f.Step != nil && *f.Step <= 0 {
			return errors.New("step muss positiv sein")
		}
		if err := validateTypedCondition(f.VisibleWhen, fields); err != nil {
			return err
		}
		if err := validateTypedCondition(f.RequiredWhen, fields); err != nil {
			return err
		}
	}
	if err := validateHTMLStructure(t.FormHTML, t.Schema, t.Assets); err != nil {
		return err
	}
	for _, r := range t.Validation.Rules {
		if err := validateTypedCondition(r.When, fields); err != nil {
			return err
		}
		if !paths[r.Left] {
			return fmt.Errorf("Validierungsbindung %q unbekannt", r.Left)
		}
		if r.Right != "" && !paths[r.Right] {
			return fmt.Errorf("Validierungsbindung %q unbekannt", r.Right)
		}
		if !scalarField(fields[r.Left]) || (r.Right != "" && !scalarField(fields[r.Right])) {
			return errors.New("Validierungsregeln dürfen nur skalare Felder vergleichen")
		}
		if r.Right == "" && !scalarLiteral(r.RightValue) {
			return errors.New("Validierungswert muss skalar sein")
		}
		switch r.Kind {
		case "compare":
			if r.LeftDate != "" || r.RightDate != "" || !map[string]bool{"==": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true}[r.Op] {
				return errors.New("Validierungsoperator oder Datumsbindung ungültig")
			}
			if strings.ContainsAny(r.Op, "<>") && (!numericField(fields[r.Left]) || (r.Right != "" && !numericField(fields[r.Right]))) {
				return errors.New("Ordnungsvergleiche erfordern Zahlenfelder")
			}
			if strings.ContainsAny(r.Op, "<>") && r.Right == "" {
				if _, ok := numericRepresentation(r.RightValue); !ok {
					return errors.New("Ordnungsvergleiche erfordern einen Zahlenwert")
				}
			}
		case "dateTimeOrder":
			if r.Op != ">=" || r.RightValue != nil || fields[r.Left].Type != "time" || fields[r.Right].Type != "time" || fields[r.LeftDate].Type != "date" || fields[r.RightDate].Type != "date" || strings.TrimSpace(r.Message) == "" {
				return errors.New("Datums-/Zeitvergleich benötigt zwei Datumsfelder, zwei Uhrzeitfelder, den Operator >= und eine Fehlermeldung")
			}
		default:
			return errors.New("Validierungsregel nicht unterstützt")
		}
		if r.Severity != "" && r.Severity != "error" && r.Severity != "warning" {
			return errors.New("Regel-Schweregrad ungültig")
		}
		if r.Timing != "" && r.Timing != "change" && r.Timing != "blur" && r.Timing != "submit" {
			return errors.New("Regel-Validierungszeitpunkt ungültig")
		}
	}
	for name, c := range t.Mapping.Computed {
		if !dataPath(name) {
			return errors.New("Mapping-Ziel ungültig")
		}
		switch c.Op {
		case "concat":
		case "dateRange", "dateTime", "dateTimeDuration":
			if err := validateDateMapping(c, fields); err != nil {
				return err
			}
		default:
			return errors.New("Mapping-Operation nicht unterstützt")
		}
		for _, p := range c.Paths {
			if !paths[p] {
				return fmt.Errorf("Mapping-Bindung %q unbekannt", p)
			}
		}
		paths[name] = true
	}
	if strings.TrimSpace(t.PDF.Title) == "" {
		return errors.New("PDF-Titel fehlt")
	}
	if t.PDF.LogoAsset != "" {
		if _, ok := t.Assets[t.PDF.LogoAsset]; !ok {
			return fmt.Errorf("PDF-logoAsset %q fehlt", t.PDF.LogoAsset)
		}
	}
	if t.PDF.SubtitlePath != "" && !paths[t.PDF.SubtitlePath] {
		return errors.New("PDF-Untertitelbindung unbekannt")
	}
	if t.PDF.FooterDatePath != "" && !paths[t.PDF.FooterDatePath] {
		return errors.New("PDF-Fußzeilenbindung unbekannt")
	}
	for _, item := range t.PDF.Subtitle {
		if err := validateTypedCondition(item.When, fields); err != nil {
			return err
		}
		if err := validatePDFItem(item, paths, false); err != nil {
			return err
		}
	}
	for _, b := range t.PDF.Blocks {
		if err := validateTypedCondition(b.When, fields); err != nil {
			return err
		}
		for i := range b.WhenAny {
			if err := validateTypedCondition(&b.WhenAny[i], fields); err != nil {
				return err
			}
		}
		if !map[string]bool{"header": true, "footer": true, "section": true, "rows": true, "paragraph": true, "table": true, "repeater": true, "itemTable": true, "numberedList": true, "listSummary": true, "checkboxSummary": true, "checklist": true, "signatures": true, "photos": true, "pageBreak": true}[b.Type] {
			return fmt.Errorf("PDF-Blocktyp %q nicht unterstützt", b.Type)
		}
		if b.Path != "" && !paths[b.Path] && b.Type != "photos" && !(b.Type == "checklist" && hasPathPrefix(paths, b.Path+".")) {
			return fmt.Errorf("PDF-Bindung %q unbekannt", b.Path)
		}
		if b.FlagPath != "" && !dataPath(b.FlagPath) {
			return fmt.Errorf("Relative PDF-Bindung %q ungültig", b.FlagPath)
		}
		for _, i := range b.Items {
			relative := b.Type == "checklist" && b.Path != ""
			if !relative {
				if err := validateTypedCondition(i.When, fields); err != nil {
					return err
				}
			}
			if err := validatePDFItem(i, paths, relative); err != nil {
				return err
			}
		}
		for _, i := range b.Fields {
			if err := validatePDFItem(i, paths, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePDFItem(item PDFItem, paths map[string]bool, relative bool) error {
	if relative {
		if item.When != nil && (!dataPath(item.When.Path) || !map[string]bool{"eq": true, "ne": true, "truthy": true, "falsy": true}[item.When.Op] || !scalarLiteral(item.When.Value)) {
			return errors.New("Relative PDF-Bedingung ungültig")
		}
	} else if err := validateCondition(item.When, paths); err != nil {
		return err
	}
	allowedFormats := map[string]bool{"": true, "date": true, "time": true, "duration": true, "period": true, "dateRangeDuration": true, "endDuration": true, "checkedDetail": true, "curtain": true, "options": true, "list": true, "commaList": true, "yes": true, "count": true, "checked": true}
	if !allowedFormats[item.Format] {
		return fmt.Errorf("PDF-Format %q nicht unterstützt", item.Format)
	}
	if (item.Format == "checkedDetail" || item.Format == "endDuration") && len(item.Paths) != 2 {
		return fmt.Errorf("PDF-Format %q erwartet genau zwei Bindungen", item.Format)
	}
	if item.Format == "dateRangeDuration" && len(item.Paths) != 3 {
		return fmt.Errorf("PDF-Format %q erwartet genau drei Bindungen", item.Format)
	}
	all := append([]string{}, item.Paths...)
	all = append(all, item.MetaPaths...)
	if item.NamePath != "" {
		all = append(all, item.NamePath)
	}
	if item.Path != "" {
		all = append(all, item.Path)
	}
	for _, binding := range all {
		if relative {
			if !dataPath(binding) {
				return fmt.Errorf("Relative PDF-Bindung %q ungültig", binding)
			}
		} else if !paths[binding] {
			return fmt.Errorf("PDF-Bindung %q unbekannt", binding)
		}
	}
	return nil
}
func validateDefault(f Field) error {
	if f.Default == nil {
		return nil
	}
	switch f.Type {
	case "checkbox":
		if _, ok := f.Default.(bool); !ok {
			return errors.New("boolescher Wert erwartet")
		}
	case "number":
		if _, ok := f.Default.(float64); !ok {
			return errors.New("Zahl erwartet")
		}
	case "list", "multi", "attendance", "photo":
		if _, ok := f.Default.([]any); !ok {
			return errors.New("Liste erwartet")
		}
	case "repeater":
		rows, ok := f.Default.([]any)
		if !ok {
			return errors.New("Zeilenliste erwartet")
		}
		for _, raw := range rows {
			if _, ok := raw.(map[string]any); !ok {
				return errors.New("Repeater-Zeile muss ein Objekt sein")
			}
		}
	case "signature":
		if _, ok := f.Default.(map[string]any); !ok {
			return errors.New("Signaturobjekt erwartet")
		}
	default:
		if _, ok := f.Default.(string); !ok {
			return errors.New("Text erwartet")
		}
	}
	return nil
}
func token(s string) bool { return regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`).MatchString(s) }
func dataPath(s string) bool {
	return regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z][A-Za-z0-9_]*)*$`).MatchString(s)
}
func hasPathPrefix(paths map[string]bool, prefix string) bool {
	for path := range paths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
func validateCondition(c *Condition, known map[string]bool) error {
	if c == nil {
		return nil
	}
	if !dataPath(c.Path) {
		return errors.New("Bedingungsbindung ungültig")
	}
	if known != nil && !known[c.Path] {
		return fmt.Errorf("Bedingungsbindung %q unbekannt", c.Path)
	}
	if !map[string]bool{"eq": true, "ne": true, "truthy": true, "falsy": true, "gt": true, "gte": true, "lt": true, "lte": true, "contains": true}[c.Op] {
		return errors.New("Bedingungsoperator ungültig")
	}
	return nil
}

func scalarField(field Field) bool {
	return map[string]bool{"text": true, "textarea": true, "number": true, "stepper": true, "date": true, "time": true, "checkbox": true, "select": true}[field.Type]
}
func numericField(field Field) bool { return field.Type == "number" || field.Type == "stepper" }
func stringField(field Field) bool {
	return map[string]bool{"text": true, "textarea": true, "date": true, "time": true, "select": true}[field.Type]
}
func validateTypedCondition(c *Condition, fields map[string]Field) error {
	known := make(map[string]bool, len(fields))
	for path := range fields {
		known[path] = true
	}
	if err := validateCondition(c, known); err != nil || c == nil {
		return err
	}
	field := fields[c.Path]
	if !scalarField(field) {
		return fmt.Errorf("Bedingungsbindung %q ist nicht skalar", c.Path)
	}
	if c.Op == "truthy" || c.Op == "falsy" {
		if c.Value != nil {
			return errors.New("Wahrheitsbedingung darf keinen Vergleichswert enthalten")
		}
		return nil
	}
	if !scalarLiteral(c.Value) {
		return errors.New("Bedingungswert muss skalar sein")
	}
	if _, ok := c.Value.(string); c.Op == "contains" && (!stringField(field) || !ok) {
		return errors.New("contains erfordert ein Textfeld und einen Textwert")
	}
	if map[string]bool{"gt": true, "gte": true, "lt": true, "lte": true}[c.Op] {
		if !numericField(field) {
			return errors.New("Ordnungsbedingung erfordert ein Zahlenfeld")
		}
		if _, ok := numericRepresentation(c.Value); !ok {
			return errors.New("Ordnungsbedingung erfordert einen Zahlenwert")
		}
	}
	return nil
}

func scalarLiteral(value any) bool {
	switch value.(type) {
	case nil, string, bool, float64:
		return true
	default:
		return false
	}
}
func safePattern(s string) error {
	if len(s) > 256 {
		return errors.New("zu lang")
	}
	if strings.Contains(s, "(?") || strings.Contains(s, "[:") {
		return errors.New("nicht im portablen Regex-Subset")
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			continue
		}
		i++
		if i >= len(s) {
			return errors.New("unvollständiger Regex-Escape")
		}
		if !strings.ContainsRune(`dDsSwWbB.\\+*?()[]{}|^$-`, rune(s[i])) {
			return fmt.Errorf("Regex-Escape \\%c ist nicht portabel", s[i])
		}
	}
	inClass, escaped := false, false
	for i := 0; i < len(s); i++ {
		if escaped {
			escaped = false
			continue
		}
		if s[i] == '\\' {
			escaped = true
			continue
		}
		if s[i] == '[' {
			inClass = true
			continue
		}
		if s[i] == ']' {
			inClass = false
			continue
		}
		if inClass && s[i] == '-' {
			if i+1 < len(s) && s[i+1] == '-' {
				return errors.New("UnicodeSets-Mengenoperatoren sind nicht erlaubt")
			}
			if i == 0 || i+1 >= len(s) || s[i-1] == '[' || s[i+1] == ']' {
				return errors.New("Literale Bindestriche in Zeichenklassen müssen als \\- escaped werden")
			}
		}
		if inClass && strings.ContainsRune(`(){}|/&`, rune(s[i])) {
			return fmt.Errorf("Zeichen %q muss in UnicodeSets-Zeichenklassen escaped werden", s[i])
		}
		if inClass && i+1 < len(s) && s[i] == s[i+1] && strings.ContainsRune(`!#$%&*+,.:;<=>?@^`, rune(s[i])) {
			return errors.New("UnicodeSets-Doppeloperator ist nicht erlaubt")
		}
	}
	for _, bad := range []string{"++", "*+", "?+", "}+"} {
		if strings.Contains(s, bad) {
			return errors.New("possessive Quantifizierer ist nicht portabel")
		}
	}
	if _, err := regexp.Compile(s); err != nil {
		return err
	}
	return nil
}
func attributeValues(markup, name string) []string {
	values := []string{}
	attr := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\s*=\s*["']([^"']*)["']`)
	for _, tag := range regexp.MustCompile(`(?is)<\s*/?\s*[a-z0-9-]+([^>]*)>`).FindAllStringSubmatch(markup, -1) {
		for _, match := range attr.FindAllStringSubmatch(tag[1], -1) {
			values = append(values, match[1])
		}
	}
	return values
}
func attributeCount(markup, name, value string) int {
	count := 0
	for _, got := range attributeValues(markup, name) {
		if got == value {
			count++
		}
	}
	return count
}
func validateMarkup(html, css string) error {
	if len(html) > maxFileSize || len(css) > maxFileSize {
		return errors.New("HTML/CSS zu groß")
	}
	lower := strings.ToLower(html)
	for _, bad := range []string{"<script", "<iframe", "<object", "<embed", "<link", "<meta", "<base", "javascript:", "data:", "vbscript:"} {
		if strings.Contains(lower, bad) {
			return fmt.Errorf("Unsicheres HTML/CSS enthält %q", bad)
		}
	}
	if regexp.MustCompile(`(?i)\son[a-z0-9_-]*\s*=`).MatchString(html) {
		return errors.New("Event-Handler sind nicht erlaubt")
	}
	if regexp.MustCompile(`(?i)\s(?:href|src|action|formaction)\s*=`).MatchString(html) {
		return errors.New("Ressourcen-URLs sind nicht erlaubt")
	}
	allowed := map[string]bool{"div": true, "section": true, "header": true, "h2": true, "h3": true, "p": true, "span": true, "img": true}
	allowedAttrs := map[string]bool{"class": true, "id": true, "data-bind": true, "data-page": true, "data-group": true, "data-asset": true, "data-i18n": true, "aria-label": true, "alt": true}
	wrapped := "<template>" + html + "</template>"
	decoder := xml.NewDecoder(strings.NewReader(wrapped))
	decoder.Strict = true
	type frame struct {
		name                              string
		binding, i18n, childElement, text bool
	}
	stack := []frame{}
	rootSeen := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("HTML ist nicht wohlgeformt: %w", err)
		}
		switch node := token.(type) {
		case xml.Directive, xml.ProcInst:
			return errors.New("HTML-Direktiven sind nicht erlaubt")
		case xml.CharData:
			if len(stack) > 0 && strings.TrimSpace(string(node)) != "" {
				stack[len(stack)-1].text = true
			}
		case xml.StartElement:
			if node.Name.Local == "template" && !rootSeen {
				rootSeen = true
				stack = append(stack, frame{name: "template"})
				continue
			}
			if node.Name.Local == "template" {
				return errors.New("HTML-Element \"template\" nicht erlaubt")
			}
			name := strings.ToLower(node.Name.Local)
			if node.Name.Space != "" || !allowed[name] {
				return fmt.Errorf("HTML-Element %q nicht erlaubt", name)
			}
			endOffset := int(decoder.InputOffset())
			startOffset := strings.LastIndex(wrapped[:endOffset], "<")
			if name != "img" && startOffset >= 0 && strings.HasSuffix(strings.TrimSpace(wrapped[startOffset:endOffset]), "/>") {
				return fmt.Errorf("HTML-Element %q darf nicht selbstschließend sein", name)
			}
			if len(stack) > 0 {
				parent := &stack[len(stack)-1]
				parent.childElement = true
				if map[string]bool{"p": true, "h2": true, "h3": true, "span": true}[parent.name] && name != "span" {
					return fmt.Errorf("HTML-Element %q darf keine Blockelemente enthalten", parent.name)
				}
			}
			attrs := map[string]string{}
			for _, attribute := range node.Attr {
				attr := strings.ToLower(attribute.Name.Local)
				if attribute.Name.Space != "" || !allowedAttrs[attr] {
					return fmt.Errorf("HTML-Attribut %q nicht erlaubt", attr)
				}
				if _, duplicate := attrs[attr]; duplicate {
					return fmt.Errorf("HTML-Attribut %q doppelt", attr)
				}
				attrs[attr] = attribute.Value
			}
			if attrs["data-page"] != "" && name != "div" {
				return errors.New("data-page ist nur auf div erlaubt")
			}
			if attrs["data-group"] != "" && name != "section" && name != "header" {
				return errors.New("data-group ist nur auf section/header erlaubt")
			}
			if attrs["data-bind"] != "" && name != "div" {
				return errors.New("data-bind ist nur auf div erlaubt")
			}
			stack = append(stack, frame{name: name, binding: attrs["data-bind"] != "", i18n: attrs["data-i18n"] != ""})
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			ended := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if (ended.binding || ended.name == "img") && (ended.childElement || ended.text) {
				return errors.New("Datenbindungs-Platzhalter müssen leer sein")
			}
			if ended.i18n && ended.childElement {
				return errors.New("data-i18n ist nur auf Blattknoten erlaubt")
			}
		}
	}
	return validateCSS(css)
}

func validateHTMLStructure(markup string, schema Schema, assets map[string][]byte) error {
	type context struct{ page, group string }
	pages := map[string]int{}
	groups := map[string]int{}
	bindings := map[string]int{}
	expected := map[string]Field{}
	expectedPages := map[string]bool{}
	expectedGroups := map[string]bool{}
	for _, page := range schema.Pages {
		expectedPages[page.ID] = true
		for _, group := range page.Groups {
			expectedGroups[page.ID+"/"+group.ID] = true
		}
	}
	for _, field := range schema.Fields {
		expected[field.Path] = field
	}
	decoder := xml.NewDecoder(strings.NewReader("<template>" + markup + "</template>"))
	decoder.Strict = true
	stack := []context{{}}
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("HTML ist nicht wohlgeformt: %w", err)
		}
		switch node := tok.(type) {
		case xml.StartElement:
			ctx := stack[len(stack)-1]
			attrs := map[string]string{}
			for _, attr := range node.Attr {
				attrs[strings.ToLower(attr.Name.Local)] = attr.Value
			}
			asset := attrs["data-asset"]
			if strings.EqualFold(node.Name.Local, "img") {
				if asset == "" {
					return errors.New("HTML-Bild benötigt data-asset")
				}
				if _, ok := assets[asset]; !ok {
					return fmt.Errorf("HTML-Asset %q fehlt", asset)
				}
			} else if asset != "" {
				return errors.New("data-asset ist nur für Bilder erlaubt")
			}
			if page := attrs["data-page"]; page != "" {
				if ctx.page != "" {
					return errors.New("HTML-Seiten dürfen nicht verschachtelt sein")
				}
				if !expectedPages[page] {
					return fmt.Errorf("Unbekannte HTML-Seite %q", page)
				}
				ctx.page, ctx.group = page, ""
				pages[page]++
			}
			if group := attrs["data-group"]; group != "" {
				if ctx.page == "" || ctx.group != "" {
					return fmt.Errorf("HTML-Gruppe %q muss direkt in einer Seite liegen", group)
				}
				if !expectedGroups[ctx.page+"/"+group] {
					return fmt.Errorf("Unbekannte HTML-Gruppe %q unter Seite %q", group, ctx.page)
				}
				ctx.group = group
				groups[ctx.page+"/"+group]++
			}
			if binding := attrs["data-bind"]; binding != "" {
				field, ok := expected[binding]
				if !ok {
					return fmt.Errorf("Unbekannte HTML-Datenbindung %q", binding)
				}
				if ctx.page != field.Page || ctx.group != field.Group {
					return fmt.Errorf("HTML-Datenbindung %q liegt nicht in deklarierter Seite/Gruppe", binding)
				}
				bindings[binding]++
			}
			stack = append(stack, ctx)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	for _, page := range schema.Pages {
		if pages[page.ID] != 1 {
			return fmt.Errorf("HTML-Seite %q muss genau einmal vorkommen", page.ID)
		}
		for _, group := range page.Groups {
			if groups[page.ID+"/"+group.ID] != 1 {
				return fmt.Errorf("HTML-Gruppe %q muss genau einmal unter Seite %q vorkommen", group.ID, page.ID)
			}
		}
	}
	for path := range expected {
		if bindings[path] != 1 {
			return fmt.Errorf("HTML-Datenbindung %q muss genau einmal vorkommen", path)
		}
	}
	return nil
}

func validateCSS(css string) error {
	var clean strings.Builder
	for i := 0; i < len(css); {
		if i+1 < len(css) && css[i:i+2] == "/*" {
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return errors.New("CSS-Kommentar ist nicht geschlossen")
			}
			i += end + 4
			continue
		}
		clean.WriteByte(css[i])
		i++
	}
	normalized := strings.ToLower(clean.String())
	if strings.Contains(normalized, `\`) {
		return errors.New("CSS-Escapes sind nicht erlaubt")
	}
	compact := regexp.MustCompile(`\s+`).ReplaceAllString(normalized, "")
	for _, bad := range []string{":host", "::slotted", "@", "url(", "expression(", "javascript:", "data:", "http:", "https:", "//", "image-set(", "-webkit-image-set(", "cross-fade(", "element(", "paint("} {
		if strings.Contains(compact, bad) {
			return fmt.Errorf("Unsicheres CSS enthält %q", bad)
		}
	}
	if strings.Count(normalized, "{") != strings.Count(normalized, "}") {
		return errors.New("CSS-Klammern sind nicht ausgeglichen")
	}
	allowed := map[string]bool{
		"display": true, "grid-template-columns": true, "grid-template-rows": true, "grid-column": true, "grid-row": true,
		"grid-auto-flow": true, "align-items": true, "align-content": true, "justify-items": true, "justify-content": true,
		"flex": true, "flex-flow": true, "flex-direction": true, "flex-wrap": true, "flex-grow": true, "flex-shrink": true,
		"gap": true, "row-gap": true, "column-gap": true, "order": true, "width": true, "min-width": true, "max-width": true,
		"margin": true, "margin-block": true, "margin-inline": true,
		"padding": true, "padding-block": true, "padding-inline": true, "border": true, "border-width": true, "border-style": true, "border-color": true, "border-radius": true,
		"color": true, "font": true, "font-family": true, "font-size": true, "font-weight": true,
		"line-height": true, "text-align": true, "white-space": true, "box-sizing": true,
	}
	for _, rule := range strings.Split(normalized, "}") {
		if strings.TrimSpace(rule) == "" {
			continue
		}
		parts := strings.SplitN(rule, "{", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			return errors.New("CSS-Regel ist ungültig")
		}
		for _, declaration := range strings.Split(parts[1], ";") {
			if strings.TrimSpace(declaration) == "" {
				continue
			}
			pair := strings.SplitN(declaration, ":", 2)
			if len(pair) != 2 {
				return errors.New("CSS-Deklaration ist ungültig")
			}
			property := strings.TrimSpace(pair[0])
			if !allowed[property] {
				return fmt.Errorf("CSS-Eigenschaft %q nicht erlaubt", property)
			}
		}
	}
	return nil
}

func Defaults(t *Template) map[string]any {
	out := map[string]any{}
	for _, f := range t.Schema.Fields {
		setPath(out, f.Path, cloneJSON(f.Default))
	}
	return out
}
func cloneJSON(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}
func setPath(root map[string]any, p string, v any) {
	parts := strings.Split(p, ".")
	m := root
	for _, k := range parts[:len(parts)-1] {
		n, _ := m[k].(map[string]any)
		if n == nil {
			n = map[string]any{}
			m[k] = n
		}
		m = n
	}
	m[parts[len(parts)-1]] = v
}
func Get(data map[string]any, p string) any {
	var v any = data
	for _, k := range strings.Split(p, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}
func Display(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "Ja"
		}
		return "Nein"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		a := make([]string, len(x))
		for i, v := range x {
			a[i] = Display(v)
		}
		return strings.Join(a, "\n")
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// ValidateRuntimeShapes rejects corrupt structural data, not text that fails
// a form constraint but is still safe for the PDF renderer to display.
func ValidateRuntimeShapes(t *Template, data map[string]any) []string {
	out := []string{}
	for _, f := range t.Schema.Fields {
		for _, issue := range fieldShapeIssues(f, Get(data, f.Path), true) {
			out = append(out, issue.Message)
		}
	}
	return out
}

// Issue identifies the template binding that owns a validation message.
// RowIndex, when present, is zero-based; RowPath is relative to that row.
type Issue struct {
	Path     string `json:"path"`
	Message  string `json:"message"`
	RowIndex *int   `json:"rowIndex,omitempty"`
	RowPath  string `json:"rowPath,omitempty"`
}

func Validate(t *Template, data map[string]any) []string {
	out := []string{}
	for _, issue := range collectIssues(t, data, false) {
		out = append(out, issue.Message)
	}
	return out
}

// Issues includes advisory warnings as well as errors from the active form.
func Issues(t *Template, data map[string]any) []Issue {
	return collectIssues(t, data, true)
}

func collectIssues(t *Template, data map[string]any, includeWarnings bool) []Issue {
	out := []Issue{}
	invalidShapes := map[string]bool{}
	for _, f := range t.Schema.Fields {
		issues := fieldShapeIssues(f, Get(data, f.Path), false)
		invalidShapes[f.Path] = len(issues) > 0
		out = append(out, issues...)
	}
	add := func(f Field, detail string) {
		out = append(out, Issue{Path: f.Path, Message: message(f, detail)})
	}
	groupVisible := map[string]bool{}
	for _, page := range t.Schema.Pages {
		for _, group := range page.Groups {
			groupVisible[page.ID+"/"+group.ID] = group.VisibleWhen == nil || Evaluate(*group.VisibleWhen, data)
		}
	}
	// Current built-in period widgets edit date and clock as a unit. Derive
	// the matching runtime requirement without changing pinned definitions.
	coreClockDates := map[string]string{}
	if t.Core && t.Version == currentCoreVersion {
		for _, rule := range t.Validation.Rules {
			if rule.Kind == "dateTimeOrder" {
				coreClockDates[rule.Left] = rule.LeftDate
				coreClockDates[rule.Right] = rule.RightDate
			}
		}
	}
	fields := map[string]Field{}
	for _, f := range t.Schema.Fields {
		fields[f.Path] = f
	}
	fieldVisible := map[string]bool{}
	for _, f := range t.Schema.Fields {
		visible, hasGroup := groupVisible[f.Page+"/"+f.Group]
		isVisible := (!hasGroup || visible) && (f.VisibleWhen == nil || Evaluate(*f.VisibleWhen, data))
		fieldVisible[f.Path] = isVisible
		if !isVisible {
			continue
		}
		v := Get(data, f.Path)
		if v == nil && includeWarnings && f.Type == "repeater" {
			// The widget treats an absent value as an empty list. Apply its
			// row minimum without changing legacy Validate's handling of null.
			out = append(out, fieldShapeIssues(f, []any{}, false)...)
		}
		if invalidShapes[f.Path] && !includeWarnings {
			continue
		}
		rowIssues := runtimeRequirementIssues(f, v)
		out = append(out, rowIssues...)
		if invalidShapes[f.Path] || len(rowIssues) > 0 || (f.Severity == "warning" && !includeWarnings) {
			continue
		}
		s := strings.TrimSpace(Display(v))
		required := f.Required || (f.RequiredWhen != nil && Evaluate(*f.RequiredWhen, data))
		// Match the editor without changing the pinned fire-watch definition.
		if t.Core && t.ID == "de.ffw.core.sicherheitswache" && f.Type == "signature" && f.Path == "unterschriften.kontrolle" {
			required = true
		}
		if date, ok := fields[coreClockDates[f.Path]]; ok && f.Type == "time" && date.Type == "date" {
			dateValue := Get(data, date.Path)
			required = required || date.Required || (date.RequiredWhen != nil && Evaluate(*date.RequiredWhen, data)) || !fieldEmpty(date, dateValue)
		}
		if required && fieldEmpty(f, v) {
			add(f, "Pflichtfeld")
			continue
		}
		if s == "" {
			continue
		}
		if f.Pattern != "" && !regexp.MustCompile(`^(?:`+f.Pattern+`)$`).MatchString(s) {
			add(f, "Ungültiges Format")
		}
		if f.MinLength != nil && len(utf16.Encode([]rune(s))) < *f.MinLength {
			add(f, "Eingabe ist zu kurz")
		}
		if f.MaxLength != nil && len(utf16.Encode([]rune(s))) > *f.MaxLength {
			add(f, "Eingabe ist zu lang")
		}
		if f.Type == "number" || f.Type == "stepper" {
			n, e := strconv.ParseFloat(s, 64)
			if e != nil {
				add(f, "Keine gültige Zahl")
				continue
			}
			if f.Min != nil && n < *f.Min {
				add(f, "Wert ist zu klein")
			}
			if f.Max != nil && n > *f.Max {
				add(f, "Wert ist zu groß")
			}
			if f.Step != nil {
				base := 0.0
				if f.Min != nil {
					base = *f.Min
				}
				q := (n - base) / *f.Step
				if math.Abs(q-math.Round(q)) > 1e-9 {
					add(f, "Ungültige Schrittweite")
				}
			}
		}
	}
	for _, r := range t.Validation.Rules {
		if !fieldVisible[r.Left] || (r.Right != "" && !fieldVisible[r.Right]) {
			continue
		}
		if r.Severity == "warning" && !includeWarnings {
			continue
		}
		if r.When != nil && !Evaluate(*r.When, data) {
			continue
		}
		if r.Kind == "dateTimeOrder" {
			if fieldVisible[r.LeftDate] && fieldVisible[r.RightDate] && periodEndBeforeStart(r, data) {
				out = append(out, Issue{Path: r.Left, Message: r.Message})
			}
			continue
		}
		a := Get(data, r.Left)
		b := r.RightValue
		if r.Right != "" {
			b = Get(data, r.Right)
		}
		if !compare(a, b, r.Op) {
			out = append(out, Issue{Path: r.Left, Message: r.Message})
		}
	}
	return out
}

func runtimeRequirementIssues(f Field, value any) []Issue {
	if f.Type != "repeater" {
		return nil
	}
	rows, ok := value.([]any)
	if !ok {
		return nil
	}
	out := []Issue{}
	for index, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for _, field := range f.RowFields {
			if field.Required && semanticEmpty(row[field.Path]) {
				out = append(out, Issue{Path: f.Path, RowIndex: &index, RowPath: field.Path, Message: message(f, fmt.Sprintf("Zeile %d, %s: Pflichtfeld", index+1, field.Label))})
			}
		}
	}
	return out
}

func runtimeShapeErrors(f Field, value any) []string {
	var out []string
	for _, detail := range fieldShapeDetails(f, value, false) {
		out = append(out, detail.Message)
	}
	return out
}

func fieldShapeIssues(f Field, value any, renderOnly bool) []Issue {
	issues := fieldShapeDetails(f, value, renderOnly)
	for i := range issues {
		issues[i].Path = f.Path
		issues[i].Message = message(f, issues[i].Message)
	}
	return issues
}

func fieldShapeDetails(f Field, value any, renderOnly bool) []Issue {
	if value == nil {
		return nil
	}
	bad := func(s string) []Issue { return []Issue{{Message: s}} }
	stringValue := func(v any, typ string) []Issue {
		s, ok := v.(string)
		if !ok {
			return bad("Ungültiger Datentyp")
		}
		if s == "" || renderOnly {
			return nil
		}
		switch typ {
		case "date":
			if _, err := time.Parse("2006-01-02", s); err != nil {
				return bad("Ungültiges Datum")
			}
		case "time":
			if !regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9](?::[0-5][0-9])?$`).MatchString(s) {
				return bad("Ungültige Uhrzeit")
			}
		}
		return nil
	}
	switch f.Type {
	case "text", "textarea", "date", "time":
		return stringValue(value, f.Type)
	case "select":
		s, ok := value.(string)
		if !ok {
			return bad("Ungültiger Datentyp")
		}
		if s == "" || renderOnly {
			return nil
		}
		for _, option := range f.Options {
			if option.Value == s {
				return nil
			}
		}
		return bad("Unbekannte Auswahl")
	case "number", "stepper":
		switch n := value.(type) {
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return bad("Keine gültige Zahl")
			}
		case string:
			if n != "" && !renderOnly {
				if parsed, err := strconv.ParseFloat(n, 64); err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
					return bad("Keine gültige Zahl")
				}
			}
		default:
			return bad("Ungültiger Datentyp")
		}
	case "checkbox":
		if _, ok := value.(bool); !ok {
			return bad("Boolescher Wert erwartet")
		}
	case "list", "multi", "attendance":
		if !stringArray(value) {
			return bad("Liste muss ausschließlich Zeichenfolgen enthalten")
		}
	case "repeater":
		rows, ok := value.([]any)
		if !ok {
			return bad("Repeater muss eine Liste von Objekten sein")
		}
		errs := []Issue{}
		if !renderOnly && f.MinRows != nil && len(rows) < *f.MinRows {
			errs = append(errs, Issue{Message: fmt.Sprintf("Mindestens %d Zeilen erforderlich", *f.MinRows)})
		}
		allowed := map[string]bool{}
		for _, rowField := range f.RowFields {
			allowed[rowField.Path] = true
		}
		for index, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				errs = append(errs, Issue{RowIndex: &index, Message: fmt.Sprintf("Zeile %d ist kein Objekt", index+1)})
				continue
			}
			var unknown []string
			for key := range row {
				if !allowed[key] {
					unknown = append(unknown, key)
				}
			}
			sort.Strings(unknown)
			for _, key := range unknown {
				errs = append(errs, Issue{RowIndex: &index, Message: fmt.Sprintf("Zeile %d enthält unbekanntes Feld %s", index+1, key)})
			}
			for _, rowField := range f.RowFields {
				nested := Field{Type: rowField.Type}
				for _, detail := range fieldShapeDetails(nested, row[rowField.Path], renderOnly) {
					errs = append(errs, Issue{RowIndex: &index, RowPath: rowField.Path,
						Message: fmt.Sprintf("Zeile %d, %s: %s", index+1, rowField.Label, detail.Message)})
				}
			}
		}
		return errs
	case "signature":
		m, ok := value.(map[string]any)
		if !ok {
			return bad("Signatur muss ein Objekt sein")
		}
		allowed := map[string]bool{"paths": true, "width": true, "height": true, "signedAt": true}
		for key := range m {
			if !allowed[key] {
				return bad("Signatur enthält unbekannte Daten")
			}
		}
		if !stringArray(m["paths"]) {
			return bad("Signaturpfade müssen Zeichenfolgen sein")
		}
		for _, key := range []string{"width", "height"} {
			n, ok := m[key].(float64)
			if !ok || n <= 0 || n != math.Trunc(n) {
				return bad("Signaturabmessungen sind ungültig")
			}
		}
		stamp, ok := m["signedAt"].(string)
		if !ok {
			return bad("Signaturzeitpunkt fehlt")
		}
		if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
			return bad("Signaturzeitpunkt ist ungültig")
		}
	case "photo":
		switch photos := value.(type) {
		case []model.Photo:
			for _, photo := range photos {
				if !validPhoto(photo.ID, photo.File) {
					return bad("Fotoverweis ist ungültig")
				}
			}
		case []any:
			for _, raw := range photos {
				photo, ok := raw.(map[string]any)
				if !ok {
					return bad("Foto muss ein Objekt sein")
				}
				if len(photo) != 3 {
					return bad("Foto enthält unbekannte oder fehlende Daten")
				}
				id, iok := photo["id"].(string)
				file, fok := photo["file"].(string)
				_, cok := photo["caption"].(string)
				if !iok || !fok || !cok || !validPhoto(id, file) {
					return bad("Fotoverweis ist ungültig")
				}
			}
		default:
			return bad("Fotos müssen eine Liste sein")
		}
	}
	return nil
}

func stringArray(value any) bool {
	switch values := value.(type) {
	case []string:
		return true
	case []any:
		for _, value := range values {
			if _, ok := value.(string); !ok {
				return false
			}
		}
		return true
	default:
		return false
	}
}
func validPhoto(id, file string) bool {
	return regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) && file == id+".jpg"
}

func fieldEmpty(f Field, value any) bool {
	if value == nil {
		return true
	}
	if f.Type == "checkbox" {
		checked, _ := value.(bool)
		return !checked
	}
	if f.Type == "signature" {
		m, _ := value.(map[string]any)
		paths := reflect.ValueOf(m["paths"])
		return !paths.IsValid() || (paths.Kind() != reflect.Slice && paths.Kind() != reflect.Array) || paths.Len() == 0
	}
	return semanticEmpty(value)
}

func semanticEmpty(value any) bool {
	if value == nil {
		return true
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) == ""
	case bool:
		return !v
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if !semanticEmpty(rv.Index(i).Interface()) {
				return false
			}
		}
		return true
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			if !semanticEmpty(iter.Value().Interface()) {
				return false
			}
		}
		return true
	}
	return false
}
func message(f Field, fallback string) string {
	if f.Message != "" {
		return f.Message
	}
	if f.Label != "" {
		return f.Label + ": " + fallback
	}
	return f.Path + ": " + fallback
}
func Evaluate(c Condition, data map[string]any) bool {
	v := Get(data, c.Path)
	switch c.Op {
	case "truthy":
		return !semanticEmpty(v)
	case "falsy":
		return semanticEmpty(v)
	case "eq":
		return compare(v, c.Value, "==")
	case "ne":
		return compare(v, c.Value, "!=")
	case "gt":
		return compare(v, c.Value, ">")
	case "gte":
		return compare(v, c.Value, ">=")
	case "lt":
		return compare(v, c.Value, "<")
	case "lte":
		return compare(v, c.Value, "<=")
	case "contains":
		return strings.Contains(Display(v), Display(c.Value))
	}
	return false
}
func compare(a, b any, op string) bool {
	af, aNumeric := numericRepresentation(a)
	bf, bNumeric := numericRepresentation(b)
	var c int
	if aNumeric && bNumeric {
		if af < bf {
			c = -1
		} else if af > bf {
			c = 1
		}
	} else {
		c = strings.Compare(Display(a), Display(b))
	}
	switch op {
	case "==":
		return c == 0
	case "!=":
		return c != 0
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	}
	return false
}

func numericRepresentation(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, !math.IsNaN(number) && !math.IsInf(number, 0)
	case float32:
		result := float64(number)
		return result, !math.IsNaN(result) && !math.IsInf(result, 0)
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case string:
		if !regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`).MatchString(number) {
			return 0, false
		}
		result, err := strconv.ParseFloat(number, 64)
		return result, err == nil && !math.IsInf(result, 0)
	default:
		return 0, false
	}
}

func ApplyMapping(t *Template, data map[string]any) map[string]any {
	out := map[string]any{}
	b, _ := json.Marshal(data)
	_ = json.Unmarshal(b, &out)
	for name, c := range t.Mapping.Computed {
		switch c.Op {
		case "concat":
			parts := []string{}
			for _, p := range c.Paths {
				if s := Display(Get(data, p)); s != "" {
					parts = append(parts, s)
				}
			}
			setPath(out, name, strings.Join(parts, c.Separator))
		case "dateRange", "dateTime", "dateTimeDuration":
			setPath(out, name, dateMapping(c, data))
		}
	}
	return out
}
