// Package certificate parses and classifies public X.509 PDF recipient certificates.
package certificate

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	StateMissing     = "missing"
	StateValid       = "valid"
	StateExpired     = "expired"
	StateNotYetValid = "notYetValid"
	StateInvalid     = "invalid"
)

type Status struct {
	State       string `json:"state"`
	Usable      bool   `json:"usable"`
	Subject     string `json:"subject,omitempty"`
	NotBefore   string `json:"notBefore,omitempty"`
	NotAfter    string `json:"notAfter,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Message     string `json:"message,omitempty"`
}

func EncodeDER(der []byte) string { return base64.StdEncoding.EncodeToString(der) }

func Parse(raw string) (*x509.Certificate, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("Zertifikat fehlt")
	}
	var der []byte
	if block, rest := pem.Decode([]byte(raw)); block != nil {
		if block.Type != "CERTIFICATE" || len(strings.TrimSpace(string(rest))) != 0 {
			return nil, errors.New("es muss genau ein X.509-Zertifikat enthalten sein")
		}
		der = block.Bytes
	} else {
		compact := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, raw)
		var err error
		der, err = base64.StdEncoding.DecodeString(compact)
		if err != nil {
			der, err = base64.RawStdEncoding.DecodeString(compact)
		}
		if err != nil {
			return nil, errors.New("Zertifikat ist weder PEM noch Base64-DER")
		}
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("X.509-Zertifikat kann nicht gelesen werden: %w", err)
	}
	return cert, nil
}

func metadata(cert *x509.Certificate) Status {
	sum := sha256.Sum256(cert.Raw)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	parts := make([]string, 0, len(fingerprint)/2)
	for len(fingerprint) > 0 {
		parts = append(parts, fingerprint[:2])
		fingerprint = fingerprint[2:]
	}
	subject := cert.Subject.CommonName
	if subject == "" {
		subject = cert.Subject.String()
	}
	return Status{
		Subject: subject, NotBefore: cert.NotBefore.UTC().Format(time.RFC3339),
		NotAfter:    cert.NotAfter.UTC().Format(time.RFC3339),
		Fingerprint: strings.Join(parts, ":"),
	}
}

func Classify(raw string, now time.Time) Status {
	if strings.TrimSpace(raw) == "" {
		return Status{State: StateMissing, Message: "Kein PDF-Verschlüsselungszertifikat hinterlegt."}
	}
	cert, err := Parse(raw)
	if err != nil {
		return Status{State: StateInvalid, Message: err.Error()}
	}
	status := metadata(cert)
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		status.State = StateInvalid
		status.Message = "Nur RSA-Zertifikate werden für die PDF-Verschlüsselung unterstützt."
		return status
	}
	if pub.N.BitLen() < 2048 {
		status.State = StateInvalid
		status.Message = "Der RSA-Schlüssel ist kürzer als 2048 Bit."
		return status
	}
	if cert.KeyUsage != 0 && cert.KeyUsage&x509.KeyUsageKeyEncipherment == 0 {
		status.State = StateInvalid
		status.Message = "Das Zertifikat ist nicht für Schlüsselverschlüsselung freigegeben."
		return status
	}
	now = now.UTC()
	status.Usable = true
	if now.Before(cert.NotBefore) {
		status.State = StateNotYetValid
		status.Message = "Das Zertifikat ist noch nicht gültig, kann aber technisch bereits verschlüsseln."
		return status
	}
	if now.After(cert.NotAfter) {
		status.State = StateExpired
		status.Message = "Das Zertifikat ist abgelaufen, kann aber technisch weiterhin verschlüsseln."
		return status
	}
	status.State = StateValid
	status.Message = "Das Zertifikat ist gültig und zur PDF-Verschlüsselung geeignet."
	return status
}
