//go:build linux && !android

package webapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"ffw-einsatzbericht/internal/model"
	"software.sslmate.com/src/go-pkcs12"
)

func TestPDFSecurityMutationsWaitForOtherProcess(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "PDF-Test"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	const password = "Synthetisches Testpasswort"
	p12, err := pkcs12.Modern2023.Encode(key, cert, nil, password)
	if err != nil {
		t.Fatal(err)
	}
	recipient := model.Settings{PDFZertifikat: base64.StdEncoding.EncodeToString(der)}
	identity := map[string]string{"data": base64.StdEncoding.EncodeToString(p12), "password": password}
	for _, tc := range []struct {
		name, method string
		params       any
		whileLocked  func(*App) error
	}{
		{"settings save", "settings.save", map[string]any{"settings": recipient}, func(a *App) error { _, e := a.signingIdentity.Import(p12, password); return e }},
		{"partial settings import", "settings.import", map[string]any{"import": recipient}, func(a *App) error { _, e := a.signingIdentity.Import(p12, password); return e }},
		{"legacy settings import", "settings.import", map[string]any{"settings": recipient}, func(a *App) error { _, e := a.signingIdentity.Import(p12, password); return e }},
		{"identity import", "identity.import", identity, func(a *App) error { return a.store.SaveDefaultSettings(recipient) }},
		{"identity setup", "identity.setup", map[string]string{"name": "Zweiter Name"}, func(a *App) error { return a.store.SaveSettings(model.Settings{Ersteller: "Erster Name"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			app, err := New(root, os.DirFS("../.."))
			if err != nil {
				t.Fatal(err)
			}
			// Use the kernel directly: an in-process mutex cannot satisfy this test.
			lock, err := os.OpenFile(filepath.Join(root, ".pdf-security.lock"), os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
				t.Fatal(err)
			}
			lockInfo, err := lock.Stat()
			if err != nil {
				t.Fatal(err)
			}
			params, err := json.Marshal(tc.params)
			if err != nil {
				t.Fatal(err)
			}
			request, err := json.Marshal(Request{Method: tc.method, Params: params})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "request.json")
			if err := os.WriteFile(path, request, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPDFSecurityMutationSubprocess$")
			cmd.Env = append(os.Environ(), "FFW_PDF_LOCK_REQUEST="+path)
			var diagnostics bytes.Buffer
			cmd.Stdout, cmd.Stderr = &diagnostics, &diagnostics
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			// Wait for the child to actually open this lock file, rather than
			// guessing how long its scheduler will take to reach the RPC.
			fdDir := fmt.Sprintf("/proc/%d/fd", cmd.Process.Pid)
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
		waiting:
			for {
				select {
				case err := <-done:
					t.Fatalf("mutation exited before taking the shared lock: %v\n%s", err, &diagnostics)
				case <-ctx.Done():
					<-done
					t.Fatal("subprocess did not open the shared lock file:", ctx.Err())
				case <-ticker.C:
					fds, _ := os.ReadDir(fdDir)
					for _, fd := range fds {
						if info, err := os.Stat(filepath.Join(fdDir, fd.Name())); err == nil && os.SameFile(info, lockInfo) {
							break waiting
						}
					}
				}
			}
			if err := tc.whileLocked(app); err != nil {
				t.Error(err)
			}
			if err := lock.Close(); err != nil {
				t.Error(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("mutation did not observe the previously committed change: %v\n%s", err, &diagnostics)
			}
			if info, err := os.Stat(lock.Name()); err != nil || !os.SameFile(info, lockInfo) {
				t.Fatal("the same lock file must remain after release:", err)
			}
		})
	}
}

func TestPDFSecurityMutationSubprocess(t *testing.T) {
	path := os.Getenv("FFW_PDF_LOCK_REQUEST")
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var request Request
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	app, err := New(filepath.Dir(path), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	out, err := app.call(request)
	if request.Method == "identity.setup" {
		if err != nil {
			t.Fatal(err)
		}
		if got := out.(map[string]any)["settings"].(model.Settings).Ersteller; got != "Erster Name" {
			t.Fatalf("setup overwrote saved name: %q", got)
		}
	} else if !errors.Is(err, errPDFKeyConflict) {
		t.Fatalf("expected key conflict, got %v", err)
	}
}

func TestPDFSecurityLockFailureDoesNotBlockStartupOrReportShare(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := os.ReadFile("../../examples/public-test-pdf-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.store.SaveSettings(model.Settings{PDFZertifikat: string(recipient)}); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".pdf-security.lock"), 0700); err != nil {
		t.Fatal(err)
	}
	call := func(method string, params any) any {
		t.Helper()
		raw, _ := json.Marshal(params)
		out, err := app.call(Request{Method: method, Params: raw})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	init := call("init", nil).(map[string]any)
	if init["needsName"] != true {
		t.Fatal("first startup must ask for the name")
	}
	init = call("identity.setup", map[string]string{"name": "Testperson"}).(map[string]any)
	if init["needsName"] != false || init["settings"].(model.Settings).Ersteller != "Testperson" || init["pdfSecurity"].(pdfSecurityStatus).Signing.State != "invalid" {
		t.Fatalf("startup did not report signing unavailable: %+v", init["pdfSecurity"])
	}
	app, err = New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	init = call("init", nil).(map[string]any)
	if init["needsName"] != false || init["settings"].(model.Settings).PDFZertifikat != string(bytes.TrimSpace(recipient)) {
		t.Fatal("fallback name was not persisted without changing the existing recipient")
	}
	var shared bool
	app.shareFile = func(string) (bool, error) { shared = true; return true, nil }
	report := newFinalizedExercise(t, app)
	params := map[string]string{"action": "share", "id": report.ID}
	proposal := call("export", params).(shareResult)
	if proposal.Confirmation == "" || proposal.Signed || shared || !proposal.Encrypted || len(proposal.Warnings) != 1 || proposal.Warnings[0].Code != "signing.invalid" {
		t.Fatalf("expected a warning and no share yet: %+v", proposal)
	}
	params["confirmation"] = proposal.Confirmation
	if result := call("export", params).(shareResult); !result.Shared || !shared || result.Signed || !result.Encrypted {
		t.Fatalf("lock failure prevented unsigned share: %+v", result)
	}
}

func TestPDFSecurityLockIsReleasedBeforeNativeShare(t *testing.T) {
	root := t.TempDir()
	app, err := New(root, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	off := false
	call := func(method string, params any) any {
		t.Helper()
		raw, _ := json.Marshal(params)
		out, err := app.call(Request{Method: method, Params: raw})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	call("settings.save", map[string]any{"settings": model.Settings{PDFSigningEnabled: &off, PDFEncryptionEnabled: &off}})
	app.shareFile = func(string) (bool, error) {
		lock, err := os.OpenFile(filepath.Join(root, ".pdf-security.lock"), os.O_RDWR, 0600)
		if err != nil {
			return false, err
		}
		defer lock.Close()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return false, fmt.Errorf("PDF security was still locked during native handoff: %w", err)
		}
		return true, nil
	}
	report := newFinalizedExercise(t, app)
	if share := call("export", map[string]string{"action": "share", "id": report.ID}).(shareResult); !share.Shared {
		t.Fatalf("expected native handoff: %+v", share)
	}
}
