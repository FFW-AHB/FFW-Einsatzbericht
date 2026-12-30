package webapp

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ffw-einsatzbericht/internal/model"
	"software.sslmate.com/src/go-pkcs12"
)

func newFinalizedExercise(t *testing.T, app *App) reportView {
	t.Helper()
	call := func(method string, params any) any {
		t.Helper()
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		result, err := app.call(Request{Method: method, Params: raw})
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		return result
	}
	r := call("new", map[string]string{"type": "uebung"}).(reportView)
	r.Data["thema"] = "Testübung"
	r.Data["leiter"] = []any{"Testperson"}
	r.Data["datum"], r.Data["beginn"] = "2026-03-01", "09:00"
	r.Data["endeDatum"], r.Data["ende"] = "2026-03-01", "10:00"
	call("save", map[string]any{"report": r.Report})
	review := call("report.issues", map[string]string{"id": r.ID}).(reportIssueSnapshot)
	return call("report.finalize", map[string]string{"id": r.ID, "revision": review.Revision}).(reportView)
}

func TestPDFSecurityBridgeOnboardingAndShare(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	var shared [][]byte
	var names []string
	app.shareFile = func(path string) (bool, error) {
		b, e := os.ReadFile(path)
		if e != nil {
			return false, e
		}
		shared = append(shared, b)
		names = append(names, filepath.Base(path))
		return true, nil
	}
	call := func(method string, params any, out any) string {
		t.Helper()
		raw, _ := json.Marshal(params)
		response, err := app.call(Request{Method: method, Params: raw})
		if err != nil {
			return err.Error()
		}
		if out != nil {
			b, e := json.Marshal(response)
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, out); e != nil {
				t.Fatal(e)
			}
		}
		return ""
	}
	must := func(method string, params any, out any) {
		t.Helper()
		if msg := call(method, params, out); msg != "" {
			t.Fatal(msg)
		}
	}
	var init struct {
		NeedsName   bool
		PDFSecurity struct {
			Signing struct{ State, Name, Fingerprint string }
		}
		Settings model.Settings
	}
	must("init", nil, &init)
	if !init.NeedsName || init.PDFSecurity.Signing.State != "missing" {
		t.Fatalf("unexpected first launch %+v", init)
	}
	if msg := call("identity.setup", map[string]string{"name": "  "}, nil); msg == "" {
		t.Fatal("blank name accepted")
	}
	must("identity.setup", map[string]string{"name": "  Testperson  "}, &init)
	if init.NeedsName || init.Settings.Ersteller != "Testperson" || init.PDFSecurity.Signing.Name != "Testperson" || init.PDFSecurity.Signing.Fingerprint == "" || init.PDFSecurity.Signing.State != "valid" {
		t.Fatalf("identity not ready %+v", init)
	}
	first := init.PDFSecurity.Signing.Fingerprint
	must("init", nil, &init)
	if init.PDFSecurity.Signing.Fingerprint != first {
		t.Fatal("init replaced signing identity")
	}
	must("identity.sharePublic", nil, nil)
	if !bytes.HasPrefix(shared[0], []byte("-----BEGIN CERTIFICATE-----")) || !strings.HasSuffix(names[0], ".pem") || bytes.Contains(shared[0], []byte("PRIVATE KEY")) {
		t.Fatal("public share isn't certificate-only PEM")
	}
	must("identity.backup", map[string]string{"password": "Test-backup-2026"}, nil)
	if len(shared) != 2 || !strings.HasSuffix(names[1], ".p12") {
		t.Fatal("backup wasn't sent to native sharing")
	}
	backup := base64.StdEncoding.EncodeToString(shared[1])
	if msg := call("identity.import", map[string]string{"password": "Falsch", "data": backup}, nil); msg == "" {
		t.Fatal("incorrect password accepted")
	}
	must("init", nil, &init)
	if init.PDFSecurity.Signing.Fingerprint != first {
		t.Fatal("failed import changed the signing identity")
	}
	must("identity.import", map[string]string{"password": "Test-backup-2026", "data": "data:application/x-pkcs12;base64," + backup}, nil)
	must("init", nil, &init)
	if init.PDFSecurity.Signing.Fingerprint != first {
		t.Fatal("backed-up identity did not round-trip")
	}
	report := newFinalizedExercise(t, app)
	share := func(confirmation ...string) shareResult {
		var result shareResult
		params := map[string]any{"action": "share", "id": report.ID}
		if len(confirmation) > 0 {
			params["confirmation"] = confirmation[0]
		}
		must("export", params, &result)
		return result
	}
	result := share()
	if result.Confirmation == "" || len(result.Warnings) != 1 || result.Warnings[0].Code != "encryption.missing" || len(shared) != 2 {
		t.Fatalf("unexpected warning or native handoff %+v", result)
	}
	result = share(result.Confirmation)
	if !result.Shared || !result.Signed || result.Encrypted || len(shared) != 3 || !bytes.Contains(shared[2], []byte("/ByteRange")) {
		t.Fatalf("expected signed-only output: %+v", result)
	}
	disabled := false
	init.Settings.PDFEncryptionEnabled = &disabled
	init.Settings.PDFSigningEnabled = &disabled
	must("settings.save", map[string]any{"settings": init.Settings}, nil)
	must("settings.import", map[string]any{"settings": model.Settings{Ersteller: "Testperson"}}, nil)
	result = share()
	if !result.Shared || result.Encrypted || result.Signed || len(result.Warnings) != 0 || len(shared) != 4 || bytes.Contains(shared[3], []byte("/ByteRange")) {
		t.Fatalf("intentional off should be silent: %+v", result)
	}
	var after struct {
		PDFSecurity struct {
			Encryption, Signing struct{ State, Fingerprint string }
		}
	}
	must("init", nil, &after)
	if after.PDFSecurity.Encryption.State != "disabled" || after.PDFSecurity.Signing.State != "disabled" || after.PDFSecurity.Signing.Fingerprint != first {
		t.Fatalf("off should preserve identity and report disabled: %+v", after)
	}
	recipient, err := os.ReadFile("../../examples/public-test-pdf-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	init.Settings.PDFZertifikat = string(recipient)
	enabled := true
	init.Settings.PDFEncryptionEnabled = &enabled
	must("settings.save", map[string]any{"settings": init.Settings}, nil)
	result = share()
	if !result.Shared || !result.Encrypted || result.Signed || len(shared) != 5 || !bytes.Contains(shared[4], []byte("/Adobe.PubSec")) || bytes.Contains(shared[4], []byte("/ByteRange")) {
		t.Fatalf("expected encrypted-only output: %+v", result)
	}
	init.Settings.PDFSigningEnabled = &enabled
	must("settings.save", map[string]any{"settings": init.Settings}, nil)
	result = share()
	if !result.Shared || !result.Encrypted || !result.Signed || len(shared) != 6 || !bytes.Contains(shared[5], []byte("/Adobe.PubSec")) || !bytes.Contains(shared[5], []byte("/ByteRange")) {
		t.Fatalf("expected signed and encrypted output: %+v", result)
	}
}

func TestPDFShareReconfirmsChangedProtection(t *testing.T) {
	for _, kind := range []string{"same warnings", "no warnings", "different report", "legacy codes only"} {
		t.Run(kind, func(t *testing.T) {
			app, err := New(t.TempDir(), os.DirFS("../.."))
			if err != nil {
				t.Fatal(err)
			}
			var handoffs int
			app.shareFile = func(string) (bool, error) { handoffs++; return true, nil }
			call := func(method string, params any) any {
				t.Helper()
				raw, _ := json.Marshal(params)
				result, err := app.call(Request{Method: method, Params: raw})
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			call("identity.setup", map[string]string{"name": "Testperson"})
			newReport := func() string { return newFinalizedExercise(t, app).ID }
			id := newReport()
			share := func(params map[string]any) map[string]any {
				params["id"], params["action"] = id, "share"
				raw, _ := json.Marshal(call("export", params))
				var result map[string]any
				if err := json.Unmarshal(raw, &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			first := share(map[string]any{})
			if first["signed"] != true || first["encrypted"] != false || first["shared"] != false {
				t.Fatalf("expected proposed signed-only share: %+v", first)
			}
			noWarnings := kind == "no warnings" || kind == "legacy codes only"
			if kind == "different report" {
				id = newReport()
			} else {
				call("settings.import", map[string]any{"import": map[string]any{
					"pdfSigningEnabled": false, "pdfEncryptionEnabled": !noWarnings,
				}})
			}
			params := map[string]any{"confirmation": first["confirmation"]}
			if kind == "legacy codes only" {
				params = map[string]any{"acceptedWarnings": []string{"encryption.missing"}}
			}
			second := share(params)
			if second["shared"] != false || handoffs != 0 {
				t.Fatalf("stale acknowledgment handed off: %+v", second)
			}
			if second["signed"] != (kind == "different report") || second["encrypted"] != false ||
				(second["warnings"] == nil) != noWarnings ||
				second["confirmation"] == nil || second["confirmation"] == first["confirmation"] {
				t.Fatalf("expected fresh proposal describing current output: %+v", second)
			}
			if _, err := os.Stat(filepath.Join(app.store.Root, "export", id)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unconfirmed proposal created an export directory: %v", err)
			}
			third := share(map[string]any{"confirmation": second["confirmation"]})
			if third["shared"] != true || third["signed"] != second["signed"] || handoffs != 1 {
				t.Fatalf("fresh confirmation did not hand off: %+v", third)
			}
			replay := share(map[string]any{"confirmation": second["confirmation"]})
			if replay["shared"] != false || handoffs != 1 {
				t.Fatalf("acknowledgment replay handed off: %+v", replay)
			}
		})
	}
}

func TestPDFSecurityRejectsSharedPublicKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	makeCert := func(serial int64, usage x509.KeyUsage) *x509.Certificate {
		t.Helper()
		tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "Synthetischer PDF-Test"},
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: usage}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return cert
	}
	recipient := base64.StdEncoding.EncodeToString(makeCert(1, x509.KeyUsageKeyEncipherment).Raw)
	const password = "Synthetisches Testpasswort"
	backup, err := pkcs12.Modern2023.Encode(key, makeCert(2, x509.KeyUsageDigitalSignature), nil, password)
	if err != nil {
		t.Fatal(err)
	}
	identity := map[string]string{"data": base64.StdEncoding.EncodeToString(backup), "password": password}
	for _, kind := range []string{"save", "partial import", "legacy import", "identity import", "default recipient", "external conflict"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			app, err := New(root, os.DirFS("../.."))
			if err != nil {
				t.Fatal(err)
			}
			call := func(method string, params any) (any, error) {
				raw, _ := json.Marshal(params)
				return app.call(Request{Method: method, Params: raw})
			}
			must := func(method string, params any) any {
				t.Helper()
				out, err := call(method, params)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			must("identity.setup", map[string]string{"name": "Andere Testidentität"})
			beforeID, err := app.signingIdentity.Load()
			if err != nil {
				t.Fatal(err)
			}
			if kind == "identity import" || kind == "default recipient" {
				if kind == "default recipient" {
					must("settings.import", map[string]any{"import": map[string]any{"pdfZertifikat": recipient}})
					must("settings.save", map[string]any{"settings": model.Settings{Ersteller: "Andere Testidentität"}})
				} else {
					must("settings.save", map[string]any{"settings": model.Settings{PDFZertifikat: recipient}})
				}
				if _, err := call("identity.import", identity); !errors.Is(err, errPDFKeyConflict) {
					t.Fatalf("expected recipient key conflict, got %v", err)
				}
				if after, err := app.signingIdentity.Load(); err != nil || after.Fingerprint() != beforeID.Fingerprint() {
					t.Fatalf("rejected import replaced the existing identity: %v", err)
				}
				return
			}
			must("identity.import", identity)
			if kind == "external conflict" {
				if err := app.store.SaveSettings(model.Settings{PDFZertifikat: recipient}); err != nil {
					t.Fatal(err)
				}
				var handoffs int
				app.shareFile = func(path string) (bool, error) {
					handoffs++
					b, err := os.ReadFile(path)
					if err != nil {
						return false, err
					}
					if !bytes.Contains(b, []byte("/Adobe.PubSec")) || bytes.Contains(b, []byte("/ByteRange")) {
						t.Fatal("handoff must keep encryption without signing with the conflicting key")
					}
					return true, nil
				}
				report := newFinalizedExercise(t, app)
				params := map[string]string{"id": report.ID, "action": "share"}
				proposal := must("export", params).(shareResult)
				if proposal.Shared || !proposal.Encrypted || proposal.Signed || proposal.Confirmation == "" || len(proposal.Warnings) != 1 || proposal.Warnings[0].Code != "signing.keyConflict" || handoffs != 0 {
					t.Fatalf("external key conflict not safely surfaced: %+v", proposal)
				}
				params["confirmation"] = proposal.Confirmation
				if got := must("export", params).(shareResult); !got.Shared || handoffs != 1 {
					t.Fatalf("conflict blocked explicit share: %+v", got)
				}
				off := false
				must("settings.save", map[string]any{"settings": model.Settings{PDFZertifikat: recipient, PDFSigningEnabled: &off}})
				delete(params, "confirmation")
				if got := must("export", params).(shareResult); !got.Shared || len(got.Warnings) != 0 || handoffs != 2 {
					t.Fatalf("existing conflict prevented disabling signature or still warned: %+v", got)
				}
				return
			}
			logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
			if err != nil {
				t.Fatal(err)
			}
			must("wappen.import", map[string]string{"data": base64.StdEncoding.EncodeToString(logo)})
			must("settings.import", map[string]any{"import": map[string]any{"feuerwehrName": "Vorher"}})
			logoBefore, err := app.currentLogo()
			if err != nil {
				t.Fatal(err)
			}
			method := "settings.import"
			params := map[string]any{"settings": model.Settings{PDFZertifikat: recipient, FeuerwehrName: "Nachher"}}
			if kind == "save" {
				method = "settings.save"
			} else if kind == "partial import" {
				params = map[string]any{"import": map[string]any{"pdfZertifikat": recipient, "feuerwehrName": "Nachher", "feuerwehrwappen": nil}}
			}
			if _, err := call(method, params); !errors.Is(err, errPDFKeyConflict) {
				t.Fatalf("expected signing key conflict, got %v", err)
			}
			current, err := app.store.Settings()
			if err != nil || current.PDFZertifikat != "" || current.FeuerwehrName != "Vorher" {
				t.Fatalf("rejected operation changed current settings: %v", err)
			}
			defaults, err := app.store.DefaultSettings()
			if err != nil || defaults.PDFZertifikat != "" || defaults.FeuerwehrName != "Vorher" {
				t.Fatalf("rejected operation changed default settings: %v", err)
			}
			logoAfter, err := app.currentLogo()
			_, statErr := os.Stat(filepath.Join(root, "feuerwehrwappen.png"))
			if err != nil || statErr != nil || !bytes.Equal(logoBefore, logoAfter) {
				t.Fatalf("rejected operation changed custom logo: %v, %v", err, statErr)
			}
		})
	}
}
