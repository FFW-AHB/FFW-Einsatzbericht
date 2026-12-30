package pdfidentity

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"software.sslmate.com/src/go-pkcs12"
)

// MaxPKCS12Size is the byte limit for an imported or exported backup.
const MaxPKCS12Size = 1 << 20

const (
	backupIterations = 200_000
	maxPasswordBytes = 1024
)

var ErrPasswordRequired = errors.New("für die PKCS#12-Sicherung fehlt ein Passwort")

// Backup encodes the current identity (including its optional issuers) using
// password-based PKCS#12 protection. The caller should select a strong password
// and keep it separate from the backup. Inactive identities can be backed up.
func (s *Store) Backup(password string) ([]byte, error) {
	if strings.TrimSpace(password) == "" {
		return nil, ErrPasswordRequired
	}
	if !validPasswordInput(password) {
		return nil, errors.New("PKCS#12-Sicherungspasswort ist ungültig oder zu lang")
	}
	id, err := s.Load()
	if err != nil {
		return nil, err
	}
	// Use AES-256/PBKDF2/HMAC-SHA-256 (interoperable with OpenSSL 3.0) with an
	// elevated work factor rather than the library's compatibility default.
	p12, err := pkcs12.Modern2023.WithIterations(backupIterations).Encode(id.Key, id.Certificate, id.Chain, password)
	if err != nil || len(p12) > MaxPKCS12Size {
		return nil, errors.New("PKCS#12-Sicherung konnte nicht erstellt werden")
	}
	return p12, nil
}

// Import validates a PKCS#12 identity before atomically replacing the current
// one. The supplied password is not kept or persisted, and an empty password
// is allowed for the import of an existing bundle that uses no password.
func (s *Store) Import(p12 []byte, password string) (*Identity, error) {
	return s.ImportChecked(p12, password, nil)
}

// ImportChecked applies caller policy to the validated leaf before replacing
// the identity. The check must not call back into Store methods.
func (s *Store) ImportChecked(p12 []byte, password string, check func(*x509.Certificate) error) (*Identity, error) {
	if len(p12) == 0 || len(p12) > MaxPKCS12Size || !validPasswordInput(password) {
		return nil, fmt.Errorf("%w: PKCS#12-Eingabe fehlt, ist ungültig oder zu groß", ErrInvalidIdentity)
	}
	if s.openErr != nil {
		return nil, s.openErr
	}
	// Unencrypted PFX safes can contain DER slices backed by the input buffer.
	// Decode a copy so a caller can reuse or discard its input after Import.
	p12 = bytes.Clone(p12)
	if !boundedP12(p12) {
		return nil, fmt.Errorf("%w: PKCS#12-Format oder KDF-Parameter sind ungültig", ErrInvalidIdentity)
	}
	key, cert, chain, err := pkcs12.DecodeChain(p12, password)
	if err != nil {
		// The externally supplied material and password never enter diagnostics.
		return nil, fmt.Errorf("%w: PKCS#12-Datei oder Passwort ist ungültig", ErrInvalidIdentity)
	}
	id, err := validatedIdentity(key, cert, chain)
	if err != nil {
		return nil, err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	if !id.active(time.Now()) {
		return nil, ErrNotActive
	}
	if check != nil {
		if err := check(id.Certificate); err != nil {
			return nil, err
		}
	}
	if err := s.save(id, true); err != nil {
		return nil, err
	}
	return id, nil
}

func validPasswordInput(password string) bool {
	return len(password) <= maxPasswordBytes && utf8.ValidString(password) && !strings.ContainsRune(password, 0)
}
