package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/photoimage"
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Store struct{ Root string }

// Serialize report mutations across Store handles in this process.
var reportMu sync.Mutex

var ErrReportFinalized = errors.New("Bericht ist bereits abgeschlossen und kann nicht bearbeitet werden")

func Open(root string) (*Store, error) {
	for _, d := range []string{"reports", "photos", "export"} {
		if e := os.MkdirAll(filepath.Join(root, d), 0700); e != nil {
			return nil, e
		}
	}
	return &Store{root}, nil
}
func atomic(path string, b []byte) error {
	return atomicWrite(path, b, true)
}
func atomicWrite(path string, b []byte, replace bool) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	// Publish fully written contents only if the destination does not exist.
	return os.Link(f.Name(), path)
}
func jsonWrite(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return atomic(path, b)
}
func safe(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && !strings.ContainsAny(s, "/\\")
}
func (s *Store) PhotoPath(n string) string {
	if !safe(n) {
		return ""
	}
	return filepath.Join(s.Root, "photos", n)
}

const feuerwehrwappenFile = "feuerwehrwappen.png"

func (s *Store) Feuerwehrwappen() ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(s.Root, feuerwehrwappenFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

func (s *Store) SaveFeuerwehrwappen(r io.Reader) error {
	const maxSourceBytes = 24 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(r, maxSourceBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxSourceBytes {
		return errors.New("Feuerwehrwappen ist zu groß")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 16*1024*1024 {
		return errors.New("Feuerwehrwappen hat unzulässige Abmessungen")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w > 1024 || h > 1024 {
		scale := 1024.0 / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Src, nil)
		img = dst
	}
	var b bytes.Buffer
	if err = png.Encode(&b, img); err != nil {
		return err
	}
	return atomic(filepath.Join(s.Root, feuerwehrwappenFile), b.Bytes())
}

func (s *Store) RemoveFeuerwehrwappen() error {
	err := os.Remove(filepath.Join(s.Root, feuerwehrwappenFile))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

const onboardingNameFile = ".onboarding-name.json"

// SaveOnboardingName records only the name when PDF settings cannot be locked.
// It must never rewrite any setting for encryption or signing.
func (s *Store) SaveOnboardingName(name string) error {
	b, err := json.Marshal(name)
	if err != nil {
		return err
	}
	err = atomicWrite(filepath.Join(s.Root, onboardingNameFile), b, false)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

func (s *Store) Settings() (model.Settings, error) {
	v := model.Defaults()
	b, e := os.ReadFile(filepath.Join(s.Root, "settings.json"))
	if e == nil {
		if e = json.Unmarshal(b, &v); e != nil {
			return v, e
		}
	} else if !os.IsNotExist(e) {
		return v, e
	}
	if strings.TrimSpace(v.Ersteller) == "" {
		if f, err := os.Open(filepath.Join(s.Root, onboardingNameFile)); err == nil {
			var name string
			if data, err := io.ReadAll(io.LimitReader(f, 4097)); err == nil && len(data) <= 4096 && json.Unmarshal(data, &name) == nil {
				v.Ersteller = strings.TrimSpace(name)
			}
			_ = f.Close()
		}
	}
	return v, nil
}
func (s *Store) SaveSettings(v model.Settings) error {
	v.FeuerwehrName = strings.TrimSpace(v.FeuerwehrName)
	v.PDFZertifikat = strings.TrimSpace(v.PDFZertifikat)
	v.Ersteller = strings.TrimSpace(v.Ersteller)
	v.StandardOrt = strings.TrimSpace(v.StandardOrt)
	v.Aktive = model.Clean(v.Aktive)
	v.Jugend = model.Clean(v.Jugend)
	v.Fahrzeuge = model.Clean(v.Fahrzeuge)
	if err := jsonWrite(filepath.Join(s.Root, "settings.json"), v); err != nil {
		return err
	}
	// The normal settings write supersedes the first-run name, including when
	// the user explicitly clears it. Do not remove the fallback on a failed write.
	_ = os.Remove(filepath.Join(s.Root, onboardingNameFile))
	return nil
}
func (s *Store) Reports() ([]*model.Report, error) {
	a, e := os.ReadDir(filepath.Join(s.Root, "reports"))
	if e != nil {
		return nil, e
	}
	out := []*model.Report{}
	var errs []error
	for _, f := range a {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(s.Root, "reports", f.Name()))
		var r model.Report
		if e == nil {
			e = json.Unmarshal(b, &r)
		}
		if e != nil || !safe(r.ID) || r.ID+".json" != f.Name() || r.Data == nil {
			errs = append(errs, fmt.Errorf("Bericht %s ungültig", f.Name()))
			continue
		}
		out = append(out, &r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, errors.Join(errs...)
}
func (s *Store) Save(r *model.Report) error {
	reportMu.Lock()
	defer reportMu.Unlock()
	if r.Status != "entwurf" {
		return errors.New("Nur Berichtsentwürfe können bearbeitet werden")
	}
	return s.saveReport(r)
}

func (s *Store) saveReport(r *model.Report) error {
	if !safe(r.ID) {
		return errors.New("Ungültige Bericht-ID")
	}
	reports, err := s.Reports()
	if err != nil {
		return err
	}
	owned := map[string]string{}
	for _, existing := range reports {
		if existing.ID == r.ID {
			if existing.Status == "fertig" {
				return ErrReportFinalized
			}
			continue
		}
		for _, photo := range existing.Photos {
			owned[photo.File] = existing.ID
		}
	}
	seen := map[string]bool{}
	for _, photo := range r.Photos {
		if !safe(photo.ID) || !safe(photo.File) || seen[photo.File] {
			return errors.New("Ungültige oder doppelte Fotoreferenz")
		}
		if !photoimage.ValidTurns(photo.QuarterTurns) {
			return errors.New("Ungültige Fotodrehung")
		}
		seen[photo.File] = true
		if owner := owned[photo.File]; owner != "" {
			return fmt.Errorf("Foto %s gehört bereits zu Bericht %s", photo.File, owner)
		}
		info, statErr := os.Lstat(s.PhotoPath(photo.File))
		if statErr != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("Fotodatei %s fehlt oder ist ungültig", photo.File)
		}
	}
	r.UpdatedAt = model.Stamp()
	return jsonWrite(filepath.Join(s.Root, "reports", r.ID+".json"), r)
}

func (s *Store) Report(id string) (*model.Report, error) {
	if !safe(id) {
		return nil, errors.New("Ungültige Bericht-ID")
	}
	b, err := os.ReadFile(filepath.Join(s.Root, "reports", id+".json"))
	if err != nil {
		return nil, err
	}
	var r model.Report
	if json.Unmarshal(b, &r) != nil || r.ID != id || r.Data == nil {
		return nil, errors.New("Ungültiger Bericht")
	}
	return &r, nil
}

// PinLegacyTemplate only fills missing template metadata on a legacy report.
// Even for finished reports it preserves the content, status and timestamps.
func (s *Store) PinLegacyTemplate(id, legacyType string, ref model.TemplateRef) (*model.Report, error) {
	reportMu.Lock()
	defer reportMu.Unlock()
	r, err := s.Report(id)
	if err != nil {
		return nil, err
	}
	if r.Template.ID != "" {
		return r, nil
	}
	if r.Type != legacyType || ref.ID == "" {
		return nil, errors.New("Ungültiger Bericht")
	}
	r.Template = ref
	if err := jsonWrite(filepath.Join(s.Root, "reports", id+".json"), r); err != nil {
		return nil, err
	}
	return r, nil
}

// Finalize validates and writes the same persisted draft under the report lock.
// validate must only inspect the report and must not mutate the store.
func (s *Store) Finalize(id string, validate func(*model.Report) error) (*model.Report, error) {
	reportMu.Lock()
	defer reportMu.Unlock()
	r, err := s.Report(id)
	if err != nil {
		return nil, err
	}
	switch r.Status {
	case "fertig":
		return r, nil
	case "entwurf":
	default:
		return nil, errors.New("Ungültiger Berichtsstatus")
	}
	if err := validate(r); err != nil {
		return nil, err
	}
	r.Status = "fertig"
	if err := s.saveReport(r); err != nil {
		return nil, err
	}
	return r, nil
}
func (s *Store) Delete(r *model.Report) error {
	reportMu.Lock()
	defer reportMu.Unlock()
	if !safe(r.ID) {
		return errors.New("Ungültige Bericht-ID")
	}
	remaining, reportsErr := s.Reports()
	if reportsErr != nil {
		return fmt.Errorf("Berichtsreferenzen prüfen: %w", reportsErr)
	}
	referenced := map[string]bool{}
	for _, report := range remaining {
		if report.ID == r.ID {
			continue
		}
		for _, photo := range report.Photos {
			referenced[photo.File] = true
		}
	}
	if e := os.Remove(filepath.Join(s.Root, "reports", r.ID+".json")); e != nil && !os.IsNotExist(e) {
		return e
	}
	var errs []error
	for _, p := range r.Photos {
		if referenced[p.File] {
			continue
		}
		if e := s.removePhoto(p.File); e != nil {
			errs = append(errs, e)
		}
	}
	if e := os.RemoveAll(filepath.Join(s.Root, "export", r.ID)); e != nil {
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}
func (s *Store) RemovePhoto(n string) error {
	reportMu.Lock()
	defer reportMu.Unlock()
	return s.removePhoto(n)
}

func (s *Store) removePhoto(n string) error {
	p := s.PhotoPath(n)
	if p == "" {
		return errors.New("Ungültiger Fotopfad")
	}
	reports, err := s.Reports()
	if err != nil {
		return fmt.Errorf("Fotoreferenzen prüfen: %w", err)
	}
	for _, report := range reports {
		for _, photo := range report.Photos {
			if photo.File == n {
				return errors.New("Foto wird noch von einem Bericht verwendet")
			}
		}
	}
	err = os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (s *Store) Duplicate(r *model.Report, signaturePaths ...string) (*model.Report, error) {
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	var c model.Report
	if e = json.Unmarshal(b, &c); e != nil {
		return nil, e
	}
	c.ID = model.ID()
	c.Status = "entwurf"
	c.CreatedAt = model.Stamp()
	if c.Type == "sicherheitswache" {
		c.Data["unterschriften"] = model.Data{"kontrolle": nil, "wachhabender": nil, "betreiber": nil}
	}
	for _, path := range signaturePaths {
		setDataPath(c.Data, path, nil)
	}
	c.Photos = []model.Photo{}
	cleanup := func() {
		for _, p := range c.Photos {
			_ = s.RemovePhoto(p.File)
		}
	}
	for _, p := range r.Photos {
		b, e := photoimage.ReadFile(s.PhotoPath(p.File))
		if e != nil {
			cleanup()
			return nil, e
		}
		p.ID = model.ID()
		p.File = p.ID + ".jpg"
		if e = atomic(s.PhotoPath(p.File), b); e != nil {
			cleanup()
			return nil, e
		}
		c.Photos = append(c.Photos, p)
	}
	if e = s.Save(&c); e != nil {
		cleanup()
		return nil, e
	}
	return &c, nil
}

func setDataPath(data model.Data, path string, value any) {
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return
	}
	current := map[string]any(data)
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

func (s *Store) ReadPhoto(file string, turns int) ([]byte, error) {
	b, err := photoimage.ReadFile(s.PhotoPath(file))
	if err != nil {
		return nil, err
	}
	return photoimage.JPEG(b, turns)
}

func (s *Store) AddPhoto(r io.Reader) (model.Photo, error) {
	b, e := photoimage.Read(r)
	if e != nil {
		return model.Photo{}, e
	}
	img, e := photoimage.Decode(b, 0)
	if e != nil {
		return model.Photo{}, e
	}
	id := model.ID()
	p := model.Photo{ID: id, File: id + ".jpg"}
	f, e := os.OpenFile(s.PhotoPath(p.File), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return p, e
	}
	e = jpeg.Encode(f, img, &jpeg.Options{Quality: 70})
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = s.RemovePhoto(p.File)
	}
	return p, e
}

// DefaultSettings is a local, separately imported reference roster; it is never bundled.
func (s *Store) DefaultSettings() (model.Settings, error) {
	v := model.Defaults()
	b, e := os.ReadFile(filepath.Join(s.Root, "settings-defaults.json"))
	if os.IsNotExist(e) {
		return v, nil
	}
	if e != nil {
		return v, e
	}
	e = json.Unmarshal(b, &v)
	return v, e
}
func (s *Store) SaveDefaultSettings(v model.Settings) error {
	v.FeuerwehrName = strings.TrimSpace(v.FeuerwehrName)
	v.PDFZertifikat = strings.TrimSpace(v.PDFZertifikat)
	v.Ersteller = ""
	v.Aktive = model.Clean(v.Aktive)
	v.Jugend = model.Clean(v.Jugend)
	v.Fahrzeuge = model.Clean(v.Fahrzeuge)
	return jsonWrite(filepath.Join(s.Root, "settings-defaults.json"), v)
}
