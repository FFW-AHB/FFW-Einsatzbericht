package webapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/pdf"
	"ffw-einsatzbericht/internal/pdfidentity"
	"ffw-einsatzbericht/internal/platform"
	"ffw-einsatzbericht/internal/reporttemplate"
	"ffw-einsatzbericht/internal/store"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

type App struct {
	signingIdentity       *pdfidentity.Store
	signingSetupAttempted bool
	signingSetupFailed    bool
	shareFile             func(string) (bool, error)
	pendingShare          *shareProposal // protected by mu
	store                 *store.Store
	templates             *reporttemplate.Manager
	logo                  []byte
	html                  string
	mu                    sync.Mutex
}
type Request struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}
type Response struct {
	ID        int    `json:"id"`
	Result    any    `json:"result"`
	Error     string `json:"error,omitempty"`
	ErrorCode string `json:"errorCode,omitempty"`
}
type reportView struct {
	*model.Report
	Title           string `json:"title"`
	TemplateMissing bool   `json:"templateMissing"`
}

type settingsImport struct {
	FeuerwehrName        *string         `json:"feuerwehrName"`
	Feuerwehrwappen      json.RawMessage `json:"feuerwehrwappen"`
	PDFZertifikat        json.RawMessage `json:"pdfZertifikat"`
	PDFEncryptionEnabled *bool           `json:"pdfEncryptionEnabled"`
	PDFSigningEnabled    *bool           `json:"pdfSigningEnabled"`
	Ersteller            *string         `json:"ersteller"`
	StandardOrt          *string         `json:"standardOrt"`
	Aktive               *[]string       `json:"aktive"`
	Jugend               *[]string       `json:"jugend"`
	Fahrzeuge            *[]string       `json:"fahrzeuge"`
}

func applySettingsImport(v model.Settings, p settingsImport) model.Settings {
	if p.PDFEncryptionEnabled != nil {
		v.PDFEncryptionEnabled = p.PDFEncryptionEnabled
	}
	if p.PDFSigningEnabled != nil {
		v.PDFSigningEnabled = p.PDFSigningEnabled
	}
	if p.FeuerwehrName != nil {
		v.FeuerwehrName = *p.FeuerwehrName
	}
	if p.PDFZertifikat != nil {
		v.PDFZertifikat = ""
		if !bytes.Equal(bytes.TrimSpace(p.PDFZertifikat), []byte("null")) {
			_ = json.Unmarshal(p.PDFZertifikat, &v.PDFZertifikat)
		}
	}
	if p.Ersteller != nil {
		v.Ersteller = *p.Ersteller
	}
	if p.StandardOrt != nil {
		v.StandardOrt = *p.StandardOrt
	}
	if p.Aktive != nil {
		v.Aktive = *p.Aktive
	}
	if p.Jugend != nil {
		v.Jugend = *p.Jugend
	}
	if p.Fahrzeuge != nil {
		v.Fahrzeuge = *p.Fahrzeuge
	}
	return v
}

func preservePDFSwitches(s, previous model.Settings) model.Settings {
	if s.PDFEncryptionEnabled == nil {
		s.PDFEncryptionEnabled = previous.PDFEncryptionEnabled
	}
	if s.PDFSigningEnabled == nil {
		s.PDFSigningEnabled = previous.PDFSigningEnabled
	}
	return s
}

func templateModelRef(t *reporttemplate.Template) model.TemplateRef {
	return model.TemplateRef{ID: t.ID, Version: t.Version, Digest: t.Digest, Name: t.Name}
}
func templateRef(r model.TemplateRef) reporttemplate.Ref {
	return reporttemplate.Ref{ID: r.ID, Version: r.Version, Digest: r.Digest}
}
func reportValidationData(r *model.Report) map[string]any {
	data := make(map[string]any, len(r.Data)+1)
	for key, value := range r.Data {
		data[key] = value
	}
	data["photos"] = r.Photos
	return data
}
func templateValidation(t *reporttemplate.Template, r *model.Report) []string {
	return reporttemplate.Validate(t, reportValidationData(r))
}

var errReportRevisionStale = errors.New("Der Bericht wurde seit der Prüfung geändert. Bitte prüfe ihn erneut und wiederhole das Teilen.")

type reportIssueSnapshot struct {
	Issues   []reporttemplate.Issue `json:"issues"`
	Revision string                 `json:"revision"`
}

func reportRevision(r *model.Report) (string, error) {
	// Go's JSON encoder sorts object keys. Hash the entire persisted snapshot,
	// including photos and the exact template reference, not the warning text.
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func checkReportRevision(r *model.Report, expected *string) error {
	if expected == nil || *expected == "" {
		return errReportRevisionStale
	}
	revision, err := reportRevision(r)
	if err != nil {
		return err
	}
	if *expected != revision {
		return errReportRevisionStale
	}
	return nil
}

func validateReportRenderShapes(tpl *reporttemplate.Template, r *model.Report) error {
	// Photo files may be rendered even by a template without a photo field.
	for _, ph := range r.Photos {
		if !validID(ph.ID) || ph.File != ph.ID+".jpg" {
			return errors.New("Ungültiges Foto")
		}
	}
	if validation := reporttemplate.ValidateRuntimeShapes(tpl, reportValidationData(r)); len(validation) > 0 {
		return fmt.Errorf("PDF kann wegen ungültiger Berichtsdaten nicht erzeugt werden: %s", strings.Join(validation, "; "))
	}
	return nil
}
func (a *App) view(r *model.Report) reportView {
	return reportView{Report: r, Title: r.Title(), TemplateMissing: r.Template.ID != "" && a.templates.Resolve(templateRef(r.Template)) == nil}
}
func validID(s string) bool { return regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(s) }
func validType(s string) bool {
	for _, t := range model.Types {
		if t.Key == s {
			return true
		}
	}
	return false
}
func New(root string, resources fs.FS) (*App, error) {
	if root == "" {
		return nil, errors.New("Datenverzeichnis fehlt")
	}
	st, e := store.Open(root)
	if e != nil {
		return nil, e
	}
	templates, e := reporttemplate.Open(root)
	if e != nil {
		return nil, e
	}
	if e = platform.PrepareStorage(root); e != nil {
		return nil, e
	}
	logo, e := fs.ReadFile(resources, "img/FFW-Einsatzbericht-Schild.png")
	if e != nil {
		return nil, e
	}
	html, e := fs.ReadFile(resources, "frontend/index.html")
	if e != nil {
		return nil, e
	}
	css, e := fs.ReadFile(resources, "frontend/style.css")
	if e != nil {
		return nil, e
	}
	js, e := fs.ReadFile(resources, "frontend/app.js")
	if e != nil {
		return nil, e
	}
	widgets, e := fs.ReadFile(resources, "frontend/widgets.js")
	if e != nil {
		return nil, e
	}
	icons := map[string]string{}
	entries, _ := fs.ReadDir(resources, "img/icons")
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".svg") {
			b, _ := fs.ReadFile(resources, "img/icons/"+entry.Name())
			icons[strings.TrimSuffix(entry.Name(), ".svg")] = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	cfg, _ := json.Marshal(map[string]any{"logo": "data:image/png;base64," + base64.StdEncoding.EncodeToString(logo), "icons": icons, "types": model.Types, "einsatzarten": model.EINSATZARTEN, "wasser": model.WASSERENTNAHME, "rettung": model.PERSONENRETTUNG, "geraete": model.GERAETE, "stellen": model.STELLEN, "eingesetzt": model.SW_EINGESETZT, "vorkommnisse": model.SW_VORKOMMNISSE, "checkliste": model.SW_CHECKLISTE, "schadensereignis": model.SW_SCHADENSEREIGNIS})
	page := strings.NewReplacer("<!--STYLE-->", "<style>"+string(css)+"</style>", "<!--SCRIPT-->", "<script>window.FFW_CONFIG="+string(cfg)+";\n"+string(widgets)+"\n"+string(js)+"</script>").Replace(string(html))
	return &App{store: st, templates: templates, logo: logo, html: page, signingIdentity: pdfidentity.Open(root), shareFile: platform.Share}, nil
}
func (a *App) HTML() string { return a.html }
func (a *App) currentLogo() ([]byte, error) {
	b, err := a.store.Feuerwehrwappen()
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return a.logo, nil
	}
	return b, nil
}
func logoData(b []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}
func (a *App) Handle(raw string) string {
	var q Request
	var r Response
	if e := json.Unmarshal([]byte(raw), &q); e != nil {
		r.Error = e.Error()
	} else {
		r.ID = q.ID
		v, e := a.call(q)
		r.Result = v
		if e != nil {
			r.Error = e.Error()
			if errors.Is(e, errReportRevisionStale) {
				r.ErrorCode = "report_revision_stale"
			}
		}
	}
	b, e := json.Marshal(r)
	if e != nil {
		return `{"id":0,"error":"Antwort konnte nicht erzeugt werden"}`
	}
	return string(b)
}
func (a *App) find(id string) (*model.Report, error) {
	if !validID(id) {
		return nil, errors.New("Ungültige Bericht-ID")
	}
	r, e := a.store.Report(id)
	if e != nil {
		return nil, e
	}
	if r.Template.ID == "" {
		core := a.templates.LegacyCore(r.Type)
		if core == nil {
			return nil, errors.New("Ungültiger Bericht")
		}
		return a.store.PinLegacyTemplate(r.ID, r.Type, templateModelRef(core))
	}
	return r, nil
}
func decodePhoto(s string) ([]byte, error) {
	if len(s) > 24*1024*1024 {
		return nil, errors.New("Bild zu groß")
	}
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[i+1:]
	}
	return base64.StdEncoding.DecodeString(s)
}
func (a *App) call(q Request) (any, error) {
	// Native actions may wait for the UI, so do not hold the file-operation lock.
	if q.Method == "location" {
		type result struct {
			value string
			err   error
		}
		c := make(chan result, 1)
		platform.Location(func(v string, e error) { c <- result{v, e} })
		if runtime.GOOS == "android" {
			// The Activity owns the permission + acquisition lifecycle; the Android
			// bridge already has a longer watchdog if the Activity cannot reply.
			r := <-c
			return r.value, r.err
		}
		select {
		case r := <-c:
			return r.value, r.err
		case <-time.After(45 * time.Second):
			return nil, errors.New("Standortabfrage: Zeitüberschreitung")
		}
	}
	if q.Method == "photo.native" {
		var p struct {
			Camera bool `json:"camera"`
		}
		if e := json.Unmarshal(q.Params, &p); e != nil {
			return nil, e
		}
		type result struct {
			data []byte
			err  error
		}
		c := make(chan result, 1)
		cb := func(b []byte, e error) { c <- result{b, e} }
		if p.Camera {
			platform.Camera(cb)
		} else if !platform.Gallery(cb) {
			return nil, errors.New("Bitte Dateiauswahl verwenden")
		}
		select {
		case r := <-c:
			if r.err != nil || len(r.data) == 0 {
				return nil, r.err
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.store.AddPhoto(bytes.NewReader(r.data))
		case <-time.After(5 * time.Minute):
			return nil, errors.New("Fotoauswahl: Zeitüberschreitung")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var p struct {
		ID               string             `json:"id"`
		Type             string             `json:"type"`
		Template         reporttemplate.Ref `json:"template"`
		Active           bool               `json:"active"`
		Direction        int                `json:"direction"`
		Report           *model.Report      `json:"report"`
		Settings         *model.Settings    `json:"settings"`
		Import           *settingsImport    `json:"import"`
		File             string             `json:"file"`
		QuarterTurns     int                `json:"quarterTurns"`
		Data             string             `json:"data"`
		Action           string             `json:"action"`
		Name             string             `json:"name"`
		Password         string             `json:"password"`
		AcceptedWarnings []string           `json:"acceptedWarnings"`
		Confirmation     string             `json:"confirmation"`
		AcceptIssues     bool               `json:"acceptIssues"`
		Revision         *string            `json:"revision"`
	}
	if len(q.Params) > 0 {
		if e := json.Unmarshal(q.Params, &p); e != nil {
			return nil, e
		}
	}
	switch q.Method {
	case "init":
		return a.initialize()
	case "identity.setup":
		return a.setupSigningName(p.Name)
	case "identity.import":
		return a.importSigningIdentity(p.Data, p.Password)
	case "identity.backup":
		return a.shareSigningMaterial(true, p.Password)
	case "identity.sharePublic":
		return a.shareSigningMaterial(false, "")
	case "pdfSecurity.status":
		_, status, _, e := a.pdfSecuritySnapshot()
		return status, e
	case "certificate.status":
		s, e := a.store.Settings()
		if e != nil {
			return nil, e
		}
		return encryptionStatus(s, time.Now()), nil
	case "reports":
		rs, e := a.store.Reports()
		out := []reportView{}
		for _, r := range rs {
			if r.Template.ID == "" {
				if core := a.templates.LegacyCore(r.Type); core != nil {
					if pinned, err := a.store.PinLegacyTemplate(r.ID, r.Type, templateModelRef(core)); err == nil {
						r = pinned
					} else if e == nil {
						e = err
					}
				}
			}
			out = append(out, a.view(r))
		}
		return out, e
	case "new":
		s, e := a.store.Settings()
		if e != nil {
			return nil, e
		}
		var r *model.Report
		if p.Template.ID != "" {
			tpl := a.templates.Resolve(p.Template)
			if tpl == nil {
				return nil, errors.New("Template fehlt")
			}
			if !tpl.Active {
				return nil, errors.New("Template ist nicht aktiv")
			}
			r = model.NewTemplate(templateModelRef(tpl), model.Data(reporttemplate.DefaultsWithContext(tpl, map[string]any{"ersteller": s.Ersteller, "standardOrt": s.StandardOrt})))
			if tpl.Core {
				r.Type = tpl.LegacyType
			}
		} else {
			if !validType(p.Type) {
				return nil, errors.New("Unbekannter Berichtstyp")
			}
			tpl := a.templates.Core(p.Type)
			if tpl == nil {
				return nil, errors.New("Template fehlt")
			}
			if !tpl.Active {
				return nil, errors.New("Template ist nicht aktiv")
			}
			r = model.NewTemplate(templateModelRef(tpl), model.Data(reporttemplate.DefaultsWithContext(tpl, map[string]any{"ersteller": s.Ersteller, "standardOrt": s.StandardOrt})))
			r.Type = tpl.LegacyType
		}
		e = a.store.Save(r)
		return a.view(r), e
	case "get":
		r, e := a.find(p.ID)
		if e != nil {
			return nil, e
		}
		if a.templates.Resolve(templateRef(r.Template)) == nil {
			return nil, errors.New("Template fehlt")
		}
		return a.view(r), nil
	case "report.finalize":
		if _, e := a.find(p.ID); e != nil {
			return nil, e
		}
		// Store.Finalize checks the revision only when transitioning a draft.
		// Already-finalized reports are returned unchanged, including on retry.
		r, e := a.store.Finalize(p.ID, func(r *model.Report) error {
			if e := checkReportRevision(r, p.Revision); e != nil {
				return e
			}
			tpl := a.templates.Resolve(templateRef(r.Template))
			if tpl == nil {
				return errors.New("Template fehlt")
			}
			if !p.AcceptIssues {
				if issues := reporttemplate.Issues(tpl, reportValidationData(r)); len(issues) > 0 {
					messages := make([]string, len(issues))
					for i, issue := range issues {
						messages[i] = issue.Message
					}
					return fmt.Errorf("Bericht kann nicht abgeschlossen werden: %s", strings.Join(messages, "; "))
				}
			}
			return validateReportRenderShapes(tpl, r)
		})
		if e != nil {
			return nil, e
		}
		return a.view(r), nil
	case "save":
		r := p.Report
		if r == nil || !validID(r.ID) || r.Data == nil || (r.Status != "entwurf" && r.Status != "fertig") {
			return nil, errors.New("Ungültiger Bericht")
		}
		old, e := a.find(r.ID)
		if e != nil {
			return nil, e
		}
		if old.Status == "fertig" {
			return nil, store.ErrReportFinalized
		}
		if r.Status != "entwurf" {
			return nil, errors.New("Berichte können nur über Bericht teilen abgeschlossen werden")
		}
		if old.Type != r.Type || old.CreatedAt != r.CreatedAt || old.Template != r.Template {
			return nil, errors.New("Bericht unveränderliche Felder")
		}
		tpl := a.templates.Resolve(templateRef(r.Template))
		if tpl == nil {
			return nil, errors.New("Template fehlt")
		}
		validation := templateValidation(tpl, r)
		for _, ph := range r.Photos {
			if !validID(ph.ID) || ph.File != ph.ID+".jpg" {
				return nil, errors.New("Ungültiges Foto")
			}
		}
		if e = a.store.Save(r); e != nil {
			return nil, e
		}
		return map[string]any{"title": r.Title(), "updatedAt": r.UpdatedAt, "validation": validation}, nil
	case "duplicate":
		r, e := a.find(p.ID)
		if e != nil {
			return nil, e
		}
		tpl := a.templates.Resolve(templateRef(r.Template))
		if tpl == nil {
			return nil, errors.New("Template fehlt")
		}
		signaturePaths := []string{}
		for _, field := range tpl.Schema.Fields {
			if field.Type == "signature" {
				signaturePaths = append(signaturePaths, field.Path)
			}
		}
		v, e := a.store.Duplicate(r, signaturePaths...)
		if e != nil {
			return nil, e
		}
		return a.view(v), nil
	case "delete":
		r, e := a.find(p.ID)
		if e != nil {
			return nil, e
		}
		return nil, a.store.Delete(r)
	case "missing", "report.issues":
		r, e := a.find(p.ID)
		if e != nil {
			return nil, e
		}
		tpl := a.templates.Resolve(templateRef(r.Template))
		if tpl == nil {
			return nil, errors.New("Template fehlt")
		}
		if q.Method == "missing" {
			return templateValidation(tpl, r), nil
		}
		revision, e := reportRevision(r)
		if e != nil {
			return nil, e
		}
		return reportIssueSnapshot{Issues: reporttemplate.Issues(tpl, reportValidationData(r)), Revision: revision}, nil
	case "template.import":
		data, e := decodePhoto(p.Data)
		if e != nil {
			return nil, e
		}
		return a.templates.Import(data)
	case "template.active":
		return nil, a.templates.SetActive(p.Template, p.Active)
	case "template.move":
		return nil, a.templates.Move(p.Template, p.Direction)
	case "template.references":
		reports, e := a.store.Reports()
		if e != nil {
			return nil, e
		}
		references := 0
		for _, report := range reports {
			if templateRef(report.Template) == p.Template {
				references++
			}
		}
		return map[string]int{"references": references}, nil
	case "template.delete":
		tpl := a.templates.Resolve(p.Template)
		if tpl == nil {
			return nil, errors.New("Template nicht gefunden")
		}
		if tpl.Core {
			return nil, errors.New("Core-Template kann nicht gelöscht werden")
		}
		reports, e := a.store.Reports()
		if e != nil {
			return nil, e
		}
		references := 0
		for _, report := range reports {
			if templateRef(report.Template) == p.Template {
				references++
			}
		}
		if e = a.templates.Delete(p.Template); e != nil {
			return nil, e
		}
		return map[string]int{"references": references}, nil
	case "settings.save":
		if p.Settings == nil {
			return nil, errors.New("Stammdaten fehlen")
		}
		lock, err := a.lockPDFSecurity()
		if err != nil {
			return nil, err
		}
		defer lock.Close()
		current, err := a.store.Settings()
		if err != nil {
			return nil, err
		}
		*p.Settings = preservePDFSwitches(*p.Settings, current)
		if p.Settings.AdvancedInformation == nil {
			p.Settings.AdvancedInformation = current.AdvancedInformation
		}
		if e := a.checkRecipientChange(current, *p.Settings); e != nil {
			return nil, e
		}
		if e := a.store.SaveSettings(*p.Settings); e != nil {
			return nil, e
		}
		return encryptionStatus(*p.Settings, time.Now()), nil
	case "settings.import":
		if p.Import == nil && p.Settings == nil {
			return nil, errors.New("Stammdaten fehlen")
		}
		lock, e := a.lockPDFSecurity()
		if e != nil {
			return nil, e
		}
		defer lock.Close()
		if p.Import == nil {
			current, e := a.store.Settings()
			if e != nil {
				return nil, e
			}
			defaults, e := a.store.DefaultSettings()
			if e != nil {
				return nil, e
			}
			next, nextDefaults := preservePDFSwitches(*p.Settings, current), preservePDFSwitches(*p.Settings, defaults)
			next.AdvancedInformation, nextDefaults.AdvancedInformation = current.AdvancedInformation, defaults.AdvancedInformation
			if e := a.checkRecipientChange(current, next); e != nil {
				return nil, e
			}
			if e := a.checkRecipientChange(defaults, nextDefaults); e != nil {
				return nil, e
			}
			if e := a.store.SaveDefaultSettings(nextDefaults); e != nil {
				return nil, e
			}
			return nil, a.store.SaveSettings(next)
		}
		current, e := a.store.Settings()
		if e != nil {
			return nil, e
		}
		defaults, e := a.store.DefaultSettings()
		if e != nil {
			return nil, e
		}
		if p.Import.PDFZertifikat != nil && !bytes.Equal(bytes.TrimSpace(p.Import.PDFZertifikat), []byte("null")) {
			var value string
			if e = json.Unmarshal(p.Import.PDFZertifikat, &value); e != nil {
				return nil, errors.New("PDF-Zertifikat muss eine PEM-/Base64-Zeichenfolge, eine leere Zeichenfolge oder null sein")
			}
		}
		next, nextDefaults := applySettingsImport(current, *p.Import), applySettingsImport(defaults, *p.Import)
		if e = a.checkRecipientChange(current, next); e != nil {
			return nil, e
		}
		if e = a.checkRecipientChange(defaults, nextDefaults); e != nil {
			return nil, e
		}
		if p.Import.Feuerwehrwappen != nil {
			var data string
			if !bytes.Equal(bytes.TrimSpace(p.Import.Feuerwehrwappen), []byte("null")) {
				if e = json.Unmarshal(p.Import.Feuerwehrwappen, &data); e != nil {
					return nil, errors.New("Feuerwehrwappen muss Base64-Bilddaten, eine Data-URL, eine leere Zeichenfolge oder null sein")
				}
			}
			if data == "" {
				e = a.store.RemoveFeuerwehrwappen()
			} else {
				var b []byte
				b, e = decodePhoto(data)
				if e == nil {
					e = a.store.SaveFeuerwehrwappen(bytes.NewReader(b))
				}
			}
			if e != nil {
				return nil, e
			}
		}
		if e = a.store.SaveDefaultSettings(nextDefaults); e != nil {
			return nil, e
		}
		return nil, a.store.SaveSettings(next)
	case "wappen.import":
		b, e := decodePhoto(p.Data)
		if e != nil {
			return nil, e
		}
		if e = a.store.SaveFeuerwehrwappen(bytes.NewReader(b)); e != nil {
			return nil, e
		}
		logo, e := a.currentLogo()
		if e != nil {
			return nil, e
		}
		return logoData(logo), nil
	case "wappen.delete":
		return nil, a.store.RemoveFeuerwehrwappen()
	case "photo.import":
		b, e := decodePhoto(p.Data)
		if e != nil {
			return nil, e
		}
		return a.store.AddPhoto(bytes.NewReader(b))
	case "photo.read":
		if !validID(strings.TrimSuffix(p.File, ".jpg")) || !strings.HasSuffix(p.File, ".jpg") {
			return nil, errors.New("Ungültiges Foto")
		}
		b, e := a.store.ReadPhoto(p.File, p.QuarterTurns)
		if e != nil {
			return nil, e
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
	case "photo.delete":
		if !validID(strings.TrimSuffix(p.File, ".jpg")) || !strings.HasSuffix(p.File, ".jpg") {
			return nil, errors.New("Ungültiges Foto")
		}
		return nil, a.store.RemovePhoto(p.File)
	case "export":
		var pending *shareProposal
		if p.Action == "share" {
			pending = a.pendingShare
			a.pendingShare = nil // one use, even if the retry cannot render
		}
		r, e := a.find(p.ID)
		if e != nil {
			return nil, e
		}
		switch p.Action {
		case "generate", "print", "share":
		default:
			return nil, errors.New("Unbekannte PDF-Aktion")
		}
		if p.Action == "share" && r.Status != "fertig" {
			return nil, errors.New("Nur abgeschlossene Berichte können geteilt werden")
		}
		tpl := a.templates.Resolve(templateRef(r.Template))
		if tpl == nil {
			return nil, errors.New("Template fehlt")
		}
		if e := validateReportRenderShapes(tpl, r); e != nil {
			return nil, e
		}
		if p.Action == "share" {
			return a.shareReport(r, tpl, pending, p.Confirmation, len(p.AcceptedWarnings) != 0)
		}
		settings, e := a.store.Settings()
		if e != nil {
			return nil, e
		}
		logo, e := a.currentLogo()
		if e != nil {
			return nil, e
		}
		dir := filepath.Join(a.store.Root, "export", r.ID)
		if e = os.MkdirAll(dir, 0700); e != nil {
			return nil, e
		}
		path := filepath.Join(dir, r.Filename())
		e = pdf.WriteTemplate(path, r, tpl, logo, settings.FeuerwehrName, a.store.PhotoPath)
		if e != nil {
			return nil, e
		}
		switch p.Action {
		case "generate":
			return map[string]string{"filename": r.Filename()}, nil
		case "print":
			return nil, platform.Print(path)
		default:
			return nil, errors.New("Unbekannte PDF-Aktion")
		}
	default:
		return nil, fmt.Errorf("Unbekannte Funktion: %s", q.Method)
	}
}
