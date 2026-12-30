package webapp

import (
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"ffw-einsatzbericht/internal/certificate"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/pdf"
	"ffw-einsatzbericht/internal/pdfidentity"
	"ffw-einsatzbericht/internal/platform"
	"ffw-einsatzbericht/internal/reporttemplate"
)

const (
	pdfDisabled    = "disabled"
	pdfKeyConflict = "keyConflict"
)

var errPDFKeyConflict = errors.New("Empfängerverschlüsselung und PDF-Signatur benötigen unterschiedliche Schlüssel. Diese Zertifikate verwenden denselben öffentlichen Schlüssel.")

func samePDFKey(recipient, signer *x509.Certificate) bool {
	if recipient == nil || signer == nil {
		return false
	}
	// Compare the parsed key values, not the certificates or their encodings.
	key, ok := signer.PublicKey.(interface{ Equal(crypto.PublicKey) bool })
	return ok && key.Equal(recipient.PublicKey)
}

func (a *App) checkRecipientChange(previous, next model.Settings) error {
	// An existing conflict is handled by share policy, and must not trap the
	// user in it or prevent them from switching off either protection.
	if strings.TrimSpace(previous.PDFZertifikat) == strings.TrimSpace(next.PDFZertifikat) {
		return nil
	}
	recipient, err := certificate.Parse(next.PDFZertifikat)
	if err != nil {
		return nil // a missing or unparseable cert cannot assign a key
	}
	id, err := a.signingIdentity.Load()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("Der Empfängerschlüssel kann nicht mit der lokalen Signaturidentität abgeglichen werden.")
	}
	if samePDFKey(recipient, id.Certificate) {
		return errPDFKeyConflict
	}
	return nil
}

type signingStatus struct {
	State       string `json:"state"`
	Name        string `json:"name,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	NotAfter    string `json:"notAfter,omitempty"`
	Message     string `json:"message,omitempty"`
}
type pdfSecurityStatus struct {
	Encryption certificate.Status `json:"encryption"`
	Signing    signingStatus      `json:"signing"`
}

func encryptionStatus(s model.Settings, now time.Time) certificate.Status {
	if !s.EncryptPDF() {
		return certificate.Status{State: pdfDisabled}
	}
	return certificate.Classify(s.PDFZertifikat, now)
}
func (a *App) pdfSecurity(s model.Settings, now time.Time, lockErr error) (pdfSecurityStatus, *pdfidentity.Identity) {
	status := pdfSecurityStatus{Encryption: encryptionStatus(s, now), Signing: signingStatus{State: certificate.StateMissing}}
	var id *pdfidentity.Identity
	err := lockErr
	if err == nil {
		id, err = a.signingIdentity.Load()
	}
	switch {
	case err == nil:
		cert := id.Certificate
		name := cert.Subject.CommonName
		if name == "" {
			name = cert.Subject.String()
		}
		status.Signing = signingStatus{State: certificate.StateValid, Name: name, Fingerprint: id.Fingerprint(), NotAfter: cert.NotAfter.UTC().Format(time.RFC3339)}
		if now.Before(cert.NotBefore) {
			status.Signing.State = certificate.StateNotYetValid
		} else if now.After(cert.NotAfter) {
			status.Signing.State = certificate.StateExpired
		}
	case lockErr != nil || !errors.Is(err, os.ErrNotExist) || a.signingSetupFailed:
		status.Signing.State = certificate.StateInvalid
		status.Signing.Message = "Das Signaturzertifikat konnte nicht bereitgestellt werden."
	}
	if !s.SignPDF() {
		status.Signing.State = pdfDisabled
		status.Signing.Message = ""
	} else if id != nil {
		// A recipient holding this private key could also sign as the sender.
		// Keep confidentiality for legacy/external assignments, but do not sign.
		recipient, _ := certificate.Parse(s.PDFZertifikat)
		if samePDFKey(recipient, id.Certificate) {
			status.Signing.State = pdfKeyConflict
			status.Signing.Message = errPDFKeyConflict.Error()
		}
	}
	return status, id
}

// Read settings and identity together, but release the lock before rendering
// or sharing. If locking fails, encryption can still use the settings alone.
func (a *App) pdfSecuritySnapshot() (model.Settings, pdfSecurityStatus, *pdfidentity.Identity, error) {
	lock, lockErr := a.lockPDFSecurity()
	if lockErr == nil {
		defer lock.Close()
	}
	s, err := a.store.Settings()
	if err != nil {
		return s, pdfSecurityStatus{}, nil, err
	}
	status, id := a.pdfSecurity(s, time.Now(), lockErr)
	return s, status, id, nil
}

func (a *App) initialize() (map[string]any, error) {
	lock, lockErr := a.lockPDFSecurity()
	if lockErr == nil {
		defer lock.Close()
	}
	return a.initializeWithPDFSecurityLock(lockErr)
}

func (a *App) initializeWithPDFSecurityLock(lockErr error) (map[string]any, error) {
	s, e := a.store.Settings()
	if e != nil {
		return nil, e
	}
	defaults, e := a.store.DefaultSettings()
	if e != nil {
		return nil, e
	}
	logo, e := a.currentLogo()
	if e != nil {
		return nil, e
	}
	needsName := strings.TrimSpace(s.Ersteller) == ""
	if lockErr == nil && !needsName && !a.signingSetupAttempted {
		a.signingSetupAttempted = true
		_, e := a.signingIdentity.Ensure(s.Ersteller)
		a.signingSetupFailed = e != nil
	}
	protection, _ := a.pdfSecurity(s, time.Now(), lockErr)
	return map[string]any{"settings": s, "defaults": defaults, "logo": logoData(logo), "mobile": platformIsMobile(), "certificate": protection.Encryption, "templates": a.templates.List(), "pdfSecurity": protection, "needsName": needsName, "buildInfo": currentGitBuildInfo()}, nil
}

func (a *App) setupSigningName(name string) (map[string]any, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 512 || strings.ContainsFunc(name, unicode.IsControl) {
		return nil, errors.New("Bitte einen gültigen Namen eingeben.")
	}
	lock, e := a.lockPDFSecurity()
	if e != nil {
		// A failed security lock must not trap a first-time user in the name
		// dialog. Save just this name without touching either key assignment.
		s, err := a.store.Settings()
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(s.Ersteller) == "" {
			if err = a.store.SaveOnboardingName(name); err != nil {
				return nil, err
			}
		}
		return a.initializeWithPDFSecurityLock(e)
	}
	defer lock.Close()
	s, e := a.store.Settings()
	if e != nil {
		return nil, e
	}
	if strings.TrimSpace(s.Ersteller) == "" {
		s.Ersteller = name
		if e = a.store.SaveSettings(s); e != nil {
			return nil, e
		}
	}
	return a.initializeWithPDFSecurityLock(nil)
}

func (a *App) importSigningIdentity(data, password string) (pdfSecurityStatus, error) {
	// Limit encoded size before decoding, including the optional FileReader header.
	const maxP12Bytes = pdfidentity.MaxPKCS12Size
	if len(data) > base64.StdEncoding.EncodedLen(maxP12Bytes)+128 {
		return pdfSecurityStatus{}, errors.New("Die PKCS#12-Datei ist zu groß.")
	}
	if strings.HasPrefix(data, "data:") {
		header, body, ok := strings.Cut(data, ",")
		if !ok || !strings.HasSuffix(header, ";base64") {
			return pdfSecurityStatus{}, errors.New("Die PKCS#12-Datei kann nicht gelesen werden.")
		}
		data = body
	}
	raw, e := base64.StdEncoding.DecodeString(data)
	defer clear(raw)
	if e != nil || len(raw) > maxP12Bytes {
		return pdfSecurityStatus{}, errors.New("Die PKCS#12-Datei kann nicht gelesen werden.")
	}
	lock, e := a.lockPDFSecurity()
	if e != nil {
		return pdfSecurityStatus{}, e
	}
	defer lock.Close()
	s, e := a.store.Settings()
	if e != nil {
		return pdfSecurityStatus{}, e
	}
	defaults, e := a.store.DefaultSettings()
	if e != nil {
		return pdfSecurityStatus{}, e
	}
	if _, e = a.signingIdentity.ImportChecked(raw, password, func(signer *x509.Certificate) error {
		for _, settings := range []model.Settings{s, defaults} {
			recipient, _ := certificate.Parse(settings.PDFZertifikat)
			if samePDFKey(recipient, signer) {
				return errPDFKeyConflict
			}
		}
		return nil
	}); e != nil {
		return pdfSecurityStatus{}, e
	}
	a.signingSetupAttempted = true
	a.signingSetupFailed = false
	status, _ := a.pdfSecurity(s, time.Now(), nil)
	return status, nil
}

func (a *App) shareSigningMaterial(backup bool, password string) (map[string]bool, error) {
	var data []byte
	var e error
	filename := "PDF-Signaturzertifikat.pem"
	if backup {
		filename = "PDF-Signatur-Backup.p12"
		data, e = a.signingIdentity.Backup(password)
	} else {
		var id *pdfidentity.Identity
		id, e = a.signingIdentity.Load()
		if e == nil {
			data = id.PublicPEM()
		} else {
			e = errors.New("Es ist kein Signaturzertifikat zum Teilen vorhanden.")
		}
	}
	if e != nil {
		return nil, e
	}
	path, e := writePrivateShare(filepath.Join(a.store.Root, "export", "pdf-security"), filename, data)
	if e != nil {
		return nil, e
	}
	handled, e := a.shareFile(path)
	if e != nil || !handled {
		_ = os.RemoveAll(filepath.Dir(path))
	}
	if e == nil && !handled {
		e = errors.New("Die Dateifreigabe wird auf dieser Plattform nicht unterstützt.")
	}
	return map[string]bool{"shared": handled && e == nil}, e
}

// Native share sheets on iOS/macOS read the source asynchronously. Give each
// handoff a private, immutable file, and clean old staging areas on later use.
func writePrivateShare(parent, filename string, data []byte) (string, error) {
	if e := os.MkdirAll(parent, 0700); e != nil {
		return "", e
	}
	if entries, e := os.ReadDir(parent); e == nil {
		cutoff := time.Now().Add(-24 * time.Hour)
		for _, ent := range entries {
			if !ent.IsDir() || !strings.HasPrefix(ent.Name(), ".share-") {
				continue
			}
			if info, err := ent.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.RemoveAll(filepath.Join(parent, ent.Name()))
			}
		}
	}
	folder, e := os.MkdirTemp(parent, ".share-")
	if e != nil {
		return "", e
	}
	path := filepath.Join(folder, filename)
	if e = os.WriteFile(path, data, 0600); e != nil {
		_ = os.RemoveAll(folder)
		return "", e
	}
	return path, nil
}

func initialShare(status pdfSecurityStatus) shareResult {
	result := shareResult{}
	switch status.Encryption.State {
	case certificate.StateValid:
		result.Encrypted = status.Encryption.Usable
	case certificate.StateExpired, certificate.StateNotYetValid:
		result.Encrypted = status.Encryption.Usable
		detail := "Das Verschlüsselungszertifikat ist abgelaufen."
		if status.Encryption.State == certificate.StateNotYetValid {
			detail = "Das Verschlüsselungszertifikat ist noch nicht gültig."
		}
		if result.Encrypted {
			result.Warnings = append(result.Warnings, shareWarning{"encryption." + status.Encryption.State, detail + " Der Bericht wird trotzdem verschlüsselt geteilt."})
		}
	}
	if !result.Encrypted && status.Encryption.State != pdfDisabled {
		detail := "Das Verschlüsselungszertifikat ist nicht verwendbar."
		if status.Encryption.State == certificate.StateMissing {
			detail = "Es ist kein Verschlüsselungszertifikat hinterlegt."
		}
		result.Warnings = append(result.Warnings, shareWarning{"encryption." + status.Encryption.State, detail + " Der Bericht wird unverschlüsselt geteilt."})
	}
	result.Signed = status.Signing.State == certificate.StateValid
	if !result.Signed && status.Signing.State != pdfDisabled {
		detail := "Das Signaturzertifikat ist nicht verwendbar."
		switch status.Signing.State {
		case certificate.StateMissing:
			detail = "Es ist kein Signaturzertifikat verfügbar."
		case certificate.StateExpired:
			detail = "Das Signaturzertifikat ist abgelaufen."
		case certificate.StateNotYetValid:
			detail = "Das Signaturzertifikat ist noch nicht gültig."
		case pdfKeyConflict:
			detail = status.Signing.Message
		}
		result.Warnings = append(result.Warnings, shareWarning{"signing." + status.Signing.State, detail + " Der Bericht wird ohne digitale Signatur geteilt."})
	}
	return result
}

type shareProposal struct {
	reportID      string
	status        pdfSecurityStatus
	recipientHash [sha256.Size]byte
	outcome       shareResult
}

func (a *App) shareReport(r *model.Report, tpl *reporttemplate.Template, pending *shareProposal, confirmation string, legacyRetry bool) (shareResult, error) {
	settings, status, id, e := a.pdfSecuritySnapshot()
	if e != nil {
		return shareResult{}, e
	}
	logo, e := a.currentLogo()
	if e != nil {
		return shareResult{}, e
	}
	render := func(encrypt, sign bool) ([]byte, error) {
		var recipient *x509.Certificate
		var signer *pdf.SigningIdentity
		if encrypt {
			var e error
			recipient, e = certificate.Parse(settings.PDFZertifikat)
			if e != nil {
				return nil, pdf.ErrEncryption
			}
		}
		if sign {
			signer = &pdf.SigningIdentity{Certificate: id.Certificate, Key: id.Key, Chain: id.Chain}
		}
		return pdf.RenderTemplateSecured(r, tpl, logo, settings.FeuerwehrName, a.store.PhotoPath, recipient, signer)
	}
	result, data, e := renderShare(initialShare(status), render, pdf.ErrEncryption, pdf.ErrSigning)
	if e != nil {
		return result, e
	}
	proposal := shareProposal{reportID: r.ID, status: status, recipientHash: sha256.Sum256([]byte(settings.PDFZertifikat)), outcome: result}
	if confirmation != "" || legacyRetry || len(result.Warnings) != 0 {
		if confirmation == "" || pending == nil || pending.outcome.Confirmation != confirmation ||
			pending.reportID != r.ID || pending.status != status || pending.recipientHash != proposal.recipientHash ||
			pending.outcome.Encrypted != result.Encrypted || pending.outcome.Signed != result.Signed ||
			!slices.Equal(pending.outcome.Warnings, result.Warnings) {
			result.Confirmation = rand.Text()
			proposal.outcome = result
			a.pendingShare = &proposal
			return result, nil
		}
	}
	result.Warnings = nil
	path, e := writePrivateShare(filepath.Join(a.store.Root, "export", r.ID), r.Filename(), data)
	if e != nil {
		return result, e
	}
	handled, e := a.shareFile(path)
	if e != nil {
		_ = os.RemoveAll(filepath.Dir(path))
		return result, e
	}
	if !handled {
		if e = platform.Print(path); e != nil {
			_ = os.RemoveAll(filepath.Dir(path))
			return result, e
		}
	}
	result.Shared = true
	return result, nil
}
