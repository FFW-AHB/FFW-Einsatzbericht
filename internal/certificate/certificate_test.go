package certificate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func testCertificate(t *testing.T, notBefore, notAfter time.Time, usage x509.KeyUsage, ec bool) string {
	t.Helper()
	var public any
	var private any
	var err error
	if ec {
		private, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		public = &private.(*ecdsa.PrivateKey).PublicKey
	} else {
		private, err = rsa.GenerateKey(rand.Reader, 2048)
		public = &private.(*rsa.PrivateKey).PublicKey
	}
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(42), Subject: pkix.Name{CommonName: "PDF-Testempfaenger"},
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: usage,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, public, private)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestClassifyCertificateStates(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	valid := testCertificate(t, now.Add(-time.Hour), now.Add(time.Hour), x509.KeyUsageKeyEncipherment, false)
	expired := testCertificate(t, now.Add(-2*time.Hour), now.Add(-time.Hour), x509.KeyUsageKeyEncipherment, false)
	future := testCertificate(t, now.Add(time.Hour), now.Add(2*time.Hour), x509.KeyUsageKeyEncipherment, false)
	signingOnly := testCertificate(t, now.Add(-time.Hour), now.Add(time.Hour), x509.KeyUsageDigitalSignature, false)
	ec := testCertificate(t, now.Add(-time.Hour), now.Add(time.Hour), x509.KeyUsageKeyEncipherment, true)

	for _, tc := range []struct {
		name, raw, state string
		usable           bool
	}{
		{"missing", "", StateMissing, false},
		{"valid", valid, StateValid, true},
		{"expired", expired, StateExpired, true},
		{"not yet valid", future, StateNotYetValid, true},
		{"malformed", "not a certificate", StateInvalid, false},
		{"signing only", signingOnly, StateInvalid, false},
		{"unsupported ec", ec, StateInvalid, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := Classify(tc.raw, now)
			if status.State != tc.state || status.Usable != tc.usable {
				t.Fatalf("got state=%q usable=%v: %#v", status.State, status.Usable, status)
			}
			if tc.state == StateValid && (status.Fingerprint == "" || status.Subject == "" || status.NotAfter == "") {
				t.Fatalf("valid certificate metadata missing: %#v", status)
			}
		})
	}
}

func TestParseAcceptsBase64DER(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	raw := testCertificate(t, now.Add(-time.Hour), now.Add(time.Hour), x509.KeyUsageKeyEncipherment, false)
	block, _ := pem.Decode([]byte(raw))
	cert, err := Parse(EncodeDER(block.Bytes))
	if err != nil || cert.SerialNumber.Cmp(big.NewInt(42)) != 0 {
		t.Fatalf("base64 DER was not parsed: %v", err)
	}
}
