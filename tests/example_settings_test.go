//go:build !android

package tests

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"slices"
	"strings"
	"testing"

	"ffw-einsatzbericht/internal/certificate"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/webapp"
)

func importExampleSettings(t *testing.T, root string) *webapp.App {
	t.Helper()
	raw, err := os.ReadFile("examples/settings.example.json")
	if err != nil {
		t.Fatal(err)
	}
	a, err := webapp.New(root, resources)
	if err != nil {
		t.Fatal(err)
	}
	callExampleBridge(t, a, "settings.import", map[string]any{"import": json.RawMessage(raw)}, nil)
	return a
}

func callExampleBridge(t *testing.T, a *webapp.App, method string, params any, result any) {
	t.Helper()
	req, err := json.Marshal(map[string]any{"id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal([]byte(a.Handle(string(req))), &response); err != nil || response.Error != "" {
		t.Fatalf("%s: %v %s", method, err, response.Error)
	}
	if result != nil {
		if err := json.Unmarshal(response.Result, result); err != nil {
			t.Fatalf("%s result: %v", method, err)
		}
	}
}

func TestExampleSettingsImportRoster(t *testing.T) {
	a := importExampleSettings(t, t.TempDir())
	var initial struct {
		Settings model.Settings `json:"settings"`
	}
	callExampleBridge(t, a, "init", nil, &initial)
	if want := []string{"LF16/12 - 40/1", "MZF - 11/1", "Anhänger"}; !slices.Equal(initial.Settings.Fahrzeuge, want) {
		t.Errorf("vehicles = %q, want %q", initial.Settings.Fahrzeuge, want)
	}
	seen := map[string]bool{}
	for _, group := range []struct {
		name   string
		roster []string
		count  int
	}{
		{"Aktive", initial.Settings.Aktive, 20},
		{"Jugend", initial.Settings.Jugend, 5},
	} {
		if len(group.roster) != group.count {
			t.Errorf("%s count = %d, want %d", group.name, len(group.roster), group.count)
		}
		for _, name := range group.roster {
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" || seen[key] {
				t.Errorf("%s has empty or repeated name %q", group.name, name)
			}
			seen[key] = true
		}
	}
}

func TestExampleSettingsImportPublicTestCertificate(t *testing.T) {
	a := importExampleSettings(t, t.TempDir())
	var initial struct {
		Settings    model.Settings     `json:"settings"`
		Certificate certificate.Status `json:"certificate"`
	}
	callExampleBridge(t, a, "init", nil, &initial)
	if got := initial.Certificate; got.State != certificate.StateValid || !got.Usable {
		t.Fatalf("imported example certificate is not valid for sharing: %+v", got)
	}

	const label = "PUBLIC TEST FIXTURE"
	publicPEM, err := os.ReadFile("examples/public-test-pdf-cert.pem")
	if err != nil {
		t.Fatal(err)
	}
	// Git may check out the standalone PEM with CRLF, while JSON escapes
	// the embedded PEM's LF line endings. Compare all other bytes exactly.
	normalizePEM := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	if want := normalizePEM(string(publicPEM)); normalizePEM(initial.Settings.PDFZertifikat) != want || !strings.HasPrefix(want, "-----BEGIN CERTIFICATE-----") {
		t.Fatal("imported pdfZertifikat must contain exactly the standalone public PEM certificate")
	}
	cert, err := certificate.Parse(initial.Settings.PDFZertifikat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cert.Subject.CommonName, label) {
		t.Errorf("certificate subject does not label the test fixture: %q", cert.Subject.CommonName)
	}
	if cert.NotAfter.Before(cert.NotBefore.AddDate(19, 0, 0)) || cert.NotAfter.After(cert.NotBefore.AddDate(21, 0, 0)) {
		t.Errorf("expected approximately 20 years of validity, got %v to %v", cert.NotBefore, cert.NotAfter)
	}

	keyPEM, err := os.ReadFile("examples/public-test-pdf-key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(keyPEM), "# "+label) {
		t.Error("private test key must carry a warning before the PEM block")
	}
	keyBlock, rest := pem.Decode(keyPEM)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" || strings.TrimSpace(string(rest)) != "" {
		t.Fatal("expected exactly one PKCS#8 private key PEM block")
	}
	parsedKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key, ok := parsedKey.(*rsa.PrivateKey)
	if !ok || !key.PublicKey.Equal(cert.PublicKey) {
		t.Fatal("private test key does not match the public certificate")
	}
}
