package pdfidentity

import (
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func testRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if runtime.GOOS == "android" {
		root = filepath.Join(root, "files", "ffw-einsatzbericht")
	}
	return root
}

func TestEnsureReopensSameIdentity(t *testing.T) {
	root := testRoot(t)
	first, err := Open(root).Ensure("  Tanja Müller  ")
	if err != nil {
		t.Fatal(err)
	}
	if first.Certificate.Subject.CommonName != "Tanja Müller" {
		t.Fatalf("unexpected subject: %q", first.Certificate.Subject.CommonName)
	}
	if err := first.Certificate.CheckSignature(first.Certificate.SignatureAlgorithm, first.Certificate.RawTBSCertificate, first.Certificate.Signature); err != nil {
		t.Fatal(err)
	}
	block, remainder := pem.Decode(first.PublicPEM())
	if block == nil || block.Type != "CERTIFICATE" || len(remainder) != 0 {
		t.Fatal("PublicPEM must contain only the leaf certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !cert.Equal(first.Certificate) {
		t.Fatalf("public PEM does not match: %v", err)
	}
	sum := sha256.Sum256(cert.Raw)
	if first.Fingerprint() != hex.EncodeToString(sum[:]) {
		t.Fatal("fingerprint must be SHA-256 of the certificate DER")
	}
	reopened, err := Open(root).Ensure("Nora Brandt")
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Certificate.Equal(first.Certificate) {
		t.Fatal("name change overwrote identity")
	}
	message := sha256.Sum256([]byte("synthetic PDF content"))
	signature, err := reopened.Key.Sign(rand.Reader, message[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err := cert.CheckSignature(x509.SHA256WithRSA, []byte("synthetic PDF content"), signature); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(Open(root).path())
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0600 {
			t.Fatalf("identity file mode: %o", st.Mode().Perm())
		}
	}
}

func TestEnsureRequiresNameOnlyWhenMissing(t *testing.T) {
	s := Open(testRoot(t))
	if _, err := s.Load(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing identity: %v", err)
	}
	if _, err := s.Ensure(" \t"); !errors.Is(err, ErrNameRequired) {
		t.Fatalf("missing name: %v", err)
	}
	if _, err := s.Load(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("identity unexpectedly created: %v", err)
	}
	if _, err := s.Ensure("Tanja Müller"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ensure(""); err != nil {
		t.Fatalf("existing identity needs no name: %v", err)
	}
}

func TestEnsureNeverOverwritesCorruptIdentity(t *testing.T) {
	s := Open(testRoot(t))
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	const corrupt = "malformed local identity"
	if err := os.WriteFile(s.path(), []byte(corrupt), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ensure("Ersatzname"); !errors.Is(err, ErrInvalidIdentity) {
		t.Fatalf("corruption: %v", err)
	}
	if got, err := os.ReadFile(s.path()); err != nil || string(got) != corrupt {
		t.Fatalf("corrupted identity was overwritten: %v", err)
	}
}

func TestConcurrentEnsureAcrossStores(t *testing.T) {
	root := testRoot(t)
	const workers = 8
	type result struct {
		id  *Identity
		err error
	}
	start := make(chan struct{})
	results := make(chan result, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			id, err := Open(root).Ensure("Gleichzeitige Erzeugung")
			results <- result{id, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var fingerprint string
	for got := range results {
		if got.err != nil {
			t.Fatal(got.err)
		}
		if fingerprint != "" && got.id.Fingerprint() != fingerprint {
			t.Fatal("concurrent first use produced multiple identities")
		}
		fingerprint = got.id.Fingerprint()
	}
}
