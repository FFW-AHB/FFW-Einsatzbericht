package store

import (
	"bytes"
	"encoding/json"
	"ffw-einsatzbericht/internal/model"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreAndCopy(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	r := model.New("sicherheitswache", model.Defaults())
	r.Data.Map("unterschriften")["wachhabender"] = &model.Signature{Paths: []string{"M0 0 L10 10"}, Width: 100, Height: 100}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 20)))
	p, e := s.AddPhoto(&b)
	if e != nil {
		t.Fatal(e)
	}
	r.Photos = append(r.Photos, p)
	if e = s.Save(r); e != nil {
		t.Fatal(e)
	}
	a, e := s.Reports()
	if e != nil || len(a) != 1 {
		t.Fatal(a, e)
	}
	c, e := s.Duplicate(a[0])
	if e != nil {
		t.Fatal(e)
	}
	if c.ID == r.ID || c.Photos[0].File == p.File || c.Data.Map("unterschriften").Signature("wachhabender") != nil {
		t.Fatal("invalid duplicate")
	}
	if e = s.Delete(r); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(s.PhotoPath(c.Photos[0].File)); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(s.PhotoPath(p.File)); !os.IsNotExist(e) {
		t.Fatal("original photo not removed")
	}
}
func TestFeuerwehrwappen(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var input bytes.Buffer
	if err = png.Encode(&input, image.NewRGBA(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveFeuerwehrwappen(&input); err != nil {
		t.Fatal(err)
	}
	data, err := s.Feuerwehrwappen()
	if err != nil || len(data) == 0 {
		t.Fatal("saved Feuerwehrwappen missing", err)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != "png" || img.Bounds().Dx() != 20 || img.Bounds().Dy() != 10 {
		t.Fatal("invalid Feuerwehrwappen", format, err)
	}
	if err = s.RemoveFeuerwehrwappen(); err != nil {
		t.Fatal(err)
	}
	data, err = s.Feuerwehrwappen()
	if err != nil || data != nil {
		t.Fatal("removed Feuerwehrwappen still present", err)
	}
	var oversized bytes.Buffer
	if err = png.Encode(&oversized, image.NewRGBA(image.Rect(0, 0, 5000, 1))); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveFeuerwehrwappen(&oversized); err == nil {
		t.Fatal("oversized Feuerwehrwappen must be rejected before full decode")
	}
}

func TestFirstOnboardingNameIsNotReplacedByAnotherWriter(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveOnboardingName("Erster Name"); err != nil {
		t.Fatal(err)
	}
	if err = (&Store{Root: s.Root}).SaveOnboardingName("Zweiter Name"); err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings()
	if err != nil || settings.Ersteller != "Erster Name" {
		t.Fatalf("first name was overwritten: %q, %v", settings.Ersteller, err)
	}
	settings.Ersteller = ""
	if err = s.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	settings, err = s.Settings()
	if err != nil || settings.Ersteller != "" {
		t.Fatalf("normal save did not supersede fallback: %q, %v", settings.Ersteller, err)
	}
}

func TestSettings(t *testing.T) {
	s, _ := Open(t.TempDir())
	v := model.Defaults()
	v.FeuerwehrName = " Feuerwehr Althegnenberg "
	v.Aktive = []string{" Test Person ", ""}
	if e := s.SaveSettings(v); e != nil {
		t.Fatal(e)
	}
	v, e := s.Settings()
	if e != nil || v.FeuerwehrName != "Feuerwehr Althegnenberg" || len(v.Aktive) != 1 || v.Aktive[0] != "Test Person" {
		t.Fatal(v, e)
	}
}

func TestPhotoOwnershipAndSharedDeleteRecovery(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var input bytes.Buffer
	_ = png.Encode(&input, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	p, err := s.AddPhoto(&input)
	if err != nil {
		t.Fatal(err)
	}
	a := model.New("einsatz", model.Defaults())
	a.Photos = []model.Photo{p}
	if err = s.Save(a); err != nil {
		t.Fatal(err)
	}
	b := model.New("uebung", model.Defaults())
	b.Photos = []model.Photo{p}
	if err = s.Save(b); err == nil {
		t.Fatal("shared photo ownership accepted")
	}
	b.Photos = nil
	if err = s.Save(b); err != nil {
		t.Fatal(err)
	}
	// Simulate legacy corrupt shared state by bypassing Save.
	b.Photos = []model.Photo{p}
	raw, _ := json.Marshal(b)
	if err = os.WriteFile(filepath.Join(s.Root, "reports", b.ID+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Delete(a); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(s.PhotoPath(p.File)); err != nil {
		t.Fatalf("shared recovery photo deleted: %v", err)
	}
	missing := model.New("uebung", model.Defaults())
	missing.Photos = []model.Photo{{ID: model.ID(), File: model.ID() + ".jpg"}}
	if err = s.Save(missing); err == nil {
		t.Fatal("missing photo accepted")
	}
}

func TestDuplicateClearsDeclaredNestedSignaturePaths(t *testing.T) {
	s, _ := Open(t.TempDir())
	r := model.New("uebung", model.Defaults())
	r.Data = model.Data{"nested": map[string]any{"approval": map[string]any{"paths": []any{"M0 0 L1 1"}, "width": 10.0, "height": 10.0}}}
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	c, err := s.Duplicate(r, "nested.approval")
	if err != nil {
		t.Fatal(err)
	}
	if value := c.Data.Map("nested")["approval"]; value != nil {
		t.Fatalf("signature retained: %#v", value)
	}
}

func TestRemovePhotoRefusesReferencedFile(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var imageData bytes.Buffer
	if err = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	photo, err := s.AddPhoto(&imageData)
	if err != nil {
		t.Fatal(err)
	}
	r := model.New("uebung", model.Defaults())
	r.Photos = []model.Photo{photo}
	if err = s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err = s.RemovePhoto(photo.File); err == nil {
		t.Fatal("referenced photo was removable")
	}
	if _, err = os.Stat(s.PhotoPath(photo.File)); err != nil {
		t.Fatalf("referenced photo removed: %v", err)
	}
	r.Photos = nil
	if err = s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err = s.RemovePhoto(photo.File); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(s.PhotoPath(photo.File)); !os.IsNotExist(err) {
		t.Fatalf("orphan photo remains: %v", err)
	}
}

func TestDeleteLeavesReportWhenOtherReportCannotBeRead(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := model.New("uebung", model.Defaults())
	if err = s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.Root, "reports", "corrupt.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Delete(r); err == nil {
		t.Fatal("delete succeeded without safely enumerating remaining reports")
	}
	if _, err = os.Stat(filepath.Join(s.Root, "reports", r.ID+".json")); err != nil {
		t.Fatal("report was lost after failed preflight", err)
	}
}

func TestSaveRejectsStaleDraftOfFinalizedReport(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := model.New("uebung", model.Defaults())
	r.Data["thema"] = "Gespeichert"
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	finished, err := s.Finalize(r.ID, func(*model.Report) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	r.Data["thema"] = "Veraltete Änderung"
	if err := (&Store{Root: s.Root}).Save(r); err == nil {
		t.Fatal("stale draft overwrote finalized report")
	}
	stored, err := s.Report(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "fertig" || stored.Data.String("thema") != "Gespeichert" || stored.UpdatedAt != finished.UpdatedAt {
		t.Fatalf("finalized report changed: %#v", stored)
	}
}
