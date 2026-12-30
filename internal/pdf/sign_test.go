package pdf

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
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
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

const signedReportText = "Signed template interoperability test"
const signedFireBrigade = "Feuerwehr Großmölsen"

func signingTestIdentity(t *testing.T, key crypto.Signer) *SigningIdentity {
	t.Helper()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(314), Subject: pkix.Name{CommonName: "PDF Test CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, rootKey.Public(), rootKey)
	if err != nil {
		t.Fatal(err)
	}
	root, err = x509.ParseCertificate(rootDER)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(315), Subject: pkix.Name{CommonName: "Jörg (Test)"}, NotBefore: root.NotBefore, NotAfter: root.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, key.Public(), rootKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err = x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatal(err)
	}
	return &SigningIdentity{Certificate: leaf, Key: key, Chain: []*x509.Certificate{root}}
}

func signedReport(t *testing.T) (*model.Report, *reporttemplate.Template) {
	t.Helper()
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := manager.Core("uebung")
	data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
	data["thema"], data["datum"] = signedReportText, "2026-12-01"
	return model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data(data)), tpl
}

func signedRanges(t *testing.T, raw []byte) (cms, covered []byte) {
	t.Helper()
	match := regexp.MustCompile(`/ByteRange\s*\[\s*([0-9]+\s+[0-9]+\s+[0-9]+\s+[0-9]+)\s*\]`).FindSubmatch(raw)
	if len(match) != 2 {
		t.Fatal("PDF signature ByteRange missing")
	}
	var start, end, after, tail int
	if _, err := fmt.Sscan(string(match[1]), &start, &end, &after, &tail); err != nil {
		t.Fatal(err)
	}
	if start != 0 || end < len("/Contents ") || end+2 >= after || after > len(raw) || tail != len(raw)-after || raw[end] != '<' || raw[after-1] != '>' || !bytes.HasSuffix(raw[:end], []byte("/Contents ")) {
		t.Fatal("signature must cover the whole file except its hex Contents")
	}
	padded, err := hex.DecodeString(string(raw[end+1 : after-1]))
	if err != nil {
		t.Fatal(err)
	}
	var der asn1.RawValue
	padding, err := asn1.Unmarshal(padded, &der)
	if err != nil || len(bytes.Trim(padding, "\x00")) != 0 {
		t.Fatalf("bad CMS DER or nonzero padding: %v", err)
	}
	return der.FullBytes, bytes.Join([][]byte{raw[:end], raw[after:]}, nil)
}

func TestSignedTemplateOmitsUnconfiguredContact(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r, tpl := signedReport(t)
	raw, err := RenderTemplateSecured(r, tpl, nil, " \t", nil, nil, signingTestIdentity(t, key))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("/ContactInfo")) {
		t.Fatal("signature has contact information even though no brigade is configured")
	}
	if !bytes.Contains(raw, []byte("FEUERWEHR")) {
		t.Fatal("missing default report header")
	}
}

func TestSignedTemplateClear(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer := signingTestIdentity(t, key)
	r, tpl := signedReport(t)
	raw, err := RenderTemplateSecured(r, tpl, nil, signedFireBrigade, nil, nil, signer)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("/SubFilter /ETSI.CAdES.detached")) || !bytes.Contains(raw, []byte(signedReportText)) {
		t.Fatal("missing signed template content or PAdES SubFilter")
	}
	if !bytes.Contains(raw, []byte("/Name <feff004a00f6007200670020002800540065007300740029>")) ||
		!bytes.Contains(raw, []byte("/ContactInfo <feff004600650075006500720077006500680072002000470072006f00df006d00f6006c00730065006e>")) {
		t.Fatal("missing Unicode signer name or fire brigade in the PDF signature dictionary")
	}
	cms, covered := signedRanges(t, raw)
	essOID, _ := asn1.Marshal(asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47})
	certificateHash := sha256.Sum256(signer.Certificate.Raw)
	for _, required := range [][]byte{essOID, certificateHash[:], signer.Certificate.Raw, signer.Chain[0].Raw} {
		if !bytes.Contains(cms, required) {
			t.Fatal("CMS missing signingCertificateV2, certificate hash, or embedded chain")
		}
	}
	t.Run("OpenSSL", func(t *testing.T) {
		verifyWithOpenSSL(t, cms, covered, signer.Chain[0])
	})
	t.Run("pdfsig", func(t *testing.T) {
		if _, err := exec.LookPath("pdfsig"); err != nil {
			t.Skip("pdfsig unavailable")
		}
		path := filepath.Join(t.TempDir(), "signed.pdf")
		writeSignatureFixture(t, path, raw)
		out, err := exec.Command("pdfsig", "-nocert", path).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("Signature is Valid")) || !bytes.Contains(out, []byte("Total document signed")) {
			t.Fatalf("pdfsig: %v\n%s", err, out)
		}
		t.Logf("%s", out)
		changed := bytes.Replace(raw, []byte(signedReportText), []byte("signed template interoperability test"), 1)
		writeSignatureFixture(t, path, changed)
		out, _ = exec.Command("pdfsig", "-nocert", path).CombinedOutput()
		if !bytes.Contains(out, []byte("Digest Mismatch")) {
			t.Fatalf("pdfsig didn't identify modified signed text: %s", out)
		}
		t.Logf("changed byte: %s", out)
		writeSignatureFixture(t, path, append(bytes.Clone(raw), []byte("% appended after the signed revision\n")...))
		out, _ = exec.Command("pdfsig", "-nocert", path).CombinedOutput()
		if !bytes.Contains(out, []byte("Not total document signed")) {
			t.Fatalf("pdfsig didn't identify trailing data outside the signed revision: %s", out)
		}
		t.Logf("appended data: %s", out)
	})
}

func verifyWithOpenSSL(t *testing.T, cms, covered []byte, root *x509.Certificate) {
	t.Helper()
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("OpenSSL unavailable")
	}
	dir := t.TempDir()
	cmsPath, dataPath, caPath := filepath.Join(dir, "signature.der"), filepath.Join(dir, "covered.bin"), filepath.Join(dir, "root.pem")
	writeSignatureFixture(t, cmsPath, cms)
	writeSignatureFixture(t, dataPath, covered)
	writeSignatureFixture(t, caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw}))
	verify := func() ([]byte, error) {
		return exec.Command("openssl", "cms", "-verify", "-binary", "-inform", "DER", "-in", cmsPath, "-content", dataPath, "-CAfile", caPath, "-purpose", "any", "-cades", "-out", os.DevNull).CombinedOutput()
	}
	if out, err := verify(); err != nil {
		t.Fatalf("OpenSSL CAdES verify: %v\n%s", err, out)
	} else {
		t.Log("OpenSSL verified detached CAdES signature and certificate binding")
	}
	changed := bytes.Clone(covered)
	changed[1] ^= 1
	writeSignatureFixture(t, dataPath, changed)
	if out, err := verify(); err == nil || !bytes.Contains(out, []byte("Verification failure")) {
		t.Fatalf("OpenSSL didn't reject modified covered bytes: %v\n%s", err, out)
	}
	t.Log("OpenSSL rejected a changed covered byte")
}

func writeSignatureFixture(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSignedTemplateRecipientEncrypted(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer := signingTestIdentity(t, key)
	recipient, recipientKey := encryptionTestCertificate(t)
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := manager.Core("sicherheitswache")
	title, location := signedReportText+" – Frühlingsfest 🎭", "Bühne (Süd) 🚒"
	r := &model.Report{Data: model.Data{"veranstaltung": title, "veranstaltungsort": location, "datum": "2026-03-07"}}
	raw, err := RenderTemplateSecured(r, tpl, nil, signedFireBrigade, nil, recipient, signer)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("/Filter /Adobe.PubSec")) || !bytes.Contains(raw, []byte("/Encrypt ")) ||
		bytes.Contains(raw, []byte(signedReportText)) || bytes.Contains(raw, []byte("(Signature1)")) || bytes.Contains(raw, []byte("(D:")) {
		t.Fatal("PDF should encrypt document content and ordinary PDF strings, not the signature Contents")
	}
	cms, covered := signedRanges(t, raw)
	t.Run("OpenSSL", func(t *testing.T) {
		verifyWithOpenSSL(t, cms, covered, signer.Chain[0])
	})
	t.Run("PDFBox", func(t *testing.T) {
		cp := pdfBox2Classpath(t)
		dir := t.TempDir()
		pdfPath := filepath.Join(dir, "signed-encrypted.pdf")
		certPath, keyPath, p12Path := filepath.Join(dir, "recipient.pem"), filepath.Join(dir, "recipient-key.pem"), filepath.Join(dir, "recipient.p12")
		writeSignatureFixture(t, pdfPath, raw)
		writeSignatureFixture(t, certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: recipient.Raw}))
		writeSignatureFixture(t, keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(recipientKey)}))
		if out, err := exec.Command("openssl", "pkcs12", "-export", "-inkey", keyPath, "-in", certPath, "-out", p12Path, "-name", "test", "-passout", "pass:").CombinedOutput(); err != nil {
			t.Fatalf("openssl pkcs12: %v\n%s", err, out)
		}
		if out, err := exec.Command("javac", "-cp", cp, "-d", dir, "testdata/VerifySignedPDF.java").CombinedOutput(); err != nil {
			t.Fatalf("javac PDFBox verifier: %v\n%s", err, out)
		}
		verify := func(t *testing.T, path, keys, reportText, contact, reason, loc string) {
			t.Helper()
			out, err := exec.Command("java", "-cp", dir+string(os.PathListSeparator)+cp, "VerifySignedPDF", path, keys, reportText, signer.Certificate.Subject.CommonName, contact, reason, loc).CombinedOutput()
			if err != nil {
				t.Fatalf("signed PDFBox verification: %v\n%s", err, out)
			}
			t.Logf("%s", out)
		}
		t.Run("encrypted", func(t *testing.T) {
			verify(t, pdfPath, p12Path, signedReportText, signedFireBrigade, "Sicherheitswache · 07.03.2026 · "+title, location)
		})
		t.Run("clear", func(t *testing.T) {
			path := filepath.Join(dir, "signed-clear.pdf")
			raw, err := RenderTemplateSecured(&model.Report{Data: model.Data{}}, manager.Core("uebung"), nil, "", nil, nil, signer)
			if err != nil {
				t.Fatal(err)
			}
			writeSignatureFixture(t, path, raw)
			verify(t, path, "", "Übungsdokumentation", "", "Übungsdokumentation", "")
		})
	})
}

func TestSignedTemplateErrors(t *testing.T) {
	r, tpl := signedReport(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer := signingTestIdentity(t, key)
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("mismatched signing key", func(t *testing.T) {
		bad := *signer
		bad.Key = other
		raw, err := RenderTemplateSecured(r, tpl, nil, "FFW", nil, nil, &bad)
		if raw != nil || !errors.Is(err, ErrSigning) || errors.Is(err, ErrEncryption) {
			t.Fatalf("returned %d bytes, err=%v", len(raw), err)
		}
	})
	t.Run("invalid recipient", func(t *testing.T) {
		raw, err := RenderTemplateSecured(r, tpl, nil, "FFW", nil, signer.Certificate, signer)
		if raw != nil || !errors.Is(err, ErrEncryption) || errors.Is(err, ErrSigning) {
			t.Fatalf("returned %d bytes, err=%v", len(raw), err)
		}
	})
	t.Run("render failure", func(t *testing.T) {
		raw, err := RenderTemplateSecured(r, nil, nil, "FFW", nil, nil, signer)
		if raw != nil || err == nil || errors.Is(err, ErrEncryption) || errors.Is(err, ErrSigning) {
			t.Fatalf("returned %d bytes, err=%v", len(raw), err)
		}
	})
	t.Run("signer failure", func(t *testing.T) {
		bad := *signer
		cause := errors.New("test signer refused signing")
		bad.Key = failingTestSigner{Signer: key, err: cause}
		raw, err := RenderTemplateSecured(r, tpl, nil, "FFW", nil, nil, &bad)
		if raw != nil || !errors.Is(err, ErrSigning) || !errors.Is(err, cause) || errors.Is(err, ErrEncryption) {
			t.Fatalf("returned %d bytes, err=%v", len(raw), err)
		}
	})
	t.Run("missing photo resolver is a render failure", func(t *testing.T) {
		withPhoto := *r
		const photoID = "0123456789abcdef0123456789abcdef"
		withPhoto.Photos = []model.Photo{{ID: photoID, File: photoID + ".jpg", Caption: "Test photo"}}
		raw, err := RenderTemplateSecured(&withPhoto, tpl, nil, "FFW", nil, nil, signer)
		if raw != nil || err == nil || errors.Is(err, ErrEncryption) || errors.Is(err, ErrSigning) {
			t.Fatalf("returned %d bytes, err=%v", len(raw), err)
		}
	})
}

type failingTestSigner struct {
	crypto.Signer
	err error
}

func (s failingTestSigner) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, s.err
}

func TestRenderTemplateSecuredWithoutCredentialsMatchesExistingWriter(t *testing.T) {
	r, tpl := signedReport(t)
	path := filepath.Join(t.TempDir(), "existing.pdf")
	if err := WriteTemplate(path, r, tpl, nil, "FFW", nil); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := RenderTemplateSecured(r, tpl, nil, "FFW", nil, nil, nil)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("in-memory render without security differs from existing clear writer: %v", err)
	}
}
