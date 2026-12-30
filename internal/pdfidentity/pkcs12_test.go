package pdfidentity

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

const testPassword = "Synthetic-test-only-6ddf7b2c"

func TestBackupAndImportRoundTrip(t *testing.T) {
	source := Open(testRoot(t))
	initial, err := source.Ensure("Tanja Müller")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Backup(" \t"); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("empty backup password: %v", err)
	}
	backup, err := source.Backup(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(backup, initial.Certificate.Raw) {
		t.Fatal("backup includes cleartext certificate")
	}
	targetRoot := testRoot(t)
	target := Open(targetRoot)
	if _, err := target.Ensure("Vorherige Identität"); err != nil {
		t.Fatal(err)
	}
	restored, err := target.Import(backup, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !initial.Certificate.Equal(restored.Certificate) || initial.Fingerprint() != restored.Fingerprint() {
		t.Fatal("round trip changed the certificate")
	}
	reopened, err := Open(targetRoot).Load()
	if err != nil || !reopened.Certificate.Equal(initial.Certificate) {
		t.Fatalf("reopen after import: %v", err)
	}
}

func TestFailedImportPreservesIdentity(t *testing.T) {
	s := Open(testRoot(t))
	initial, err := s.Ensure("Tanja Müller")
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(s.path())
	if err != nil {
		t.Fatal(err)
	}
	assertUnchanged := func(t *testing.T) {
		t.Helper()
		current, err := os.ReadFile(s.path())
		if err != nil || !bytes.Equal(current, old) {
			t.Fatalf("identity bytes changed: %v", err)
		}
		got, err := s.Load()
		if err != nil || !got.Certificate.Equal(initial.Certificate) {
			t.Fatalf("identity changed: %v", err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	base := x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "Importtest"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature}
	cert := makeCert(t, &base, &base, key, key)
	export := func(t *testing.T, privateKey *rsa.PrivateKey, cert *x509.Certificate) []byte {
		t.Helper()
		data, err := pkcs12.Modern2023.Encode(privateKey, cert, nil, testPassword)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	t.Run("wrong password", func(t *testing.T) {
		if _, err := s.Import(export(t, key, cert), "wrong"); err == nil {
			t.Fatal("wrong password accepted")
		}
		assertUnchanged(t)
	})
	t.Run("corrupt data", func(t *testing.T) {
		if _, err := s.Import([]byte("corrupt"), testPassword); err == nil {
			t.Fatal("corruption accepted")
		}
		assertUnchanged(t)
	})
	t.Run("invalid MAC iteration count", func(t *testing.T) {
		data, err := pkcs12.Modern2023.WithIterations(1).Encode(key, cert, nil, testPassword)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Version  int
			AuthSafe asn1.RawValue
			MAC      struct {
				Digest     asn1.RawValue
				Salt       []byte
				Iterations int `asn1:"optional,default:1"`
			}
		}
		if rest, err := asn1.Unmarshal(data, &envelope); err != nil || len(rest) != 0 {
			t.Fatalf("test fixture decoding: %v", err)
		}
		envelope.MAC.Iterations = -1
		data, err = asn1.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Import(data, testPassword); !errors.Is(err, ErrInvalidIdentity) {
			t.Fatalf("out-of-range iteration count: %v", err)
		}
		assertUnchanged(t)
	})
	t.Run("oversize", func(t *testing.T) {
		if _, err := s.Import(make([]byte, MaxPKCS12Size+1), testPassword); err == nil {
			t.Fatal("oversize accepted")
		}
		assertUnchanged(t)
	})
	t.Run("key mismatch", func(t *testing.T) {
		if _, err := s.Import(export(t, other, cert), testPassword); !errors.Is(err, ErrInvalidIdentity) {
			t.Fatalf("key mismatch: %v", err)
		}
		assertUnchanged(t)
	})
	for _, tc := range []struct {
		name     string
		change   func(*x509.Certificate)
		expected error
	}{
		{"expired", func(c *x509.Certificate) { c.NotBefore = now.Add(-2 * time.Hour); c.NotAfter = now.Add(-time.Hour) }, ErrNotActive},
		{"future", func(c *x509.Certificate) { c.NotBefore = now.Add(time.Minute) }, ErrNotActive},
		{"encryption only", func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageKeyEncipherment }, ErrInvalidIdentity},
		{"unrelated extended usage", func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth} }, ErrInvalidIdentity},
		{"certificate authority", func(c *x509.Certificate) { c.IsCA = true }, ErrInvalidIdentity},
		{"unknown critical extension", func(c *x509.Certificate) {
			c.ExtraExtensions = []pkix.Extension{{Id: []int{1, 2, 3, 4}, Critical: true, Value: []byte{5, 0}}}
		}, ErrInvalidIdentity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := base
			tc.change(&invalid)
			if _, err := s.Import(export(t, key, makeCert(t, &invalid, &invalid, key, key)), testPassword); !errors.Is(err, tc.expected) {
				t.Fatalf("import: %v", err)
			}
			assertUnchanged(t)
		})
	}
}

func TestInactiveLocalIdentityCanBeReadAndBackedUpButNotEnsured(t *testing.T) {
	s := Open(testRoot(t))
	now := time.Now()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	expired := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Abgelaufen"}, NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(-time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	cert := makeCert(t, expired, expired, key, key)
	if err := s.save(&Identity{Certificate: cert, Key: key}, false); err != nil {
		t.Fatal(err)
	}
	id, err := s.Load()
	if err != nil || !id.Certificate.Equal(cert) {
		t.Fatalf("could not read expired identity: %v", err)
	}
	if _, err := s.Backup(testPassword); err != nil {
		t.Fatalf("could not back up expired identity: %v", err)
	}
	if _, err := s.Ensure("Ersatzname"); !errors.Is(err, ErrNotActive) {
		t.Fatalf("ensure expired: %v", err)
	}
	id, err = s.Load()
	if err != nil || !id.Certificate.Equal(cert) {
		t.Fatalf("expired identity overwritten: %v", err)
	}
}

func TestPKCS12OpenSSLInteroperability(t *testing.T) {
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("OpenSSL unavailable")
	}
	root := testRoot(t)
	dir := t.TempDir()
	s := Open(root)
	initial, err := s.Ensure("OpenSSL Test")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.Backup(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(dir, "app.p12")
	if err := os.WriteFile(backupPath, backup, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(password string, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, openssl, args...)
		cmd.Stdin = strings.NewReader(password + "\n")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("openssl %s: %v: %s", args[0], err, out)
		}
		return out
	}
	info := string(run(testPassword, "pkcs12", "-in", backupPath, "-passin", "stdin", "-info", "-noout"))
	if !strings.Contains(info, "AES-256-CBC") || !strings.Contains(info, "PBKDF2") {
		t.Fatalf("unexpected PKCS#12 algorithms: %s", info)
	}
	crtPath, keyPath, inputPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"), filepath.Join(dir, "openssl.p12")
	run(testPassword, "pkcs12", "-in", backupPath, "-passin", "stdin", "-clcerts", "-nokeys", "-out", crtPath)
	raw, err := os.ReadFile(crtPath)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := pem.Decode(raw)
	if leaf == nil || !bytes.Equal(leaf.Bytes, initial.Certificate.Raw) {
		t.Fatal("OpenSSL extracted the wrong certificate")
	}
	run(testPassword, "pkcs12", "-in", backupPath, "-passin", "stdin", "-nocerts", "-nodes", "-out", keyPath)
	run(testPassword, "pkcs12", "-export", "-inkey", keyPath, "-in", crtPath, "-out", inputPath, "-passout", "stdin", "-keypbe", "AES-256-CBC", "-certpbe", "AES-256-CBC", "-macalg", "sha256")
	opensslBackup, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Open(testRoot(t)).Import(opensslBackup, testPassword)
	if err != nil || !restored.Certificate.Equal(initial.Certificate) {
		t.Fatalf("could not restore OpenSSL output: %v", err)
	}
}

func TestBackupPreservesImportedECDSAChain(t *testing.T) {
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(20), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true,
	}
	issuer := makeCert(t, ca, ca, rootKey, rootKey)
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(21), Subject: pkix.Name{CommonName: "ECDSA test"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		KeyUsage:           x509.KeyUsageDigitalSignature,
		UnknownExtKeyUsage: []asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 36}},
	}
	cert := makeCert(t, leaf, issuer, signKey, rootKey)
	input, err := pkcs12.Modern2026.Encode(signKey, cert, []*x509.Certificate{issuer}, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	s := Open(testRoot(t))
	if _, err := s.Import(input, testPassword); err != nil {
		t.Fatal(err)
	}
	backup, err := s.Backup(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	key, got, chain, err := pkcs12.DecodeChain(backup, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(cert) || len(chain) != 1 || !chain[0].Equal(issuer) || !signKey.Equal(key) {
		t.Fatal("backup changed the certificate, issuer chain or private key")
	}
}

func makeCert(t *testing.T, tmpl, parent *x509.Certificate, public, signer crypto.Signer) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, public.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
