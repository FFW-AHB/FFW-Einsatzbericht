// Package pdfidentity manages the device-local PDF signing identity.
package pdfidentity

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	fileName        = "identity.der"
	maxIdentitySize = 1 << 20
	maxChainLength  = 16
	maxNameBytes    = 512
)

var (
	ErrNameRequired    = errors.New("für eine neue PDF-Signaturidentität fehlt der Name")
	ErrInvalidIdentity = errors.New("ungültige PDF-Signaturidentität")
	ErrNotActive       = errors.New("PDF-Signaturzertifikat ist abgelaufen oder noch nicht gültig")

	// The app may open separate handles to the same directory. Serialize the
	// read/modify/write sequence for all handles, not just for a single Store.
	storeMu sync.Mutex
)

// Identity contains a signing certificate, its private key and optional issuers.
// A loaded identity is a snapshot; modifying it never changes the store.
type Identity struct {
	Certificate *x509.Certificate
	Key         crypto.Signer
	Chain       []*x509.Certificate
}

// PublicPEM returns only the leaf certificate, without key or chain.
func (id *Identity) PublicPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: id.Certificate.Raw})
}

// Fingerprint returns the lowercase hexadecimal SHA-256 digest of the leaf DER.
func (id *Identity) Fingerprint() string {
	sum := sha256.Sum256(id.Certificate.Raw)
	return hex.EncodeToString(sum[:])
}

// Store holds the path to one local identity, without caching private material.
type Store struct {
	dir     string
	openErr error
}

// Open selects the platform-private identity directory for the given app data
// root. It does not create files or load/generate an identity.
func Open(root string) *Store {
	if root == "" {
		return &Store{openErr: errors.New("Datenverzeichnis für PDF-Signatur fehlt")}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return &Store{openErr: err}
	}
	dir, err := identityDir(abs)
	return &Store{dir: dir, openErr: err}
}

func (s *Store) path() string { return filepath.Join(s.dir, fileName) }

// Load returns the structurally valid identity, including an inactive one, or an
// error. A missing identity can be distinguished with errors.Is(err, os.ErrNotExist).
func (s *Store) Load() (*Identity, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	return s.load()
}

// Ensure returns the current identity. Only an absent identity is generated;
// an invalid or expired identity must be explicitly replaced via Import.
func (s *Store) Ensure(name string) (*Identity, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	id, err := s.load()
	if err == nil {
		if !id.active(time.Now()) {
			return nil, ErrNotActive
		}
		return id, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if len(name) > maxNameBytes || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return nil, errors.New("Name für die PDF-Signatur ist ungültig oder zu lang")
	}
	id, err = generate(name, time.Now())
	if err != nil {
		return nil, err
	}
	if err := s.save(id, false); err != nil {
		// Another process may have published its first identity while generating.
		if errors.Is(err, os.ErrExist) {
			id, err := s.load()
			if err == nil && !id.active(time.Now()) {
				return nil, ErrNotActive
			}
			return id, err
		}
		return nil, err
	}
	return id, nil
}

func generate(name string, now time.Time) (*Identity, error) {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	serial.Add(serial, big.NewInt(1))
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(5, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &Identity{Certificate: cert, Key: key}, nil
}

type diskIdentity struct {
	Version     int
	Key         []byte
	Certificate []byte
	Chain       [][]byte
}

func (s *Store) load() (*Identity, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	if err := s.checkDir(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(s.path())
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) || info.Size() > maxIdentitySize {
		return nil, fmt.Errorf("%w: unsichere oder zu große lokale Datei", ErrInvalidIdentity)
	}
	file, err := os.Open(s.path())
	if errors.Is(err, os.ErrNotExist) {
		// A file was present when checked; don't accidentally create a replacement.
		return nil, ErrInvalidIdentity
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) {
		return nil, ErrInvalidIdentity
	}
	data, err := io.ReadAll(io.LimitReader(file, maxIdentitySize+1))
	if err != nil {
		return nil, err
	}
	defer clear(data)
	return decodeDisk(data)
}

func decodeDisk(data []byte) (*Identity, error) {
	var stored diskIdentity
	if len(data) > maxIdentitySize {
		return nil, ErrInvalidIdentity
	}
	if rest, err := asn1.Unmarshal(data, &stored); err != nil || len(rest) != 0 || stored.Version != 1 || len(stored.Chain) > maxChainLength {
		return nil, ErrInvalidIdentity
	}
	key, err := x509.ParsePKCS8PrivateKey(stored.Key)
	if err != nil {
		return nil, ErrInvalidIdentity
	}
	// X.509 retains the DER bytes it is passed; keep public bytes independent
	// of the temporary input buffer containing the private key.
	cert, err := x509.ParseCertificate(bytes.Clone(stored.Certificate))
	if err != nil {
		return nil, ErrInvalidIdentity
	}
	chain := make([]*x509.Certificate, 0, len(stored.Chain))
	for _, der := range stored.Chain {
		issuer, err := x509.ParseCertificate(bytes.Clone(der))
		if err != nil {
			return nil, ErrInvalidIdentity
		}
		chain = append(chain, issuer)
	}
	return validatedIdentity(key, cert, chain)
}

func (id *Identity) active(now time.Time) bool {
	return !now.Before(id.Certificate.NotBefore) && now.Before(id.Certificate.NotAfter)
}

func validatedIdentity(key any, cert *x509.Certificate, chain []*x509.Certificate) (*Identity, error) {
	if cert == nil || cert.IsCA || !cert.NotAfter.After(cert.NotBefore) || len(cert.UnhandledCriticalExtensions) != 0 || len(chain) > maxChainLength || !allowsSigning(cert) {
		return nil, ErrInvalidIdentity
	}
	var signer crypto.Signer
	switch k := key.(type) {
	case *rsa.PrivateKey:
		if !k.PublicKey.Equal(cert.PublicKey) || k.N.BitLen() < 2048 || k.N.BitLen() > 8192 || len(k.Primes) != 2 {
			return nil, ErrInvalidIdentity
		}
		signer = k
	case *ecdsa.PrivateKey:
		if !k.PublicKey.Equal(cert.PublicKey) || k.Params().BitSize < 256 {
			return nil, ErrInvalidIdentity
		}
		signer = k
	default:
		return nil, ErrInvalidIdentity
	}
	return &Identity{Certificate: cert, Key: signer, Chain: chain}, nil
}

func allowsSigning(cert *x509.Certificate) bool {
	extendedOK := true
	for _, ext := range cert.Extensions {
		switch {
		case ext.Id.Equal(asn1.ObjectIdentifier{2, 5, 29, 15}): // keyUsage
			if cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
				return false
			}
		case ext.Id.Equal(asn1.ObjectIdentifier{2, 5, 29, 37}): // extendedKeyUsage
			extendedOK = false
			for _, usage := range cert.ExtKeyUsage {
				if usage == x509.ExtKeyUsageAny {
					extendedOK = true
				}
			}
			for _, usage := range cert.UnknownExtKeyUsage {
				if usage.Equal(asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 3, 36}) || // RFC 9336 documentSigning
					usage.Equal(asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 10, 3, 12}) { // Microsoft document signing
					extendedOK = true
				}
			}
		}
	}
	return extendedOK
}

func (s *Store) checkDir() error {
	st, err := os.Lstat(s.dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || (runtime.GOOS != "windows" && st.Mode().Perm() != 0700) {
		return fmt.Errorf("%w: unsicheres Signaturverzeichnis", ErrInvalidIdentity)
	}
	return nil
}

func (s *Store) save(id *Identity, replace bool) error {
	if s.openErr != nil {
		return s.openErr
	}
	key, err := x509.MarshalPKCS8PrivateKey(id.Key)
	if err != nil {
		return err
	}
	defer clear(key)
	stored := diskIdentity{Version: 1, Key: key, Certificate: id.Certificate.Raw}
	for _, cert := range id.Chain {
		stored.Chain = append(stored.Chain, cert.Raw)
	}
	data, err := asn1.Marshal(stored)
	if err != nil {
		return err
	}
	defer clear(data)
	if len(data) > maxIdentitySize {
		return ErrInvalidIdentity
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	if err := s.checkDir(); err != nil {
		return err
	}
	// Set backup exclusion before creating even a temporary private-key file.
	if err := prepareIdentityDir(s.dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".identity-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return publishIdentity(f.Name(), s.path(), replace)
}
